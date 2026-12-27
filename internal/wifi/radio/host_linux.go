//go:build linux

package radio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/godbus/dbus/v5"
	"github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"

	"github.com/MustardSeedNetworks/roots/pkg/nl80211"
)

type hostRadio struct {
	*nl80211.Client
	hostLinks
	hostRoutes
	processes
}

func openHost() (host, error) {
	client, err := nl80211.Dial()
	if err != nil {
		return nil, err
	}
	found, err := dialLinks()
	if err != nil {
		return nil, errors.Join(err, client.Close())
	}
	return hostRadio{Client: client, hostLinks: found}, nil
}

func (h hostRadio) Close() error { return errors.Join(h.hostLinks.Close(), h.Client.Close()) }

// hostLinks is the host's network interfaces.
type hostLinks struct{ net *netlink.Handle }

func openLinks() (linkHost, error) { return dialLinks() }

func dialLinks() (hostLinks, error) {
	handle, err := netlink.NewHandle(unix.NETLINK_ROUTE)
	if err != nil {
		return hostLinks{}, fmt.Errorf("open the network interfaces: %w", err)
	}
	if err = handle.SetSocketTimeout(stepLimit); err != nil {
		handle.Close()
		return hostLinks{}, fmt.Errorf("limit the wait for the kernel: %w", err)
	}
	return hostLinks{net: handle}, nil
}

func (h hostLinks) Close() error {
	h.net.Close()
	return nil
}

func (h hostLinks) find(index uint32) (netlink.Link, error) {
	found, err := h.net.LinkByIndex(int(index))
	if err != nil {
		return nil, fmt.Errorf("read interface %d: %w", index, err)
	}
	return found, nil
}

func (h hostLinks) Link(index uint32) (link, error) {
	found, err := h.find(index)
	if err != nil {
		return link{}, err
	}
	attrs := found.Attrs()
	return link{
		up: attrs.Flags&net.FlagUp != 0, alias: attrs.Alias, grouped: attrs.MasterIndex != 0,
		switchedOff: blocked(filepath.Join("/sys/class/net", attrs.Name, "phy80211")),
		joined:      joined(attrs.RawFlags, attrs.OperState),
	}, nil
}

// joined reads what the kernel says of a Wi-Fi interface. It has a carrier once an
// access point accepted it, and is dormant until it has signed in.
func joined(flags uint32, state netlink.LinkOperState) bool {
	return flags&unix.IFF_LOWER_UP != 0 || state == netlink.OperUp || state == netlink.OperDormant
}

func (h hostLinks) SetUp(index uint32, up bool) error {
	found, err := h.find(index)
	if err != nil {
		return err
	}
	set, state := h.net.LinkSetDown, "down"
	if up {
		set, state = h.net.LinkSetUp, "up"
	}
	if err = set(found); err != nil {
		return fmt.Errorf("set %s %s: %w", found.Attrs().Name, state, err)
	}
	return nil
}

func (h hostLinks) SetAlias(index uint32, alias string) error {
	found, err := h.find(index)
	if err != nil {
		return err
	}
	if err = h.net.LinkSetAlias(found, alias); err != nil {
		return fmt.Errorf("mark %s: %w", found.Attrs().Name, err)
	}
	return nil
}

func switchedOff(err error) bool { return errors.Is(err, syscall.ERFKILL) }

// blocked reads the radio's own switches, which airplane mode sets as well.
func blocked(phy string) bool {
	for _, name := range []string{"hard", "soft"} {
		switches, _ := filepath.Glob(filepath.Join(phy, "rfkill*", name))
		for _, path := range switches {
			if state, err := os.ReadFile(path); err == nil && strings.TrimSpace(string(state)) == "1" {
				return true
			}
		}
	}
	return false
}

