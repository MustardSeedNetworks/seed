package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/topology"
)

// TopologyRepository owns CRUD over topology_nodes + topology_links.
// Stage A4.1 wires the nodes side; links arrive in A4.3.
type TopologyRepository struct {
	db *DB
}

// GetByIdentityHash returns the node with the given identity hash
// or topology.ErrTopologyNodeNotFound when absent.
func (r *TopologyRepository) GetByIdentityHash(
	ctx context.Context,
	hash string,
) (*topology.Node, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+topologyNodeColumns+`
		FROM topology_nodes WHERE identity_hash = ?
	`, hash)
	return scanTopologyNode(row.Scan)
}

// Upsert inserts or updates a node by identity_hash. The hash is
// the merge key — same hash = same physical device regardless of
// how it was observed. FirstSeen is preserved on update; LastSeen
// is always set to node.LastSeen (which the caller should set to
// the observation's ObservedAt).
//
// Returns the up-to-date row including any FirstSeen the existing
// record carried.
func (r *TopologyRepository) Upsert(
	ctx context.Context,
	node *topology.Node,
) (*topology.Node, error) {
	if node.IdentityHash == "" {
		return nil, errors.New("topology_nodes: IdentityHash required")
	}
	if node.ID == "" {
		return nil, errors.New("topology_nodes: ID required")
	}
	if node.ClientID == "" {
		node.ClientID = "default"
	}
	if node.LastSeen.IsZero() {
		node.LastSeen = time.Now().UTC()
	}
	if node.FirstSeen.IsZero() {
		node.FirstSeen = node.LastSeen
	}

	existing, err := r.GetByIdentityHash(ctx, node.IdentityHash)
	switch {
	case err == nil:
		// Update — preserve FirstSeen from existing row.
		node.FirstSeen = existing.FirstSeen
		node.ID = existing.ID // keep stable id across upserts
		if updErr := r.update(ctx, node); updErr != nil {
			return nil, updErr
		}
	case errors.Is(err, topology.ErrTopologyNodeNotFound):
		if insErr := r.insert(ctx, node); insErr != nil {
			return nil, insErr
		}
	default:
		return nil, err
	}
	return node, nil
}

func (r *TopologyRepository) insert(ctx context.Context, node *topology.Node) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO topology_nodes
		  (id, client_id, identity_hash, display_name, device_type,
		   chassis_id, sys_name, primary_mac, primary_ip,
		   first_seen, last_seen, expires_at, metadata_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		node.ID, node.ClientID, node.IdentityHash, node.DisplayName,
		toNullString(node.DeviceType), toNullString(node.ChassisID),
		toNullString(node.SysName), toNullString(node.PrimaryMAC),
		toNullString(node.PrimaryIP),
		node.FirstSeen.UTC().Format(time.RFC3339Nano),
		node.LastSeen.UTC().Format(time.RFC3339Nano),
		toNullTime(node.ExpiresAt),
		toNullString(node.MetadataJSON),
	)
	if err != nil {
		return fmt.Errorf("insert topology_node: %w", err)
	}
	return nil
}

// update leaves primary_mac and primary_ip alone when the node carries
// none: the sysinfo reconciler re-upserts every node on every poll from
// a Node that never knows them, and writing them through wiped what the
// ARP and ifTable reconcilers had recorded.
func (r *TopologyRepository) update(ctx context.Context, node *topology.Node) error {
	_, err := r.db.Exec(ctx, `
		UPDATE topology_nodes SET
			display_name = ?, device_type = ?, chassis_id = ?, sys_name = ?,
			primary_mac = COALESCE(?, primary_mac), primary_ip = COALESCE(?, primary_ip),
			last_seen = ?, expires_at = ?,
			metadata_json = ?
		WHERE identity_hash = ?
	`,
		node.DisplayName,
		toNullString(node.DeviceType), toNullString(node.ChassisID),
		toNullString(node.SysName), toNullString(node.PrimaryMAC),
		toNullString(node.PrimaryIP),
		node.LastSeen.UTC().Format(time.RFC3339Nano),
		toNullTime(node.ExpiresAt),
		toNullString(node.MetadataJSON),
		node.IdentityHash,
	)
	if err != nil {
		return fmt.Errorf("update topology_node: %w", err)
	}
	return nil
}

