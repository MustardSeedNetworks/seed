// Package poe implements the poe SNMP Collector: the power a switch sources
// on each port, from POWER-ETHERNET-MIB (RFC 3621). One pass walks
// pethPsePortTable (1.3.6.1.2.1.105.1.1.1), indexed by PSE group and port,
// for each port's admin state, detection status, priority and the class the
// powered device signalled.
//
// The port index is the PSE's own numbering. RFC 3621 does not tie it to an
// ifIndex, and real switches number it per stack member, so it is reported as
// group/port and never presented as an interface.
package poe

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/polling/snmp"
)

// Name is the collector key used in polling_targets.collector_chain.
const Name = "poe"

const (
	portTablePrefix = "1.3.6.1.2.1.105.1.1.1"

	colAdminEnable     = "3"
	colDetectionStatus = "6"
	colPowerPriority   = "7"
	colClassification  = "10"

	// indexedColumnArcs is <col>.<group>.<port>.
	indexedColumnArcs = 3
)

// Detection statuses (pethPsePortDetectionStatus).
const (
	DetectionDisabled        = 1
	DetectionSearching       = 2
	DetectionDeliveringPower = 3
	DetectionFault           = 4
	DetectionTest            = 5
	DetectionOtherFault      = 6
)

// truthValueTrue is SNMPv2-TC TruthValue true(1).
const truthValueTrue = 1

// Port is one pethPsePortTable row.
type Port struct {
	Group int
	Port  int
	// AdminEnabled is pethPsePortAdminEnable: false when an operator turned
	// power off on the port.
	AdminEnabled    bool
	DetectionStatus int
	// Priority is pethPsePortPowerPriority: critical(1), high(2), low(3).
	Priority int
	// Class is pethPsePortPowerClassifications: class0(1) through class4(5).
	Class int
}

// Observation is the per-poll PoE snapshot. Ports is empty for a device that
// sources no power or does not implement POWER-ETHERNET-MIB.
type Observation struct {
	ClientID   string
	TargetID   string
	ObservedAt time.Time
	Ports      []Port
}

// Publisher is the consumer-defined seam.
type Publisher interface {
	PublishPoE(ctx context.Context, obs Observation) error
}

// Collector implements snmp.Collector.
type Collector struct {
	newClient snmp.ClientFactory
	publisher Publisher
	now       func() time.Time
}

// New returns a PoE Collector. Pass nil now to use [time.Now] UTC.
func New(factory snmp.ClientFactory, publisher Publisher, now func() time.Time) *Collector {
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &Collector{newClient: factory, publisher: publisher, now: now}
}

// Name implements snmp.Collector.
func (*Collector) Name() string { return Name }

// Collect walks pethPsePortTable and publishes one Observation.
func (c *Collector) Collect(ctx context.Context, target snmp.Target, creds snmp.ResolvedCredentials) error {
	if c.newClient == nil {
		return errors.New("poe: client factory not configured")
	}
	if c.publisher == nil {
		return errors.New("poe: publisher not configured")
	}

	client, err := c.newClient(target, creds)
	if err != nil {
		return fmt.Errorf("poe: dial: %w", err)
	}

	observedAt := c.now()
	vbs, err := client.Walk(ctx, portTablePrefix)
	if err != nil {
		return fmt.Errorf("poe: walk pethPsePortTable: %w", err)
	}

	obs := Observation{
		ClientID: target.ClientID, TargetID: target.ID, ObservedAt: observedAt, Ports: buildPorts(vbs),
	}
	if pubErr := c.publisher.PublishPoE(ctx, obs); pubErr != nil {
		return fmt.Errorf("poe: publish: %w", pubErr)
	}
	return nil
}

func buildPorts(vbs []snmp.Varbind) []Port {
	type key struct{ group, port int }
	rows := make(map[key]*Port)
	for _, vb := range vbs {
		col, group, port, ok := portColumn(vb.OID)
		if !ok {
			continue
		}
		k := key{group, port}
		row := rows[k]
		if row == nil {
			row = &Port{Group: group, Port: port}
			rows[k] = row
		}
		switch col {
		case colAdminEnable:
			row.AdminEnabled = integer(vb.Value) == truthValueTrue
		case colDetectionStatus:
			row.DetectionStatus = integer(vb.Value)
		case colPowerPriority:
			row.Priority = integer(vb.Value)
		case colClassification:
			row.Class = integer(vb.Value)
		}
	}

	out := make([]Port, 0, len(rows))
	for _, row := range rows {
		out = append(out, *row)
	}
	slices.SortFunc(out, func(a, b Port) int {
		if a.Group != b.Group {
			return a.Group - b.Group
		}
		return a.Port - b.Port
	})
	return out
}

// portColumn splits portTablePrefix.<col>.<group>.<port>.
func portColumn(oid string) (string, int, int, bool) {
	rest, ok := strings.CutPrefix(strings.TrimPrefix(oid, "."), portTablePrefix+".")
	if !ok {
		return "", 0, 0, false
	}
	parts := strings.Split(rest, ".")
	if len(parts) != indexedColumnArcs {
		return "", 0, 0, false
	}
	group, groupErr := strconv.Atoi(parts[1])
	port, portErr := strconv.Atoi(parts[2])
	if groupErr != nil || portErr != nil {
		return "", 0, 0, false
	}
	return parts[0], group, port, true
}

// integer reads an INTEGER column. gosnmp decodes INTEGER as int; anything
// else, or a value outside Integer32, reads as 0.
func integer(v any) int {
	if t, ok := v.(int); ok && t >= math.MinInt32 && t <= math.MaxInt32 {
		return t
	}
	return 0
}