// Managed asks NetworkManager and systemd-networkd, without starting either.
func (hostRadio) Managed(ctx context.Context, ifi nl80211.Interface) error {
	ctx, cancel := context.WithTimeout(ctx, stepLimit)
	defer cancel()
	bus, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
	if ctx.Err() != nil {
		return fmt.Errorf("%w (%w)", ErrNoAnswer, ctx.Err())
	}
	if err != nil {
		return fmt.Errorf("%w (%w)", ErrUnmanaged, err)
	}
	defer func() { _ = bus.Close() }()
	if networkManagerManages(ctx, bus, ifi.Name) || networkdManages(ctx, bus, ifi.Index) {
		return nil
	}
	if ctx.Err() != nil {
		return fmt.Errorf("%w (%w)", ErrNoAnswer, ctx.Err())
	}
	return ErrUnmanaged
}

// networkManagerJoins reports whether state is one from preparing a connection to
// ending one (NMDeviceState).
func networkManagerJoins(state uint32) bool {
	const preparing, deactivating = 40, 110
	return state >= preparing && state <= deactivating
}

// Joining: NetworkManager can go on calling a card connected while a capture has it, and
// so until the card is back on its network.
func (hostRadio) Joining(ctx context.Context, ifi nl80211.Interface) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, stepLimit)
	defer cancel()
	var state uint32
	if bus, err := dbus.ConnectSystemBus(dbus.WithContext(ctx)); err == nil {
		defer func() { _ = bus.Close() }()
		state, _ = networkManagerSays(ctx, bus, ifi.Name, "State").(uint32)
	}
	if ctx.Err() != nil {
		return false, fmt.Errorf("%w (%w)", ErrNoAnswer, ctx.Err())
	}
	return networkManagerJoins(state), nil
}

func networkManagerManages(ctx context.Context, bus *dbus.Conn, name string) bool {
	managed, _ := networkManagerSays(ctx, bus, name, "Managed").(bool)
	return managed
}

// networkManagerSays reads a property of the device called name, nil if there is none.
func networkManagerSays(ctx context.Context, bus *dbus.Conn, name, what string) any {
	const service = "org.freedesktop.NetworkManager"
	var device dbus.ObjectPath
	if err := bus.Object(service, "/org/freedesktop/NetworkManager").
		CallWithContext(ctx, service+".GetDeviceByIpIface", dbus.FlagNoAutoStart, name).Store(&device); err != nil {
		return nil
	}
	return property(ctx, bus.Object(service, device), service+".Device", what)
}

func networkdManages(ctx context.Context, bus *dbus.Conn, index uint32) bool {
	if index > math.MaxInt32 {
		return false
	}
	const service = "org.freedesktop.network1"
	var name string
	var found dbus.ObjectPath
	if err := bus.Object(service, "/org/freedesktop/network1").
		CallWithContext(ctx, service+".Manager.GetLinkByIndex", dbus.FlagNoAutoStart, int32(index)).
		Store(&name, &found); err != nil {
		return false
	}
	state, _ := property(ctx, bus.Object(service, found), service+".Link", "AdministrativeState").(string)
	return state != "" && state != "unmanaged"
}

func property(ctx context.Context, of dbus.BusObject, iface, name string) any {
	var value dbus.Variant
	if err := of.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", dbus.FlagNoAutoStart, iface, name).
		Store(&value); err != nil {
		return nil
	}
	return value.Value()
}

// processes names a process by its number and start time, since numbers are used
// again.
type processes struct{}

func (processes) Self() string { return processName(os.Getpid()) }

func (processes) Running(owner string) bool {
	number, _, _ := strings.Cut(owner, ":")
	pid, err := strconv.Atoi(number)
	return err == nil && processName(pid) == owner
}

// processName is empty for a process that has ended, also while its parent has
// not collected it.
func processName(pid int) string {
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return ""
	}
	// The command in field 2 may hold spaces and brackets. The state is field 3,
	// the start time field 22.
	const startTime = 22 - 3
	fields := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))
	if len(fields) <= startTime || fields[0] == "Z" || fields[0] == "X" {
		return ""
	}
	return strconv.Itoa(pid) + ":" + fields[startTime]
}
