// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package linuxnet

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

var (
	// ErrUnmanaged is an interface that neither network manager runs.
	ErrUnmanaged = errors.New("neither systemd-networkd nor NetworkManager runs the interface")
	// ErrNotAllowed is a change that polkit does not allow Seed, or could not
	// be asked about.
	ErrNotAllowed = errors.New("the system does not allow Seed this change")
	// ErrFixedBySystem is a switch to DHCP that the configuration of
	// systemd-networkd rules out. Seed does not write that configuration.
	ErrFixedBySystem = errors.New("the system's configuration does not use DHCP on the interface")
	// ErrNoFixedAddress is a fixed address for an interface of systemd-networkd,
	// which takes only those in its files and puts its own back beside any other.
	ErrNoFixedAddress = errors.New("systemd-networkd takes a fixed address only from its files")
	// ErrNoLease is a renewal for an interface that has no address from DHCP.
	ErrNoLease = errors.New("the interface has no address from DHCP")
)

const (
	networkdState = "/run/systemd/netif"

	// nmManaged is the lowest device state of an interface that NetworkManager
	// runs: 10 is "unmanaged".
	nmManaged = 20

	askTimeout    = 10 * time.Second
	changeTimeout = 30 * time.Second
	nmWait        = "20"

	actionReconfigure = "org.freedesktop.network1.reconfigure"
	actionRenew       = "org.freedesktop.network1.renew"
	actionNM          = "org.freedesktop.NetworkManager.network-control"
)

// system is what a Link reaches of the computer.
type system struct {
	networkd string
	root     bool
	run      func(ctx context.Context, name string, args ...string) (string, error)
	uses     func(iface string, address netip.Addr) bool
}

func thisSystem() system {
	return system{networkd: networkdState, root: os.Geteuid() == 0, run: run, uses: uses}
}

func uses(iface string, address netip.Addr) bool {
	found, err := net.InterfaceByName(iface)
	if err != nil {
		return false
	}
	addresses, err := found.Addrs()
	return err == nil && slices.ContainsFunc(addresses, func(a net.Addr) bool {
		prefix, parseErr := netip.ParsePrefix(a.String())
		return parseErr == nil && prefix.Addr() == address
	})
}

func run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// Link is an interface and the manager that runs it.
type Link struct {
	system

	name           string
	index          int
	networkManager bool
	connection     string // its UUID in NetworkManager
	path           string // of the device on NetworkManager's bus
	lease          netip.Addr
	dns            []netip.Addr
}

// Fixed is what [Link.SetFixed] sets. Gateway may be missing. A nil Metric or
// DNS leaves what NetworkManager has for the interface, an empty DNS clears it.
type Fixed struct {
	Addresses []netip.Prefix
	Gateway   netip.Addr
	Metric    *int
	DNS       []netip.Addr
}

// Of finds the manager of an interface, or answers ErrUnmanaged.
func Of(ctx context.Context, iface string) (*Link, error) {
	found, err := net.InterfaceByName(iface)
	if err != nil {
		return nil, err
	}
	return linkOf(ctx, thisSystem(), found.Name, found.Index)
}

// linkOf asks NetworkManager first: systemd-networkd keeps a file for
// interfaces that it leaves alone too.
func linkOf(ctx context.Context, sys system, name string, index int) (*Link, error) {
	link := &Link{system: sys, name: name, index: index}
	if link.askNetworkManager(ctx) {
		return link, nil
	}
	state, err := readFields(filepath.Join(sys.networkd, "links", strconv.Itoa(index)))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if admin := state["ADMIN_STATE"]; admin == "" || admin == "unmanaged" {
		return nil, ErrUnmanaged
	}
	leased, err := readFields(filepath.Join(sys.networkd, "leases", strconv.Itoa(index)))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	link.lease, _ = netip.ParseAddr(leased["ADDRESS"])
	for server := range strings.FieldsSeq(state["DNS"]) {
		if address, parseErr := netip.ParseAddr(server); parseErr == nil && address.Is4() {
			link.dns = append(link.dns, address)
		}
	}
	return link, nil
}

// askNetworkManager reports whether NetworkManager runs the interface with a
// connection of its own. Where it is not installed or not running, it does not.
func (l *Link) askNetworkManager(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	out, err := l.run(
		ctx,
		"nmcli",
		"-t",
		"-e",
		"no",
		"-f",
		"GENERAL.STATE,GENERAL.CON-UUID,GENERAL.DBUS-PATH,IP4.DNS,DHCP4",
		"device",
		"show",
		l.name,
	)
	if err != nil {
		return false
	}
	var state int
	for line := range strings.Lines(out) {
		field, value, _ := strings.Cut(strings.TrimSpace(line), ":")
		switch {
		case field == "GENERAL.STATE":
			number, _, _ := strings.Cut(value, " ")
			state, _ = strconv.Atoi(number)
		case field == "GENERAL.CON-UUID" && value != "--":
			l.connection = value
		case field == "GENERAL.DBUS-PATH":
			l.path = value
		case strings.HasPrefix(field, "IP4.DNS"):
			if server, parseErr := netip.ParseAddr(value); parseErr == nil {
				l.dns = append(l.dns, server)
			}
		case strings.HasPrefix(field, "DHCP4.OPTION"):
			if address, ok := strings.CutPrefix(value, "ip_address = "); ok {
				l.lease, _ = netip.ParseAddr(address)
			}
		}
	}
	l.networkManager = state >= nmManaged && l.connection != ""
	return l.networkManager
}