// List returns nodes matching opts ordered by LastSeen desc.
func (r *TopologyRepository) List(
	ctx context.Context,
	opts topology.ListOptions,
) ([]*topology.Node, error) {
	const defaultLimit, maxLimit = 100, 5000

	query, args := newListQueryBuilder(`
		SELECT `+topologyNodeColumns+`
		FROM topology_nodes
		WHERE 1=1
	`).
		Where("AND client_id = ?", opts.ClientID).
		Where("AND device_type = ?", opts.DeviceType).
		WhereTime("AND last_seen >= ?", opts.SeenSince).
		OrderLimit("ORDER BY last_seen DESC", opts.Limit, defaultLimit, maxLimit).
		Build()

	return queryRows(ctx, r.db, query, args, scanTopologyNode, "list topology_nodes")
}

// toNullTime returns a NullString that's invalid when t is zero.
// Stored times use RFC3339Nano UTC.
func toNullTime(t time.Time) sql.NullString {
	if t.IsZero() {
		return sql.NullString{}
	}
	return sql.NullString{String: t.UTC().Format(time.RFC3339Nano), Valid: true}
}

// UpsertARPBinding writes one binding row. The unique constraint
// (source_node, if_index, ip_address) ensures repeated observations
// of the same binding update one row.
func (r *TopologyRepository) UpsertARPBinding(ctx context.Context, b *topology.ARPBinding) error {
	if b.SourceNodeID == "" {
		return errors.New("topology_arp_bindings: SourceNodeID required")
	}
	if b.IPAddress == "" || b.MACAddress == "" {
		return errors.New("topology_arp_bindings: IPAddress + MACAddress required")
	}
	if b.ClientID == "" {
		b.ClientID = "default"
	}
	if b.LastSeen.IsZero() {
		b.LastSeen = time.Now().UTC()
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO topology_arp_bindings
		  (client_id, source_node_id, if_index, ip_address, mac_address, media_type, last_seen)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(source_node_id, if_index, ip_address) DO UPDATE SET
			mac_address = excluded.mac_address,
			media_type = excluded.media_type,
			last_seen = excluded.last_seen
	`,
		b.ClientID, b.SourceNodeID, b.IfIndex,
		b.IPAddress, b.MACAddress, b.MediaType,
		b.LastSeen.UTC().Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("upsert topology_arp_binding: %w", err)
	}
	return nil
}

// ListARPBindings returns ARP bindings ordered by LastSeen desc.
// All filter fields are optional. The Limit field caps the result
// set; callers in handlers_topology.go clamp it to topologyMaxLimit
// before invoking.
func (r *TopologyRepository) ListARPBindings(
	ctx context.Context, opts topology.ARPListOptions,
) ([]*topology.ARPBinding, error) {
	const maxFilterArgs = 4 // client_id + source_node_id + since + limit
	args := make([]any, 0, maxFilterArgs)
	clauses := []string{}
	if opts.ClientID != "" {
		clauses = append(clauses, "client_id = ?")
		args = append(args, opts.ClientID)
	}
	if opts.SourceNodeID != "" {
		clauses = append(clauses, "source_node_id = ?")
		args = append(args, opts.SourceNodeID)
	}
	if !opts.Since.IsZero() {
		clauses = append(clauses, "last_seen >= ?")
		args = append(args, opts.Since.UTC().Format(time.RFC3339Nano))
	}
	query := `
		SELECT id, client_id, source_node_id, if_index, ip_address,
		       mac_address, media_type, last_seen
		FROM topology_arp_bindings`
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY last_seen DESC"
	if opts.Limit > 0 {
		query += " LIMIT ?"
		args = append(args, opts.Limit)
	}

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list topology_arp_bindings: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]*topology.ARPBinding, 0)
	for rows.Next() {
		var (
			b       topology.ARPBinding
			lastStr string
		)
		if scanErr := rows.Scan(
			&b.ID, &b.ClientID, &b.SourceNodeID, &b.IfIndex,
			&b.IPAddress, &b.MACAddress, &b.MediaType, &lastStr,
		); scanErr != nil {
			return nil, fmt.Errorf("scan topology_arp_binding: %w", scanErr)
		}
		if parsed, perr := time.Parse(time.RFC3339Nano, lastStr); perr == nil {
			b.LastSeen = parsed
		}
		out = append(out, &b)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("list topology_arp_bindings iter: %w", rowsErr)
	}
	return out, nil
}

// SetNodePrimaryAddress records the address a node is reached at and
// the MAC that answers for it, without touching last_seen or
// first_seen. Used by the ARP reconciler; an ARP binding is the
// strongest evidence of which interface carries a node's address, so
// it overwrites whatever [TopologyRepository.FillNodePrimaryMAC] chose.
func (r *TopologyRepository) SetNodePrimaryAddress(ctx context.Context, nodeID, ip, mac string) error {
	if nodeID == "" {
		return errors.New("topology_nodes: NodeID required")
	}
	_, err := r.db.Exec(ctx,
		`UPDATE topology_nodes SET primary_ip = ?, primary_mac = ? WHERE id = ?`,
		toNullString(ip), toNullString(mac), nodeID,
	)
	if err != nil {
		return fmt.Errorf("set primary address: %w", err)
	}
	return nil
}

// FillNodePrimaryMAC sets a node's primary_mac only when nothing has
// set it yet. Used by the ifTable reconciler for a device no ARP table
// has resolved, so it never displaces the ARP reconciler's choice.
func (r *TopologyRepository) FillNodePrimaryMAC(ctx context.Context, nodeID, mac string) error {
	if nodeID == "" {
		return errors.New("topology_nodes: NodeID required")
	}
	_, err := r.db.Exec(ctx,
		`UPDATE topology_nodes SET primary_mac = ? WHERE id = ? AND primary_mac IS NULL`,
		toNullString(mac), nodeID,
	)
	if err != nil {
		return fmt.Errorf("fill primary_mac: %w", err)
	}
	return nil
}

// FillNodePrimaryIP sets a node's primary_ip only when nothing has set it
// yet. Used by the sysinfo reconciler with the address seed polls the node
// at; an ARP binding later overwrites it through [SetNodePrimaryAddress].
func (r *TopologyRepository) FillNodePrimaryIP(ctx context.Context, nodeID, ip string) error {
	if nodeID == "" {
		return errors.New("topology_nodes: NodeID required")
	}
	_, err := r.db.Exec(ctx,
		`UPDATE topology_nodes SET primary_ip = ? WHERE id = ? AND primary_ip IS NULL`,
		toNullString(ip), nodeID,
	)
	if err != nil {
		return fmt.Errorf("fill primary_ip: %w", err)
	}
	return nil
}

// NodeIDForMAC resolves a MAC address to the node that owns it.
// Returns topology.ErrTopologyNodeNotFound when no node has that MAC.
// Used by the ARP reconciler and by the edge reconciler's fdb pass.
func (r *TopologyRepository) NodeIDForMAC(ctx context.Context, clientID, mac string) (string, error) {
	id, _, err := r.NodeForMAC(ctx, clientID, mac)
	return id, err
}

// NodeForMAC resolves a MAC to its node and, when the match came
// from an interface row, that interface's name. A node's primary_mac
// is one of its interfaces' ifPhysAddress, but a device has a MAC per
// interface, so both are matched here rather than in two methods,
// because a second MAC->node lookup over a different table is how the
// two drift.
// Both sides render a MAC as lowercase colon-hex ([iftable.macAddressString],
// [fdb.parseFdbOID]), so the comparison is a plain equality.
//
// ifName first, ifDescr second — deliberately the opposite of
// topology.portNamer, which names the *local* end of an edge. This
// end is an endpoint NIC, where ifName is the interface ("eth0") and
// ifDescr is a description of the hardware ("Ethernet", or an
// adapter model on Windows); the local end is a switch port, where
// ifDescr is the port name and ifName its abbreviation. Each
// population gets the column that actually names it.
//
// The name is ifDescr first, ifName second — the same rule the local
// end of every edge is named by (topology.portNamer, seed#2455), so
// one link row never carries "GigabitEthernet1/0/11" at one end and
// "Gi1/0/11" at the other.
func (r *TopologyRepository) NodeForMAC(
	ctx context.Context, clientID, mac string,
) (string, string, error) {
	if clientID == "" {
		clientID = "default"
	}
	if mac == "" {
		return "", "", topology.ErrTopologyNodeNotFound
	}
	row := r.db.QueryRow(ctx, `
		SELECT n.id, COALESCE(NULLIF(i.if_name, ''), i.if_descr, '')
		FROM topology_nodes n
		LEFT JOIN topology_interfaces i
		  ON i.node_id = n.id AND i.if_phys_addr = ?
		WHERE n.client_id = ? AND (n.primary_mac = ? OR i.id IS NOT NULL)
		ORDER BY n.last_seen DESC, n.id
		LIMIT 1
	`, mac, clientID, mac)
	var nodeID, ifName string
	if scanErr := row.Scan(&nodeID, &ifName); scanErr != nil {
		if errors.Is(scanErr, sql.ErrNoRows) {
			return "", "", topology.ErrTopologyNodeNotFound
		}
		return "", "", fmt.Errorf("nodeForMAC: %w", scanErr)
	}
	return nodeID, ifName, nil
}

// NodeIDForSysName resolves a sys_name back to its node_id by
// looking up topology_nodes. Used by the edge reconciler to map
// an LLDP/CDP neighbor's reported hostname to a known node.
// Returns topology.ErrTopologyNodeNotFound when no node has that sys_name.
func (r *TopologyRepository) NodeIDForSysName(ctx context.Context, clientID, sysName string) (string, error) {
	if clientID == "" {
		clientID = "default"
	}
	if sysName == "" {
		return "", topology.ErrTopologyNodeNotFound
	}
	row := r.db.QueryRow(ctx, `
		SELECT id FROM topology_nodes
		WHERE client_id = ? AND sys_name = ?
		ORDER BY last_seen DESC
		LIMIT 1
	`, clientID, sysName)
	var id string
	if err := row.Scan(&id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", topology.ErrTopologyNodeNotFound
		}
		return "", fmt.Errorf("nodeIDForSysName: %w", err)
	}
	return id, nil
}

// topologyNodeColumns is the select list scanTopologyNode reads. The last
// column is the node's poll cadence, taken from the enabled polling targets the
// sysinfo reconciler mapped to it; NULL when none still poll it.
const topologyNodeColumns = `id, client_id, identity_hash, display_name, device_type,
		       chassis_id, sys_name, primary_mac, primary_ip,
		       first_seen, last_seen, expires_at, metadata_json,
		       (SELECT MIN(pt.poll_interval_seconds)
		        FROM topology_target_nodes ttn
		        JOIN polling_targets pt ON pt.client_id = ttn.client_id AND pt.id = ttn.target_id
		        WHERE ttn.node_id = topology_nodes.id AND pt.enabled = 1)`

func scanTopologyNode(scan func(...any) error) (*topology.Node, error) {
	var (
		node         topology.Node
		deviceType   sql.NullString
		chassisID    sql.NullString
		sysName      sql.NullString
		primaryMAC   sql.NullString
		primaryIP    sql.NullString
		expiresAt    sql.NullString
		metadataJSON sql.NullString
		firstSeenStr string
		lastSeenStr  string
		pollSeconds  sql.NullInt64
	)
	err := scan(
		&node.ID, &node.ClientID, &node.IdentityHash, &node.DisplayName,
		&deviceType, &chassisID, &sysName, &primaryMAC, &primaryIP,
		&firstSeenStr, &lastSeenStr, &expiresAt, &metadataJSON, &pollSeconds,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, topology.ErrTopologyNodeNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan topology_node: %w", err)
	}
	if deviceType.Valid {
		node.DeviceType = deviceType.String
	}
	if chassisID.Valid {
		node.ChassisID = chassisID.String
	}
	if sysName.Valid {
		node.SysName = sysName.String
	}
	if primaryMAC.Valid {
		node.PrimaryMAC = primaryMAC.String
	}
	if primaryIP.Valid {
		node.PrimaryIP = primaryIP.String
	}
	if metadataJSON.Valid {
		node.MetadataJSON = metadataJSON.String
	}
	if pollSeconds.Valid {
		node.PollInterval = time.Duration(pollSeconds.Int64) * time.Second
	}
	if parsed, perr := time.Parse(time.RFC3339Nano, firstSeenStr); perr == nil {
		node.FirstSeen = parsed
	}
	if parsed, perr := time.Parse(time.RFC3339Nano, lastSeenStr); perr == nil {
		node.LastSeen = parsed
	}
	if expiresAt.Valid {
		if parsed, perr := time.Parse(time.RFC3339Nano, expiresAt.String); perr == nil {
			node.ExpiresAt = parsed
		}
	}
	return &node, nil
}
