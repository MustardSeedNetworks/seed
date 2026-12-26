// SPDX-License-Identifier: BUSL-1.1

package addresshelper

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"slices"
	"time"

	"github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"

	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
	"github.com/MustardSeedNetworks/seed/internal/netif"
)

const (
	commandTimeout = time.Minute
	// secondLook is longer than netplan needs to write its files again.
	secondLook = 5 * time.Second
)

// New is the helper of this computer. Only root can use it.
func New() Helper {
	return Helper{
		Run:        run,
		Index:      index,
		Hardware:   hardware,
		HasAddress: hasAddress,
		Metric:     netif.MetricForNewRoute,
		OwnMetric:  netif.MetricOfRoute,
		Place:      netif.MetricToKeepPlace,
		Approved:   ifapproval.Installed().IsApproved,
		Wait:       wait,
		Uptime:     uptime,
	}
}

func run(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "SYSTEMD_PAGER=", "SYSTEMD_COLORS=0")
	out, err := cmd.Output()
	if err != nil {
		// The output stays out of it: it can quote a profile with its password.
		if ended, ok := errors.AsType[*exec.ExitError](err); ok {
			ended.Stderr = nil
		}
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return string(out), nil
}

func index(iface string) (int, bool) {
	found, err := net.InterfaceByName(iface)
	if err != nil {
		return 0, false
	}
	return found.Index, true
}

func hardware(iface string) (string, error) {
	link, err := netlink.LinkByName(iface)
	if err != nil {
		return "", err
	}
	return link.Attrs().PermHWAddr.String(), nil
}

func hasAddress(iface string, address netip.Addr) bool {
	found, err := net.InterfaceByName(iface)
	if err != nil {
		return false
	}
	addresses, err := found.Addrs()
	return err == nil && slices.ContainsFunc(addresses, func(a net.Addr) bool {
		prefix, parseErr := netip.ParsePrefix(a.String())
		if parseErr != nil || !prefix.Addr().Is4() {
			return false
		}
		return prefix.Addr() == address || !address.IsValid()
	})
}

func wait(ctx context.Context) {
	select {
	case <-ctx.Done():
	case <-time.After(secondLook):
	}
}

func uptime() (time.Duration, error) {
	var now unix.Timespec
	err := unix.ClockGettime(unix.CLOCK_MONOTONIC, &now)
	return time.Duration(now.Nano()), err
}