func readFields(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	fields := map[string]string{}
	lines := bufio.NewScanner(file)
	for lines.Scan() {
		if key, value, ok := strings.Cut(lines.Text(), "="); ok {
			fields[key] = value
		}
	}
	return fields, lines.Err()
}

// Lease is the address that the interface has from DHCP. Not valid without one.
func (l *Link) Lease() netip.Addr { return l.lease }

// DNS are the interface's servers, as its manager knows them.
func (l *Link) DNS() []netip.Addr { return l.dns }

// MayRestore answers ErrNotAllowed when Seed may not have the interface's own
// settings put back, which every change needs in case it fails.
func (l *Link) MayRestore(ctx context.Context) error {
	if l.networkManager {
		return l.allowed(ctx, actionNM)
	}
	return l.allowed(ctx, actionReconfigure)
}

// allowed asks polkit about this process. Anything but a yes is a no, also a
// question that could not be asked.
func (l *Link) allowed(ctx context.Context, action string) error {
	if l.root {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	if _, err := l.run(ctx, "pkcheck", "--action-id", action, "--process", strconv.Itoa(os.Getpid())); err != nil {
		return fmt.Errorf("%w: %s: %w", ErrNotAllowed, action, err)
	}
	return nil
}

// Restore has the manager set the interface up as its own configuration says.
func (l *Link) Restore(ctx context.Context) error {
	if l.networkManager {
		return l.change(ctx, "nmcli", "--wait", nmWait, "device", "reapply", l.name)
	}
	return l.change(ctx, "networkctl", "reconfigure", l.name)
}

// MayUseDHCP answers why the interface cannot be switched to DHCP.
// systemd-networkd does what its files say, so only an interface that has a
// lease already, under an address that Seed set, can go back to it.
func (l *Link) MayUseDHCP(ctx context.Context) error {
	if !l.networkManager && !l.lease.IsValid() {
		return ErrFixedBySystem
	}
	return l.MayRestore(ctx)
}

// Metric is the one that NetworkManager is to give the interface's routes, -1
// for its own choice. The routing table does not tell: NetworkManager adds to
// the metric of a default route while its check finds no internet there.
func (l *Link) Metric(ctx context.Context) (int, error) {
	const own = -1
	if !l.networkManager {
		return own, nil
	}
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	out, err := l.run(ctx, "busctl", "--json=short", "call", "org.freedesktop.NetworkManager", l.path,
		"org.freedesktop.NetworkManager.Device", "GetAppliedConnection", "u", "0")
	if err != nil {
		return own, err
	}
	var answer struct {
		Data []json.RawMessage `json:"data"`
	}
	if err = json.Unmarshal([]byte(out), &answer); err != nil || len(answer.Data) == 0 {
		return own, errors.Join(errors.New("NetworkManager's settings of the interface could not be read"), err)
	}
	var settings struct {
		IPv4 struct {
			Metric *struct {
				Data int `json:"data"`
			} `json:"route-metric"`
		} `json:"ipv4"`
	}
	if err = json.Unmarshal(answer.Data[0], &settings); err != nil {
		return own, fmt.Errorf("read NetworkManager's settings of the interface: %w", err)
	}
	if settings.IPv4.Metric == nil {
		return own, nil
	}
	return settings.IPv4.Metric.Data, nil
}

// BesideDHCP are the fixed addresses that the interface's own configuration adds
// to the one from DHCP: its profile in NetworkManager, its file in
// systemd-networkd.
func (l *Link) BesideDHCP(ctx context.Context) ([]netip.Prefix, error) {
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	if !l.networkManager {
		return l.fromFile(ctx)
	}
	out, err := l.run(ctx, "nmcli", "-g", "ipv4.method,ipv4.addresses", "connection", "show", "uuid", l.connection)
	if err != nil {
		return nil, err
	}
	method, list, _ := strings.Cut(strings.TrimSpace(out), "\n")
	if method != "auto" {
		return nil, nil
	}
	var addresses []netip.Prefix
	for text := range strings.FieldsFuncSeq(list, func(r rune) bool { return r == ',' || r == ' ' }) {
		address, parseErr := netip.ParsePrefix(text)
		if parseErr != nil {
			return nil, fmt.Errorf("read the addresses of the interface's profile: %w", parseErr)
		}
		addresses = append(addresses, address)
	}
	return addresses, nil
}

// fromFile are the addresses that systemd-networkd took from its file of the
// interface. It tells them from the others since version 250.
func (l *Link) fromFile(ctx context.Context) ([]netip.Prefix, error) {
	out, err := l.run(ctx, "busctl", "--json=short", "call", "org.freedesktop.network1", "/org/freedesktop/network1",
		"org.freedesktop.network1.Manager", "DescribeLink", "i", strconv.Itoa(l.index))
	if err != nil {
		return nil, err
	}
	var answer struct {
		Data []string `json:"data"`
	}
	if err = json.Unmarshal([]byte(out), &answer); err != nil || len(answer.Data) == 0 {
		return nil, errors.Join(errors.New("systemd-networkd's description of the interface could not be read"), err)
	}
	var described struct {
		Addresses []struct {
			Family       int
			Address      [16]byte // an IPv4 address has the first four
			PrefixLength int
			ConfigSource string
		}
	}
	if err = json.Unmarshal([]byte(answer.Data[0]), &described); err != nil {
		return nil, fmt.Errorf("read systemd-networkd's description of the interface: %w", err)
	}
	var addresses []netip.Prefix
	for _, a := range described.Addresses {
		if a.Family == unix.AF_INET && a.ConfigSource == "static" {
			addresses = append(addresses, netip.PrefixFrom(netip.AddrFrom4([4]byte(a.Address[:4])), a.PrefixLength))
		}
	}
	return addresses, nil
}

// UseDHCP sets the interface up as its profile says if that uses DHCP, also with
// DNS servers or addresses that the profile adds. Otherwise the interface gets
// what the DHCP server gives, with the metric of the profile.
func (l *Link) UseDHCP(ctx context.Context) error {
	if !l.networkManager {
		return l.Restore(ctx)
	}
	ask, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	out, err := l.run(ask, "nmcli", "-g", "ipv4.method,ipv4.route-metric", "connection", "show", "uuid", l.connection)
	if err != nil {
		return err
	}
	method, wanted, _ := strings.Cut(strings.TrimSpace(out), "\n")
	if method == "auto" {
		return l.Restore(ctx)
	}
	metric, err := strconv.Atoi(wanted)
	if err != nil {
		return fmt.Errorf("read the metric of the interface's profile: %w", err)
	}
	return l.change(ctx, "nmcli", "--wait", nmWait, "device", "modify", l.name,
		"ipv4.method", "auto", "ipv4.addresses", "", "ipv4.gateway", "", "ipv4.dns", "",
		"ipv4.ignore-auto-dns", "no", "ipv4.route-metric", strconv.Itoa(metric))
}

// MaySetFixed answers why the interface cannot have a fixed address.
func (l *Link) MaySetFixed(ctx context.Context) error {
	if !l.networkManager {
		return ErrNoFixedAddress
	}
	return l.MayRestore(ctx)
}

// SetFixed gives the interface a fixed address. NetworkManager keeps it until
// the connection starts again; nothing is stored.
func (l *Link) SetFixed(ctx context.Context, fixed Fixed) error {
	if !l.networkManager {
		return ErrNoFixedAddress
	}
	gateway := ""
	if fixed.Gateway.IsValid() {
		gateway = fixed.Gateway.String()
	}
	args := []string{
		"--wait", nmWait, "device", "modify", l.name,
		"ipv4.method", "manual", "ipv4.addresses", list(fixed.Addresses), "ipv4.gateway", gateway,
	}
	if fixed.DNS != nil {
		args = append(args, "ipv4.dns", list(fixed.DNS))
	}
	if fixed.Metric != nil {
		args = append(args, "ipv4.route-metric", strconv.Itoa(*fixed.Metric))
	}
	return l.change(ctx, "nmcli", args...)
}

func list[T fmt.Stringer](values []T) string {
	texts := make([]string, len(values))
	for i, value := range values {
		texts[i] = value.String()
	}
	return strings.Join(texts, ",")
}

// Renew asks the DHCP server for the lease again. NetworkManager does that only
// by starting the connection again, which interrupts it. The managers keep a
// lease under a fixed address that something else set: renewing it then changes
// nothing with systemd-networkd and takes that address away with NetworkManager.
func (l *Link) Renew(ctx context.Context) error {
	if !l.lease.IsValid() || !l.uses(l.name, l.lease) {
		return ErrNoLease
	}
	if !l.networkManager {
		if err := l.allowed(ctx, actionRenew); err != nil {
			return err
		}
		return l.change(ctx, "networkctl", "renew", l.name)
	}
	if err := l.allowed(ctx, actionNM); err != nil {
		return err
	}
	return l.change(ctx, "nmcli", "--wait", nmWait, "connection", "up", "uuid", l.connection, "ifname", l.name)
}

// change runs to its end even when the caller has gone: the change can cut the
// very connection the request came over.
func (l *Link) change(ctx context.Context, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), changeTimeout)
	defer cancel()
	_, err := l.run(ctx, name, args...)
	return err
}
