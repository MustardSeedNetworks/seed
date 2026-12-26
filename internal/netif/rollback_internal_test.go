package netif

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
)

// fakeApplier records what it was asked to apply and fails on demand, so the
// rollback path can be driven without touching a network interface.
type fakeApplier struct {
	applied  []StaticIPConfig
	failOn   int // 1-based call number to fail, 0 for never
	failWith error
	calls    int
	restored []savedConfig
}

func (f *fakeApplier) Restore(_ string, saved *savedConfig) error {
	f.restored = append(f.restored, *saved)
	return nil
}

func (f *fakeApplier) Apply(_ string, cfg *StaticIPConfig) error {
	f.calls++
	if f.failOn == f.calls {
		return f.failWith
	}
	f.applied = append(f.applied, *cfg)
	return nil
}

func (*fakeApplier) DHCP(string) error                 { return errUnexpectedWrite }
func (*fakeApplier) SetMTU(string, int) error          { return errUnexpectedWrite }
func (*fakeApplier) AskHelper(ifaddress.Request) error { return errUnexpectedWrite }

// errUnexpectedWrite fails a rollback test that reaches a write it never asked
// for.
var errUnexpectedWrite = errors.New("unexpected configuration write")

type fakeSnapshotter struct {
	cfg *savedConfig
	err error
}

func (f fakeSnapshotter) Snapshot(string) (*savedConfig, error) {
	return f.cfg, f.err
}

func (fakeSnapshotter) Settings(string) (Settings, error) { return Settings{}, nil }

func previousConfig() *savedConfig {
	return &savedConfig{
		Address: "192.168.1.10",
		Netmask: "255.255.255.0",
		Gateway: "192.168.1.1",
		DNS:     []string{"192.168.1.1"},
	}
}

func wantedConfig() *StaticIPConfig {
	return &StaticIPConfig{
		Address: "10.0.0.5",
		Netmask: "255.255.255.0",
		Gateway: "10.0.0.1",
		DNS:     []string{"10.0.0.1"},
	}
}

// TestFailedApplyIsRolledBack is the defect in #50: each platform applies
// address, then gateway, then DNS, returning on the first error. Without a
// rollback the interface keeps whatever was applied before the failure.
func TestFailedApplyIsRolledBack(t *testing.T) {
	applier := &fakeApplier{failOn: 1, failWith: errors.New("gateway unreachable")}
	m := &Manager{
		snapshotter: fakeSnapshotter{cfg: previousConfig()},
		applier:     applier,
	}

	err := m.ConfigureStaticIP("eth0", wantedConfig())
	if err == nil {
		t.Fatal("ConfigureStaticIP reported success after the apply failed")
	}
	if !strings.Contains(err.Error(), "gateway unreachable") {
		t.Errorf("error %q does not carry the original failure", err)
	}
	if !errors.Is(err, ErrPutBack) || errors.Is(err, ErrNotPutBack) {
		t.Errorf("error %q does not say that the settings are back", err)
	}

	if want := []savedConfig{*previousConfig()}; !reflect.DeepEqual(applier.restored, want) {
		t.Errorf("restored %+v, want %+v", applier.restored, want)
	}
}

// TestSuccessfulApplyDoesNotRollBack pins that the happy path is untouched: one
// apply, no revert, no error.
func TestSuccessfulApplyDoesNotRollBack(t *testing.T) {
	applier := &fakeApplier{}
	m := &Manager{
		snapshotter: fakeSnapshotter{cfg: previousConfig()},
		applier:     applier,
	}

	if err := m.ConfigureStaticIP("eth0", wantedConfig()); err != nil {
		t.Fatalf("ConfigureStaticIP: %v", err)
	}
	if applier.calls != 1 {
		t.Errorf("applier called %d times, want 1 — a successful apply must not "+
			"revert", applier.calls)
	}
	if got := applier.applied[0]; got.Address != "10.0.0.5" {
		t.Errorf("applied %q, want the requested address", got.Address)
	}
}

