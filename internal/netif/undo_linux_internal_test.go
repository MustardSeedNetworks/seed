// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package netif

import (
	"context"
	"errors"
	"net/netip"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/platform/linuxnet"
)

// fakeManager notes what it was asked for.
type fakeManager struct {
	restore, set error
	asked        []string
	fixed        linuxnet.Fixed
}

func (m *fakeManager) Restore(context.Context) error {
	m.asked = append(m.asked, "restore")
	return m.restore
}

func (m *fakeManager) UseDHCP(context.Context) error {
	m.asked = append(m.asked, "DHCP")
	return m.set
}

func (m *fakeManager) SetFixed(_ context.Context, fixed linuxnet.Fixed) error {
	m.asked, m.fixed = append(m.asked, "fixed"), fixed
	return m.set
}

func TestPuttingBackSaysWhatFailed(t *testing.T) {
	var (
		errManager = errors.New("the manager failed")
		errWait    = errors.New("not shown")
		errSet     = errors.New("not set")
		address    = netip.MustParsePrefix("10.77.0.60/24")
		fixed      = systemSettings{
			addresses: []netip.Prefix{address, netip.MustParsePrefix("10.78.0.60/24")},
			gateways:  []netip.Addr{netip.MustParseAddr("10.77.0.1")},
			metric:    new(500),
			dns:       []netip.Addr{netip.MustParseAddr("10.77.0.53")},
		}
		leased = systemSettings{addresses: []netip.Prefix{address}, lease: address.Addr()}
	)
	for name, tc := range map[string]struct {
		before       systemSettings
		restore, set error
		shown        []error
		asked        []string
		want         []error
	}{
		"back": {before: leased, shown: []error{nil}, asked: []string{"restore"}},
		"back, but the manager failed": {
			before: leased, restore: errManager, shown: []error{nil},
			asked: []string{"restore"}, want: []error{errManager, errBackAnyway},
		},
		"no address before, one now": {
			shown: []error{errWait}, asked: []string{"restore"}, want: []error{errWait},
		},
		"Seed had set DHCP": {
			before: leased, shown: []error{errWait, nil}, asked: []string{"restore", "DHCP"},
		},
		"DHCP does not come back": {
			before: leased, restore: errManager, shown: []error{errWait, errWait},
			asked: []string{"restore", "DHCP"}, want: []error{errManager, errWait},
		},
		"Seed had set the address": {
			before: fixed, shown: []error{errWait, nil}, asked: []string{"restore", "fixed"},
		},
		"set again, but the manager failed first": {
			before: fixed, restore: errManager, shown: []error{errWait, nil},
			asked: []string{"restore", "fixed"}, want: []error{errManager, errBackAnyway},
		},
		"it cannot be set again": {
			before: fixed, set: errSet, shown: []error{errWait},
			asked: []string{"restore", "fixed"}, want: []error{errSet},
		},
		"it does not stay": {
			before: fixed, shown: []error{errWait, errWait}, asked: []string{"restore", "fixed"}, want: []error{errWait},
		},
	} {
		t.Run(name, func(t *testing.T) {
			looked := 0
			manager := &fakeManager{restore: tc.restore, set: tc.set}
			err := tc.before.putBack(manager, func(time.Duration) error { looked++; return tc.shown[looked-1] })
			for _, said := range []error{errManager, errWait, errSet, errBackAnyway} {
				if errors.Is(err, said) != slices.Contains(tc.want, said) {
					t.Errorf("said %v, want %v", err, tc.want)
				}
			}
			if (err == nil) != (len(tc.want) == 0) {
				t.Errorf("said %v, want %v", err, tc.want)
			}
			if !slices.Equal(manager.asked, tc.asked) || looked != len(tc.shown) {
				t.Errorf("asked for %q and looked %d times", manager.asked, looked)
			}
			if want := fixed.asFixed(); slices.Contains(tc.asked, "fixed") && !reflect.DeepEqual(manager.fixed, want) {
				t.Errorf("set %+v, want %+v", manager.fixed, want)
			}
		})
	}
}

// A form without DNS servers leaves them alone. An interface that had none is
// put back without any.
func TestNoDNSServersBefore(t *testing.T) {
	form, err := fixedFrom(&StaticIPConfig{Address: "10.77.0.60", Netmask: "24"})
	if err != nil || form.DNS != nil {
		t.Errorf("the form: %v, %v", form.DNS, err)
	}
	before := systemSettings{addresses: form.Addresses, metric: new(500)}
	manager := &fakeManager{}
	looks := 0
	if err = before.putBack(manager, func(time.Duration) error {
		if looks++; looks == 1 {
			return errors.New("not shown")
		}
		return nil
	}); err != nil {
		t.Error(err)
	}
	set := manager.fixed
	if set.DNS == nil || len(set.DNS) > 0 || set.Gateway.IsValid() || set.Metric == nil || *set.Metric != 500 {
		t.Errorf("put back %+v", set)
	}
	if left := (systemSettings{addresses: form.Addresses, dns: []netip.Addr{form.Addresses[0].Addr()}}); before.isBack(
		left,
	) {
		t.Error("a DNS server that stayed behind counts as back")
	}
}
