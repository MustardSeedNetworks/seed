// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package linuxnet

import (
	"bufio"
	"context"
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
)

// ErrUnmanaged is an interface that neither network manager runs.
var ErrUnmanaged = errors.New("neither systemd-networkd nor NetworkManager runs the interface")

const (
	networkdState = "/run/systemd/netif"

	// nmManaged is the lowest device state of an interface that NetworkManager
	// runs: 10 is "unmanaged".
	nmManaged = 20

	askTimeout = 10 * time.Second
)

// system is what a Link reaches of the computer.
type system struct {
	networkd string
	run      func(ctx context.Context, name string, args ...string) (string, error)
	uses     func(iface string, address netip.Addr) bool
}

func thisSystem() system {
	return system{networkd: networkdState, run: run, uses: uses}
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
	lease          netip.Addr
	dns            []netip.Addr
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

// askNetworkManager reports whether NetworkManager runs the interface. Where it
// is not installed or not running, it does not.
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
		"GENERAL.STATE,IP4.DNS,DHCP4",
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
	l.networkManager = state >= nmManaged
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

// OnLease reports whether the interface uses its address from DHCP. The managers
// keep a lease under a fixed address too.
func (l *Link) OnLease() bool { return l.lease.IsValid() && l.uses(l.name, l.lease) }
