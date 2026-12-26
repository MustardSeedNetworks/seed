// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package linuxnet

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const (
	nmConnected = "GENERAL.STATE:100 (connected)\nDHCP4.OPTION[1]:dhcp_lease_time = 120\n" +
		"DHCP4.OPTION[2]:ip_address = 10.77.0.20\nIP4.DNS[1]:10.77.0.53\nIP4.DNS[2]:10.77.0.54\n"
	nmUnmanaged = "GENERAL.STATE:10 (unmanaged)\n"
	nmIdle      = "GENERAL.STATE:30 (disconnected)\n"
)

var errRefused = errors.New("exit status 1")

// computer is a system with one interface, seed0 with index 7.
type computer struct {
	nmcli string // what NetworkManager says of it, empty where it is absent
	link  string // systemd-networkd's file of it
	lease string
	fixed bool // the interface uses another address than the lease's
}

func (c *computer) of(t *testing.T) (*Link, error) {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{"links": c.link, "leases": c.lease} {
		if content == "" {
			continue
		}
		if err := errors.Join(os.Mkdir(filepath.Join(dir, name), 0o700),
			os.WriteFile(filepath.Join(dir, name, "7"), []byte(content), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	return linkOf(t.Context(), system{
		networkd: dir, run: c.run,
		uses: func(string, netip.Addr) bool { return !c.fixed },
	}, "seed0", 7)
}

func (c *computer) run(_ context.Context, name string, args ...string) (string, error) {
	if c.nmcli == "" || !slices.Contains(args, "show") {
		return "", fmt.Errorf("%s: %w", name, errRefused)
	}
	return c.nmcli, nil
}

func TestWhichManagerRunsTheInterface(t *testing.T) {
	const configured = "ADMIN_STATE=configured\n"
	for name, tc := range map[string]struct {
		computer

		networkManager bool
		lease          string
		err            error
	}{
		"NetworkManager":           {computer: computer{nmcli: nmConnected}, networkManager: true, lease: "10.77.0.20"},
		"both, networkd has it":    {computer: computer{nmcli: nmUnmanaged, link: configured}},
		"networkd with a lease":    {computer: computer{link: configured, lease: "ADDRESS=10.77.0.9\n"}, lease: "10.77.0.9"},
		"networkd waits for DHCP":  {computer: computer{link: "ADMIN_STATE=configuring\n"}},
		"networkd leaves it alone": {computer: computer{link: "ADMIN_STATE=unmanaged\n"}, err: ErrUnmanaged},
		"without a connection":     {computer: computer{nmcli: nmIdle}, networkManager: true},
		"neither":                  {err: ErrUnmanaged},
	} {
		t.Run(name, func(t *testing.T) {
			link, err := tc.of(t)
			if !errors.Is(err, tc.err) {
				t.Fatalf("error %v, want %v", err, tc.err)
			}
			if err != nil {
				return
			}
			lease := ""
			if link.Lease().IsValid() {
				lease = link.Lease().String()
			}
			if link.networkManager != tc.networkManager || lease != tc.lease {
				t.Errorf(
					"NetworkManager %t, lease %q; want %t, %q",
					link.networkManager,
					lease,
					tc.networkManager,
					tc.lease,
				)
			}
		})
	}
}

// The managers keep a lease under a fixed address that something else set.
func TestAnAddressFromDHCPIsInUse(t *testing.T) {
	networkd := computer{link: "ADMIN_STATE=configured\n", lease: "ADDRESS=10.77.0.9\n"}
	covered := networkd
	covered.fixed = true
	for name, tc := range map[string]struct {
		computer

		want bool
	}{
		"networkd":           {networkd, true},
		"NetworkManager":     {computer{nmcli: nmConnected}, true},
		"under a fixed one":  {computer: covered},
		"without a lease":    {computer: computer{link: "ADMIN_STATE=configured\n"}},
		"without connection": {computer: computer{nmcli: nmIdle}},
	} {
		link, err := tc.of(t)
		if err != nil {
			t.Fatal(err)
		}
		if got := link.OnLease(); got != tc.want {
			t.Errorf("%s: %t, want %t", name, got, tc.want)
		}
	}
}

func TestTheDNSServersOfSystemdNetworkd(t *testing.T) {
	c := computer{link: "ADMIN_STATE=configured\nDNS=10.77.0.53 fe80::1 10.77.0.54:53#name\n"}
	link, err := c.of(t)
	if err != nil {
		t.Fatal(err)
	}
	if want := []netip.Addr{netip.MustParseAddr("10.77.0.53")}; !slices.Equal(link.DNS(), want) {
		t.Errorf("%v, want %v", link.DNS(), want)
	}
}
