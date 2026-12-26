// SPDX-License-Identifier: BUSL-1.1

package addresshelper

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
)

const (
	networkdDir = "systemd/network"
	// networkdSince is the first version that reads a changed drop-in without a
	// restart, which would interrupt every interface.
	networkdSince = 250
)

// networkd changes an interface of systemd-networkd with a drop-in for the
// system's file, so everything else in that file stays as it is.
type networkd struct {
	h     Helper
	iface string
	base  string // the name of the system's file
}

func (networkd) unit() string { return "systemd-networkd.service" }

func (n networkd) places() places {
	dropIns := n.base + ".d"
	return places{
		trial: filepath.Join("/run", networkdDir, dropIns, networkdName),
		kept:  filepath.Join("/etc", networkdDir, dropIns, networkdName),
		aside: filepath.Join("/etc", networkdDir, dropIns, networkdAside),
		mode:  networkdMode,
	}
}

// system reads the system's file and its drop-ins, without the helper's own.
// It has no text where the file is gone.
func (n networkd) system(ctx context.Context) (networkdFile, error) {
	out, err := n.h.Run(ctx, "systemd-analyze", "cat-config", filepath.Join(networkdDir, n.base))
	if err != nil {
		return networkdFile{}, err
	}
	var system networkdFile
	section, skip := "", false
	for line := range strings.Lines(out) {
		line = strings.TrimSpace(line)
		if path, ok := strings.CutPrefix(line, "# /"); ok && filepath.IsAbs("/"+path) {
			skip = filepath.Base(path) == networkdName
			system.there = system.there || filepath.Base(path) == n.base
			section = ""
			continue
		}
		if skip || line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		if strings.HasPrefix(line, "[") {
			section = strings.Trim(line, "[]")
			continue
		}
		key, value, _ := strings.Cut(line, "=")
		system.take(section, strings.TrimSpace(key), strings.TrimSpace(value))
	}
	return system, nil
}

// networkdFile is what the helper wants to know of the system's file.
type networkdFile struct {
	there bool
	fixed bool // it sets an IPv4 address
	dhcp4 bool
	dhcp6 bool
}

func (s *networkdFile) take(section, key, value string) {
	switch {
	case key == "Address" && (section == "Network" || section == "Address"):
		text, _, _ := strings.Cut(value, "/")
		if address, err := netip.ParseAddr(text); err == nil && address.Is4() {
			s.fixed = true
		}
	case key == "DHCP" && section == "Network":
		switch strings.ToLower(value) {
		case "yes", "true", "on", "1", "both":
			s.dhcp4, s.dhcp6 = true, true
		case "ipv4", "v4":
			s.dhcp4, s.dhcp6 = true, false
		case "ipv6", "v6":
			s.dhcp4, s.dhcp6 = false, true
		default:
			s.dhcp4, s.dhcp6 = false, false
		}
	}
}

func (n networkd) render(ctx context.Context, r ifaddress.Request, marks map[string]string) (string, error) {
	system, err := n.system(ctx)
	if err != nil {
		return "", err
	}
	if system.fixed {
		return "", ifaddress.ErrFixedBySystem
	}
	if r.Op == ifaddress.DHCP {
		return "", ifaddress.ErrNoDHCP
	}
	if err = n.recent(ctx); err != nil {
		return "", err
	}
	marks[markSource] = n.base
	var b strings.Builder
	fmt.Fprintf(&b, "# Written by Seed. To go back: sudo seed interface reset %s\n", n.iface)
	for _, key := range []string{markInterface, markSource, markHardware, markAddress, markEnds} {
		fmt.Fprintf(&b, "# %s%s=%s\n", markPrefix, key, marks[key])
	}
	dhcp := "no"
	if system.dhcp6 {
		dhcp = "ipv6"
	}
	fmt.Fprintf(&b, "\n[Network]\nDHCP=%s\nAddress=%s\n", dhcp, r.Address)
	if len(r.DNS) > 0 {
		b.WriteString("DNS=\n")
		for _, server := range r.DNS {
			fmt.Fprintf(&b, "DNS=%s\n", server)
		}
	}
	if r.Gateway.IsValid() {
		fmt.Fprintf(&b, "\n[Route]\nGateway=%s\n", r.Gateway)
		if !r.Address.Contains(r.Gateway) {
			b.WriteString("GatewayOnLink=yes\n")
		}
		metric, metricErr := n.metric()
		if metricErr != nil {
			return "", metricErr
		}
		fmt.Fprintf(&b, "Metric=%d\n", metric)
	}
	return b.String(), nil
}

