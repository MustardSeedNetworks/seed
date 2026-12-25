// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package linuxnet

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	nmConnected = "GENERAL.STATE:100 (connected)\nGENERAL.CON-UUID:0a1b\nGENERAL.DBUS-PATH:/nm/Devices/3\nDHCP4.OPTION[1]:dhcp_lease_time = 120\n" +
		"DHCP4.OPTION[2]:ip_address = 10.77.0.20\nIP4.DNS[1]:10.77.0.53\nIP4.DNS[2]:10.77.0.54\n"
	nmUnmanaged = "GENERAL.STATE:10 (unmanaged)\nGENERAL.CON-UUID:\n"
	nmIdle      = "GENERAL.STATE:30 (disconnected)\nGENERAL.CON-UUID:\n"
)

var errRefused = errors.New("exit status 1")

// computer is a system with one interface, seed0 with index 7.
type computer struct {
	nmcli   string // what NetworkManager says of it, empty where it is absent
	link    string // systemd-networkd's file of it
	lease   string
	applied string   // the answer to GetAppliedConnection
	profile string   // what the question about the profile answers
	fixed   bool     // the interface uses another address than the lease's
	refuses []string // the actions that polkit does not allow
	ran     []string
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

func (c *computer) run(ctx context.Context, name string, args ...string) (string, error) {
	command := name + " " + strings.Join(args, " ")
	switch {
	case strings.Contains(command, "device show"):
		if c.nmcli == "" {
			return "", errRefused
		}
		return c.nmcli, nil
	case name == "busctl":
		return c.applied, nil
	case strings.Contains(command, "connection show"):
		return c.profile, nil
	case name == "pkcheck":
		if slices.Contains(c.refuses, args[1]) {
			return "", errRefused
		}
		return "", nil
	}
	c.ran = append(c.ran, command)
	return "", ctx.Err()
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
		"without a connection":     {computer: computer{nmcli: nmIdle}, err: ErrUnmanaged},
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

// What polkit does not allow is refused before a command changes anything.
func TestAChangeThatIsNotAllowedRunsNothing(t *testing.T) {
	leased := computer{link: "ADMIN_STATE=configured\n", lease: "ADDRESS=10.77.0.9\n"}
	for name, tc := range map[string]struct {
		computer

		refused string
		ask     func(*Link, context.Context) error
	}{
		"networkd, restore":       {leased, actionReconfigure, (*Link).MayRestore},
		"networkd, DHCP":          {leased, actionReconfigure, (*Link).MayUseDHCP},
		"networkd, renew":         {leased, actionRenew, (*Link).Renew},
		"NetworkManager, restore": {computer{nmcli: nmConnected}, actionNM, (*Link).MayRestore},
		"NetworkManager, DHCP":    {computer{nmcli: nmConnected}, actionNM, (*Link).MayUseDHCP},
		"NetworkManager, renew":   {computer{nmcli: nmConnected}, actionNM, (*Link).Renew},
		"NetworkManager, fixed":   {computer{nmcli: nmConnected}, actionNM, (*Link).MaySetFixed},
	} {
		t.Run(name, func(t *testing.T) {
			link, err := tc.of(t)
			if err != nil {
				t.Fatal(err)
			}
			if err = tc.ask(link, t.Context()); err != nil {
				t.Errorf("allowed: %v", err)
			}
			tc.ran, tc.refuses = nil, []string{tc.refused}
			if err = tc.ask(link, t.Context()); !errors.Is(err, ErrNotAllowed) || len(tc.ran) > 0 {
				t.Errorf("refused: %v, ran %q", err, tc.ran)
			}
		})
	}
}

func TestDHCPNeedsTheSystemsConfiguration(t *testing.T) {
	c := computer{link: "ADMIN_STATE=configured\n"}
	link, err := c.of(t)
	if err != nil {
		t.Fatal(err)
	}
	if err = link.MayUseDHCP(t.Context()); !errors.Is(err, ErrFixedBySystem) {
		t.Errorf("DHCP: %v", err)
	}
	if err = link.Renew(t.Context()); !errors.Is(err, ErrNoLease) || len(c.ran) > 0 {
		t.Errorf("renew: %v, ran %q", err, c.ran)
	}
}

// The managers keep a lease under a fixed address that something else set.
func TestAFixedAddressIsNotRenewed(t *testing.T) {
	for name, c := range map[string]computer{
		"networkd":       {link: "ADMIN_STATE=configured\n", lease: "ADDRESS=10.77.0.9\n", fixed: true},
		"NetworkManager": {nmcli: nmConnected, fixed: true},
	} {
		t.Run(name, func(t *testing.T) {
			link, err := c.of(t)
			if err != nil {
				t.Fatal(err)
			}
			c.ran = nil
			if err = link.Renew(t.Context()); !errors.Is(err, ErrNoLease) || len(c.ran) > 0 {
				t.Errorf("renew: %v, ran %q", err, c.ran)
			}
		})
	}
}

// A renewal can cut the connection its request came over.
func TestAChangeOutlivesItsCaller(t *testing.T) {
	c := computer{nmcli: nmConnected}
	link, err := c.of(t)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err = link.Renew(ctx); err != nil {
		t.Errorf("renew: %v", err)
	}
	if want := []string{"nmcli --wait 20 connection up uuid 0a1b ifname seed0"}; !slices.Equal(c.ran, want) {
		t.Errorf("ran %q, want %q", c.ran, want)
	}
}

func TestAFixedAddress(t *testing.T) {
	fixed := Fixed{
		Addresses: []netip.Prefix{netip.MustParsePrefix("10.77.0.60/24"), netip.MustParsePrefix("10.78.0.60/16")},
		Gateway:   netip.MustParseAddr("10.77.0.1"), Metric: new(500),
		DNS: []netip.Addr{netip.MustParseAddr("10.77.0.53"), netip.MustParseAddr("10.77.0.54")},
	}
	c := computer{nmcli: nmConnected}
	link, err := c.of(t)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(link.DNS(), fixed.DNS) {
		t.Errorf("DNS servers %v", link.DNS())
	}
	for _, wanted := range []Fixed{
		fixed, {Addresses: fixed.Addresses[:1]}, {Addresses: fixed.Addresses[:1], DNS: []netip.Addr{}},
	} {
		if err = link.SetFixed(t.Context(), wanted); err != nil {
			t.Error(err)
		}
	}
	const modify = "nmcli --wait 20 device modify seed0 ipv4.method manual ipv4.addresses "
	if want := []string{
		modify + "10.77.0.60/24,10.78.0.60/16 ipv4.gateway 10.77.0.1 ipv4.dns 10.77.0.53,10.77.0.54 ipv4.route-metric 500",
		modify + "10.77.0.60/24 ipv4.gateway ",
		modify + "10.77.0.60/24 ipv4.gateway  ipv4.dns ",
	}; !slices.Equal(c.ran, want) {
		t.Errorf("ran %q, want %q", c.ran, want)
	}

	networkd := computer{link: "ADMIN_STATE=configured\n", lease: "ADDRESS=10.77.0.9\n"}
	if link, err = networkd.of(t); err != nil {
		t.Fatal(err)
	}
	for _, err = range []error{link.MaySetFixed(t.Context()), link.SetFixed(t.Context(), fixed)} {
		if !errors.Is(err, ErrNoFixedAddress) || len(networkd.ran) > 0 {
			t.Errorf("systemd-networkd: %v, ran %q", err, networkd.ran)
		}
	}
}

func TestTheMetricNetworkManagerIsToUse(t *testing.T) {
	for name, tc := range map[string]struct {
		applied string
		want    int
		wrong   bool
	}{
		"set":          {applied: `{"type":"a{sa{sv}}t","data":[{"ipv4":{"route-metric":{"type":"x","data":500}}},7]}`, want: 500},
		"its own":      {applied: `{"type":"a{sa{sv}}t","data":[{"ipv4":{"method":{"type":"s","data":"auto"}}},7]}`, want: -1},
		"no data":      {applied: `{"type":"","data":[]}`, wrong: true},
		"no JSON":      {applied: "Access denied", wrong: true},
		"not a number": {applied: `{"data":[{"ipv4":{"route-metric":{"type":"s","data":"x"}}}]}`, wrong: true},
	} {
		t.Run(name, func(t *testing.T) {
			c := computer{nmcli: nmConnected, applied: tc.applied}
			link, err := c.of(t)
			if err != nil {
				t.Fatal(err)
			}
			got, err := link.Metric(t.Context())
			if (err != nil) != tc.wrong || !tc.wrong && got != tc.want {
				t.Errorf("%d, %v; want %d", got, err, tc.want)
			}
		})
	}
}

// A profile on DHCP is what the interface goes back to. Of one with a fixed
// address nothing stays behind, nor its wish to ignore the server's DNS servers.
func TestSwitchingToDHCP(t *testing.T) {
	c := computer{nmcli: nmConnected, profile: "manual\n-1\n"}
	link, err := c.of(t)
	if err != nil {
		t.Fatal(err)
	}
	if err = link.UseDHCP(t.Context()); err != nil {
		t.Fatal(err)
	}
	if want := []string{
		"nmcli --wait 20 device modify seed0 ipv4.method auto ipv4.addresses  ipv4.gateway  ipv4.dns  " +
			"ipv4.ignore-auto-dns no ipv4.route-metric -1",
	}; !slices.Equal(c.ran, want) {
		t.Errorf("ran %q, want %q", c.ran, want)
	}
	c.ran, c.profile = nil, "auto\n500\n"
	if err = link.UseDHCP(t.Context()); err != nil {
		t.Fatal(err)
	}
	if want := []string{"nmcli --wait 20 device reapply seed0"}; !slices.Equal(c.ran, want) {
		t.Errorf("a profile on DHCP: ran %q, want %q", c.ran, want)
	}
	c.ran, c.profile = nil, ""
	if err = link.UseDHCP(t.Context()); err == nil || len(c.ran) > 0 {
		t.Errorf("without the profile: %v, ran %q", err, c.ran)
	}
}

func TestTheAddressesOfAFileBesideDHCP(t *testing.T) {
	const described = `{"type":"s","data":["{\"Addresses\":[` +
		`{\"Family\":10,\"Address\":[254,128,0,0,0,0,0,0,0,0,0,0,0,0,0,1],\"PrefixLength\":64,\"ConfigSource\":\"static\"},` +
		`{\"Family\":2,\"Address\":[10,77,0,71],\"PrefixLength\":24,\"ConfigSource\":\"static\"},` +
		`{\"Family\":2,\"Address\":[10,77,0,9],\"PrefixLength\":24,\"ConfigSource\":\"DHCPv4\"},` +
		`{\"Family\":2,\"Address\":[10,77,0,90],\"PrefixLength\":24,\"ConfigSource\":\"foreign\"}]}"]}`
	for answer, want := range map[string][]netip.Prefix{
		described:                    {netip.MustParsePrefix("10.77.0.71/24")},
		`{"type":"s","data":["{}"]}`: nil,
	} {
		c := computer{link: "ADMIN_STATE=configured\n", lease: "ADDRESS=10.77.0.9\n", applied: answer}
		link, err := c.of(t)
		if err != nil {
			t.Fatal(err)
		}
		if got, askErr := link.BesideDHCP(t.Context()); askErr != nil || !slices.Equal(got, want) {
			t.Errorf("%v, %v; want %v", got, askErr, want)
		}
	}
	c := computer{link: "ADMIN_STATE=configured\n"}
	link, err := c.of(t)
	if err != nil {
		t.Fatal(err)
	}
	if got, askErr := link.BesideDHCP(t.Context()); askErr == nil {
		t.Errorf("without an answer: %v", got)
	}
}

func TestTheAddressesOfAProfileBesideDHCP(t *testing.T) {
	first, second := netip.MustParsePrefix("10.77.0.71/24"), netip.MustParsePrefix("10.78.0.71/16")
	for name, tc := range map[string]struct {
		profile string
		want    []netip.Prefix
		wrong   bool
	}{
		"none":           {profile: "auto\n\n"},
		"two":            {profile: "auto\n10.77.0.71/24, 10.78.0.71/16\n", want: []netip.Prefix{first, second}},
		"no DHCP":        {profile: "manual\n10.77.0.71/24\n"},
		"not an address": {profile: "auto\nsomething\n", wrong: true},
	} {
		c := computer{nmcli: nmConnected, profile: tc.profile}
		link, err := c.of(t)
		if err != nil {
			t.Fatal(err)
		}
		got, err := link.BesideDHCP(t.Context())
		if (err != nil) != tc.wrong || !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, %v; want %v", name, got, err, tc.want)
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