// TestFailedRollbackIsReportedDistinctly pins that "your change failed" and
// "your change failed and the interface is now in an unknown state" are
// distinguishable. An operator has to be able to tell those apart.
func TestFailedRollbackIsReportedDistinctly(t *testing.T) {
	// Every call fails, so the rollback fails too.
	m := &Manager{
		snapshotter: fakeSnapshotter{cfg: previousConfig()},
		applier:     alwaysFailingApplier{err: errors.New("apply failed")},
	}

	err := m.ConfigureStaticIP("eth0", wantedConfig())
	if err == nil {
		t.Fatal("ConfigureStaticIP reported success")
	}
	if !errors.Is(err, ErrNotPutBack) || errors.Is(err, ErrPutBack) {
		t.Errorf("error %q does not warn that the interface may have other settings", err)
	}
}

// A manager can fail on the way back and the settings still be there.
func TestSettingsThatAreBackAllTheSame(t *testing.T) {
	cause, manager := errors.New("apply failed"), errors.New("the manager failed")
	err := changeOrPutBack(restoringApplier{fmt.Errorf("%w: %w", errBackAnyway, manager)}, "eth0", previousConfig(),
		func() error { return cause })
	if !errors.Is(err, ErrPutBack) || errors.Is(err, ErrNotPutBack) || !errors.Is(err, cause) ||
		!errors.Is(err, manager) {
		t.Errorf("said %v", err)
	}
}

type restoringApplier struct{ answer error }

func (a restoringApplier) Apply(string, *StaticIPConfig) error { return nil }
func (a restoringApplier) Restore(string, *savedConfig) error  { return a.answer }
func (a restoringApplier) DHCP(string) error                   { return nil }
func (a restoringApplier) SetMTU(string, int) error            { return nil }
func (restoringApplier) AskHelper(ifaddress.Request) error     { return errUnexpectedWrite }

type alwaysFailingApplier struct{ err error }

func (a alwaysFailingApplier) Apply(string, *StaticIPConfig) error { return a.err }
func (a alwaysFailingApplier) Restore(string, *savedConfig) error  { return a.err }
func (a alwaysFailingApplier) DHCP(string) error                   { return a.err }
func (a alwaysFailingApplier) SetMTU(string, int) error            { return a.err }
func (alwaysFailingApplier) AskHelper(ifaddress.Request) error     { return errUnexpectedWrite }

// TestApplyProceedsWithoutASnapshot pins that an interface with nothing to
// restore is still configurable. Refusing to configure an unconfigured
// interface would break the ordinary first-time case.
func TestApplyProceedsWithoutASnapshot(t *testing.T) {
	applier := &fakeApplier{}
	m := &Manager{
		snapshotter: fakeSnapshotter{err: errNothingToRestore},
		applier:     applier,
	}

	if err := m.ConfigureStaticIP("eth0", wantedConfig()); err != nil {
		t.Fatalf("ConfigureStaticIP: %v", err)
	}
	if applier.calls != 1 {
		t.Errorf("applier called %d times, want 1", applier.calls)
	}
}

// A change that could not be undone is not made.
func TestUnreadableSettingsRefuseTheChange(t *testing.T) {
	applier := &fakeApplier{}
	cause := errors.New("read the routing table: access denied")
	m := &Manager{snapshotter: fakeSnapshotter{err: cause}, applier: applier}

	err := m.ConfigureStaticIP("eth0", wantedConfig())
	if unread, ok := errors.AsType[*UnreadableError](err); !ok || !errors.Is(unread.Cause, cause) {
		t.Errorf("error %v, want an UnreadableError with the cause", err)
	}
	if applier.calls != 0 || len(applier.restored) != 0 {
		t.Errorf("%d writes and %d restores, want none", applier.calls, len(applier.restored))
	}
}

func TestAnInterfaceThatCannotBeSetIsLeftAlone(t *testing.T) {
	applier := &fakeApplier{}
	m := &Manager{snapshotter: fakeSnapshotter{err: ErrNotPossible}, applier: applier}
	err := m.ConfigureStaticIP("eth0", wantedConfig())
	if _, unread := errors.AsType[*UnreadableError](err); unread || !errors.Is(err, ErrNotPossible) {
		t.Errorf("error %v, want ErrNotPossible alone", err)
	}
	if applier.calls != 0 {
		t.Errorf("%d writes, want none", applier.calls)
	}
}