func (n networkd) recent(ctx context.Context) error {
	out, err := n.h.Run(ctx, "networkctl", "--version")
	if err != nil {
		return err
	}
	// "systemd 255 (255.4-1ubuntu8)", or 260~rc1.
	digits := strings.TrimPrefix(out, "systemd ")
	if end := strings.IndexFunc(digits, func(r rune) bool { return r < '0' || r > '9' }); end >= 0 {
		digits = digits[:end]
	}
	version, err := strconv.Atoi(digits)
	if err != nil {
		return fmt.Errorf("the version of systemd-networkd: %w", err)
	}
	if version < networkdSince {
		return ifaddress.ErrOldNetworkd
	}
	return nil
}

// metric keeps the place that the interface's default route has among others.
// systemd-networkd gives a fixed one 0 by itself, before all others.
func (n networkd) metric() (int, error) {
	const fromDHCP = 1024 // systemd-networkd's own for a route from DHCP
	for _, find := range []func(string) (*int, error){n.h.OwnMetric, n.h.Metric} {
		if metric, err := find(n.iface); err != nil || metric != nil {
			return *cmp.Or(metric, new(int)), err
		}
	}
	return fromDHCP, nil
}

// onDHCP reports whether the system's file uses DHCP and nothing else.
func (n networkd) onDHCP(ctx context.Context) (bool, error) {
	system, err := n.system(ctx)
	return system.dhcp4 && !system.fixed, err
}

// reload also sets up the interfaces whose files changed.
func (n networkd) reload(ctx context.Context) error {
	_, err := n.h.Run(ctx, "networkctl", "reload")
	return err
}

func (n networkd) load(ctx context.Context, _ string) error { return n.reload(ctx) }

// kept has nothing to do: systemd-networkd keeps no path.
func (networkd) kept(context.Context) {}

func (n networkd) restore(ctx context.Context, was file) error {
	if err := n.reload(ctx); err != nil {
		return err
	}
	if _, err := n.h.Run(ctx, "networkctl", "reconfigure", n.iface); err != nil {
		return err
	}
	if err := n.arrived(ctx, addressOf(was).Addr()); err != nil {
		return fmt.Errorf("%w: %w", ifaddress.ErrNoAddress, err)
	}
	return nil
}

// arrived waits for the address of the settings that apply now. For a moment the
// interface can still have the one that goes, which can also be the one of the
// lease; then the file of the lease tells.
func (n networkd) arrived(ctx context.Context, before netip.Addr) error {
	if own, err := n.h.read(n.places().kept); err == nil {
		return n.h.settle(ctx, n.iface, addressOf(own).Addr())
	}
	system, err := n.system(ctx)
	if err != nil || !system.dhcp4 {
		return err
	}
	index, _ := n.h.Index(n.iface)
	lease := n.h.path("/run/systemd/netif/leases/" + strconv.Itoa(index))
	return waitFor(ctx, n.iface+" has no lease", func() bool {
		_, statErr := os.Stat(lease)
		return statErr == nil || n.h.HasAddress(n.iface, netip.Addr{}) && !n.h.HasAddress(n.iface, before)
	})
}

func (n networkd) renew(ctx context.Context) error {
	_, err := n.h.Run(ctx, "networkctl", "renew", n.iface)
	return err
}

// changed answers why the system's configuration rules out the helper's file.
// Everything else that changes there reaches the interface by itself.
func (n networkd) changed(ctx context.Context, own file) (string, error) {
	if n.base != own.marks[markSource] {
		return "another file applies to the interface: " + n.base, nil
	}
	system, err := n.system(ctx)
	switch {
	case err != nil:
		return "", err
	case !system.there:
		return "the system's file is gone: " + n.base, nil
	case system.fixed:
		return "the system's file has a fixed address now", nil
	}
	return "", nil
}

func isNetworkdFile(base string) bool {
	return strings.HasSuffix(base, ".network") && !strings.ContainsAny(base, "/\n*?[\\")
}

// networkdOf is systemd-networkd's file for an interface that it runs. The
// second result is false where it does not run it.
func (h Helper) networkdOf(iface string, index int) (networkd, bool, error) {
	fields, err := h.fields("/run/systemd/netif/links/" + strconv.Itoa(index))
	if err != nil {
		return networkd{}, false, err
	}
	path := fields["NETWORK_FILE"]
	if admin := fields["ADMIN_STATE"]; admin == "" || admin == "unmanaged" || path == "" {
		return networkd{}, false, nil
	}
	base := filepath.Base(path)
	if !isNetworkdFile(base) {
		return networkd{}, false, errors.New("systemd-networkd's file has a name that Seed does not use")
	}
	return networkd{h: h, iface: iface, base: base}, true, nil
}