func TestAChangeThatIsNotPossibleChangesNothing(t *testing.T) {
	applier := &fakeApplier{failOn: 1, failWith: ErrNotPossible}
	m := &Manager{snapshotter: fakeSnapshotter{cfg: previousConfig()}, applier: applier}
	err := m.ConfigureStaticIP("eth0", wantedConfig())
	if !errors.Is(err, ErrNotPossible) || errors.Is(err, ErrPutBack) || len(applier.restored) != 0 {
		t.Errorf("error %v and %d restores, want ErrNotPossible alone", err, len(applier.restored))
	}
}

func TestAnInterfaceWithoutALinkIsLeftAlone(t *testing.T) {
	applier := &fakeApplier{}
	m := &Manager{snapshotter: fakeSnapshotter{err: ErrNoLink}, applier: applier}
	for _, err := range []error{m.ConfigureStaticIP("eth0", wantedConfig()), m.ConfigureDHCP("eth0")} {
		if !errors.Is(err, ErrNoLink) || errors.Is(err, ErrNotPutBack) {
			t.Errorf("error %v, want ErrNoLink alone", err)
		}
	}
	if applier.calls != 0 {
		t.Errorf("%d writes, want none", applier.calls)
	}
}

// TestFailedApplyWithoutASnapshotReturnsTheApplyError pins that when there is
// nothing to roll back to, the caller still gets the real failure rather than a
// rollback message about a rollback that never happened.
func TestFailedApplyWithoutASnapshotReturnsTheApplyError(t *testing.T) {
	m := &Manager{
		snapshotter: fakeSnapshotter{err: errNothingToRestore},
		applier:     alwaysFailingApplier{err: errors.New("netlink refused")},
	}

	err := m.ConfigureStaticIP("eth0", wantedConfig())
	if err == nil {
		t.Fatal("ConfigureStaticIP reported success")
	}
	if !strings.Contains(err.Error(), "netlink refused") {
		t.Errorf("error %q does not carry the apply failure", err)
	}
	if !errors.Is(err, ErrNotPutBack) || errors.Is(err, ErrPutBack) {
		t.Errorf("error %q claims a rollback happened with nothing to roll back to", err)
	}
}

// Switching to DHCP is several steps too.
func TestFailedDHCPIsPutBack(t *testing.T) {
	applier := &fakeApplier{}
	m := &Manager{snapshotter: fakeSnapshotter{cfg: previousConfig()}, applier: applier}
	if err := m.ConfigureDHCP("eth0"); !errors.Is(err, errUnexpectedWrite) || !errors.Is(err, ErrPutBack) {
		t.Errorf("error %v, want the settings put back", err)
	}
	if len(applier.restored) != 1 {
		t.Errorf("%d restores, want 1", len(applier.restored))
	}
}

func TestSplitFirstCIDR(t *testing.T) {
	for _, tc := range []struct {
		name        string
		addresses   []string
		wantAddr    string
		wantNetmask string
	}{
		{"a plain IPv4 address", []string{"192.168.1.10/24"}, "192.168.1.10", "255.255.255.0"},
		{"a /16", []string{"10.1.2.3/16"}, "10.1.2.3", "255.255.0.0"},
		{
			// An interface commonly carries a link-local IPv6 address first.
			name:        "IPv6 is skipped in favour of IPv4",
			addresses:   []string{"fe80::1/64", "192.168.1.10/24"},
			wantAddr:    "192.168.1.10",
			wantNetmask: "255.255.255.0",
		},
		{"no IPv4 present", []string{"fe80::1/64"}, "", ""},
		{"no addresses at all", nil, "", ""},
		{"an unparseable entry", []string{"not-an-address"}, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			addr, netmask := splitFirstCIDR(tc.addresses)
			if addr != tc.wantAddr || netmask != tc.wantNetmask {
				t.Errorf("got (%q, %q), want (%q, %q)",
					addr, netmask, tc.wantAddr, tc.wantNetmask)
			}
		})
	}
}
