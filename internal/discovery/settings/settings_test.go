package settings_test

import (
	"errors"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/discovery/learn"
	"github.com/MustardSeedNetworks/seed/internal/discovery/settings"
	"github.com/MustardSeedNetworks/seed/internal/ipam"
)

// fakeStore is an in-memory settings.Store.
type fakeStore struct {
	cfg   config.NetworkDiscoveryConfig
	saved int
}

func (f *fakeStore) Discovery() config.NetworkDiscoveryConfig { return f.cfg }
func (f *fakeStore) SaveDiscovery(c config.NetworkDiscoveryConfig) error {
	f.cfg = c
	f.saved++
	return nil
}

// fakeSink records the last subnet set pushed to the scanner.
type fakeSink struct{ last []string }

func (f *fakeSink) SetTargetNetworks(cidrs []string) error { f.last = cidrs; return nil }

// fakeApplier records reload calls and can be made to fail.
type fakeApplier struct {
	reloads int
	err     error
}

func (f *fakeApplier) ReloadOptions() error { f.reloads++; return f.err }

func newService(cfg config.NetworkDiscoveryConfig) (*settings.Service, *fakeStore, *fakeSink) {
	st := &fakeStore{cfg: cfg}
	sk := &fakeSink{}
	return settings.NewService(st, sk, &fakeApplier{}), st, sk
}

func TestUpdateMergeRules(t *testing.T) {
	// Seed with non-zero values so "keep existing" is observable.
	svc, st, _ := newService(config.NetworkDiscoveryConfig{
		ScanTimeout: 45 * time.Second,
		Timing:      config.DiscoveryTiming{RescanInterval: 5 * time.Minute},
		OUIFilePath: "/old/oui",
		Enabled:     true,
	})

	// Conditional fields with zero/empty input keep the existing value; bools
	// are set unconditionally.
	err := svc.Update(settings.Update{
		Enabled:       false,                                      // unconditional → flips to false
		ScanTimeoutMs: 0,                                          // no limit
		Timing:        settings.TimingUpdate{RescanIntervalMs: 0}, // keep 5m
		OUIFilePath:   "",                                         // keep /old/oui
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	got := st.cfg
	if got.Enabled {
		t.Error("Enabled should be set unconditionally to false")
	}
	if got.ScanTimeout != 0 {
		t.Errorf("ScanTimeout = %v, want 0 (Seed works it out)", got.ScanTimeout)
	}
	if got.Timing.RescanInterval != 5*time.Minute {
		t.Errorf("RescanInterval = %v, want 5m (kept)", got.Timing.RescanInterval)
	}
	if got.OUIFilePath != "/old/oui" {
		t.Errorf("OUIFilePath = %q, want kept", got.OUIFilePath)
	}
}

func TestUpdatePositiveValuesConvertMs(t *testing.T) {
	svc, st, _ := newService(config.NetworkDiscoveryConfig{})
	err := svc.Update(settings.Update{
		ScanTimeoutMs: 25000,
		Timing:        settings.TimingUpdate{RescanIntervalMs: 600000},
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	c := st.cfg
	if c.ScanTimeout != 25*time.Second {
		t.Errorf("ms→duration conversion off: scan=%v", c.ScanTimeout)
	}
	if c.Timing.RescanInterval != 10*time.Minute {
		t.Errorf("timing off: %+v", c.Timing)
	}
}

// TestUpdateReloadsTheScannerOnlyWhenItsInputsChange pins #491's second half:
// a new rescan interval saved from the drawer must reach the running scanner,
// and the drawer's auto-save of an unchanged form must not restart it.
func TestUpdateReloadsTheScannerOnlyWhenItsInputsChange(t *testing.T) {
	base := config.NetworkDiscoveryConfig{
		ScanTimeout: 30 * time.Second,
		Timing:      config.DiscoveryTiming{RescanInterval: time.Minute},
		Options: config.DiscoveryOptions{
			ARPScan:  true,
			PortScan: config.PortScanConfig{Preset: config.PortPresetCommon},
		},
	}
	unchanged := settings.Update{
		ScanTimeoutMs: 30000,
		Timing:        settings.TimingUpdate{RescanIntervalMs: 60000},
		Options:       settings.OptionsUpdate{ARPScan: true},
	}
	for _, tc := range []struct {
		name        string
		edit        func(*settings.Update)
		wantReloads int
	}{
		{name: "nothing changed", edit: func(*settings.Update) {}, wantReloads: 0},
		{name: "scan time limit only", edit: func(u *settings.Update) { u.ScanTimeoutMs = 45000 }},
		{
			name:        "rescan interval",
			edit:        func(u *settings.Update) { u.Timing.RescanIntervalMs = 180000 },
			wantReloads: 1,
		},
		{
			name:        "a scan method",
			edit:        func(u *settings.Update) { u.Options.ICMPScan = true },
			wantReloads: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := &fakeStore{cfg: base}
			ap := &fakeApplier{}
			in := unchanged
			tc.edit(&in)
			if err := settings.NewService(st, &fakeSink{}, ap).Update(in); err != nil {
				t.Fatalf("Update: %v", err)
			}
			if ap.reloads != tc.wantReloads {
				t.Errorf("reloads = %d, want %d", ap.reloads, tc.wantReloads)
			}
			if st.saved != 1 {
				t.Errorf("saved = %d, want 1", st.saved)
			}
		})
	}
}

func TestUpdatePortPreset(t *testing.T) {
	for _, tc := range []struct {
		preset  string
		want    config.PortPreset
		wantErr error
	}{
		{preset: "secure", want: config.PortPresetSecure},
		{preset: "custom", want: config.PortPresetCustom},
		{preset: "", want: config.PortPresetInsecure},
		{preset: "everything", want: config.PortPresetInsecure, wantErr: settings.ErrInvalidPortPreset},
	} {
		t.Run(tc.preset, func(t *testing.T) {
			st := &fakeStore{cfg: config.NetworkDiscoveryConfig{
				Options: config.DiscoveryOptions{
					PortScan: config.PortScanConfig{Preset: config.PortPresetInsecure},
				},
			}}
			err := settings.NewService(st, &fakeSink{}, &fakeApplier{}).Update(settings.Update{
				Options: settings.OptionsUpdate{PortScan: settings.PortScanUpdate{Preset: tc.preset}},
			})
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Update error = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil && st.saved != 0 {
				t.Error("a refused preset was saved")
			}
			if got := st.cfg.Options.PortScan.Preset; got != tc.want {
				t.Errorf("preset = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAddSubnet(t *testing.T) {
	svc, st, sk := newService(config.NetworkDiscoveryConfig{})

	if err := svc.AddSubnet(config.SubnetConfig{CIDR: "10.0.0.0/24", Name: "lan", Enabled: true}); err != nil {
		t.Fatalf("AddSubnet: %v", err)
	}
	if len(st.cfg.TargetNetworks) != 1 {
		t.Fatalf("want 1 subnet, got %d", len(st.cfg.TargetNetworks))
	}
	if len(sk.last) != 1 || sk.last[0] != "10.0.0.0/24" {
		t.Errorf("enabled subnet not synced to scanner: %v", sk.last)
	}

	// Duplicate.
	if err := svc.AddSubnet(config.SubnetConfig{CIDR: "10.0.0.0/24"}); !errors.Is(err, settings.ErrSubnetExists) {
		t.Errorf("duplicate add: want ErrSubnetExists, got %v", err)
	}
	// Invalid CIDR.
	if err := svc.AddSubnet(config.SubnetConfig{CIDR: "not-a-cidr"}); !errors.Is(err, settings.ErrInvalidCIDR) {
		t.Errorf("invalid CIDR: want ErrInvalidCIDR, got %v", err)
	}
}

func TestUpdateAndDeleteSubnet(t *testing.T) {
	svc, st, sk := newService(config.NetworkDiscoveryConfig{
		TargetNetworks: []config.SubnetConfig{{CIDR: "192.168.1.0/24", Name: "old", Enabled: true}},
	})

	if err := svc.UpdateSubnet(config.SubnetConfig{CIDR: "192.168.1.0/24", Name: "new", Enabled: false}); err != nil {
		t.Fatalf("UpdateSubnet: %v", err)
	}
	if st.cfg.TargetNetworks[0].Name != "new" || st.cfg.TargetNetworks[0].Enabled {
		t.Errorf("subnet not updated: %+v", st.cfg.TargetNetworks[0])
	}
	// A toggle sends no name.
	if err := svc.UpdateSubnet(config.SubnetConfig{CIDR: "192.168.1.0/24", Enabled: false}); err != nil {
		t.Fatalf("UpdateSubnet without a name: %v", err)
	}
	if got := st.cfg.TargetNetworks[0].Name; got != "new" {
		t.Errorf("name = %q after a toggle, want new", got)
	}
	// Disabled subnet is excluded from the scanner sync.
	if len(sk.last) != 0 {
		t.Errorf("disabled subnet should not sync: %v", sk.last)
	}

	if err := svc.UpdateSubnet(config.SubnetConfig{CIDR: "10.9.9.0/24"}); !errors.Is(err, settings.ErrSubnetNotFound) {
		t.Errorf("update missing: want ErrSubnetNotFound, got %v", err)
	}

	if err := svc.DeleteSubnet("192.168.1.0/24"); err != nil {
		t.Fatalf("DeleteSubnet: %v", err)
	}
	if len(st.cfg.TargetNetworks) != 0 {
		t.Errorf("subnet not deleted: %+v", st.cfg.TargetNetworks)
	}
	if err := svc.DeleteSubnet("192.168.1.0/24"); !errors.Is(err, settings.ErrSubnetNotFound) {
		t.Errorf("delete missing: want ErrSubnetNotFound, got %v", err)
	}
}

func TestSetOptionsPersistsThenApplies(t *testing.T) {
	st := &fakeStore{cfg: config.NetworkDiscoveryConfig{Enabled: true}}
	ap := &fakeApplier{}
	svc := settings.NewService(st, &fakeSink{}, ap)

	opts := config.DiscoveryOptions{PortScan: config.PortScanConfig{Enabled: true}}
	if err := svc.SetOptions(opts); err != nil {
		t.Fatalf("SetOptions: %v", err)
	}
	if !st.cfg.Options.PortScan.Enabled {
		t.Error("options not persisted")
	}
	if st.saved != 1 {
		t.Errorf("want 1 save, got %d", st.saved)
	}
	if ap.reloads != 1 {
		t.Errorf("want 1 reload, got %d", ap.reloads)
	}
}

func TestSetOptionsReturnsApplyError(t *testing.T) {
	st := &fakeStore{}
	ap := &fakeApplier{err: errors.New("reload failed")}
	svc := settings.NewService(st, &fakeSink{}, ap)

	if err := svc.SetOptions(config.DiscoveryOptions{}); err == nil {
		t.Error("SetOptions should surface the apply error")
	}
	// The save still committed before the apply was attempted.
	if st.saved != 1 {
		t.Errorf("want save committed before apply, got %d saves", st.saved)
	}
}

// Learn is the write half of seed#2695: a network the sweep saw becomes a
// target the operator can switch on, without ever switching it on for them.
func TestLearnAddsDisabledEntries(t *testing.T) {
	svc, st, sink := newService(config.NetworkDiscoveryConfig{})

	added, err := svc.Learn([]learn.Candidate{
		{CIDR: "10.44.10.0/24", Source: learn.SourceRouteTable, Router: "10.44.40.1"},
		{CIDR: "10.44.20.0/24", Source: learn.SourceAddressTable, Router: "10.44.40.2"},
	})
	if err != nil {
		t.Fatalf("Learn() error = %v", err)
	}
	if added != 2 {
		t.Errorf("Learn() added %d, want 2", added)
	}

	got := st.cfg.TargetNetworks
	if len(got) != 2 {
		t.Fatalf("TargetNetworks = %+v, want 2 entries", got)
	}
	for _, subnet := range got {
		if subnet.Enabled {
			t.Errorf("%s is enabled; a learned network is the operator's call", subnet.CIDR)
		}
		if !subnet.Learned {
			t.Errorf("%s is not marked learned", subnet.CIDR)
		}
		if subnet.Name == "" {
			t.Errorf("%s has no name", subnet.CIDR)
		}
	}
	if len(sink.last) != 0 {
		t.Errorf("scanner was given %v; nothing learned is enabled", sink.last)
	}
}

// The learner runs after every sweep. Re-learning must not rewrite the config,
// and above all must not undo an operator who switched a learned network on.
func TestLearnIsIdempotentAndNeverUndoesTheOperator(t *testing.T) {
	svc, st, _ := newService(config.NetworkDiscoveryConfig{
		TargetNetworks: []config.SubnetConfig{
			{CIDR: "10.44.10.0/24", Name: "Ward network", Enabled: true, Learned: true},
			{CIDR: "10.44.20.0/24", Name: "Typed in by hand", Enabled: true},
		},
	})
	saves := st.saved

	added, err := svc.Learn([]learn.Candidate{
		{CIDR: "10.44.10.0/24", Source: learn.SourceRouteTable, Router: "10.44.40.1"},
		{CIDR: "10.44.20.0/24", Source: learn.SourceRouteTable, Router: "10.44.40.1"},
	})
	if err != nil {
		t.Fatalf("Learn() error = %v", err)
	}
	if added != 0 {
		t.Errorf("Learn() added %d, want 0", added)
	}
	if st.saved != saves {
		t.Errorf("config was saved %d extra times; nothing changed", st.saved-saves)
	}

	for _, subnet := range st.cfg.TargetNetworks {
		if !subnet.Enabled {
			t.Errorf("%s was switched off by re-learning", subnet.CIDR)
		}
	}
	if st.cfg.TargetNetworks[1].Learned {
		t.Errorf("an operator's own entry was relabelled as learned")
	}
	if st.cfg.TargetNetworks[0].Name != "Ward network" {
		t.Errorf("Name = %q; a rename by the operator was overwritten", st.cfg.TargetNetworks[0].Name)
	}
}

// Each learned network's name says where it came from. A host route with no
// gateway is on-link, so naming it by its router left "via " dangling with
// nothing after it (seed#2827).
func TestLearnNamesTheSource(t *testing.T) {
	tests := []struct {
		name      string
		candidate learn.Candidate
		want      string
	}{
		{
			name:      "routing table",
			candidate: learn.Candidate{CIDR: "10.44.10.0/24", Source: learn.SourceRouteTable, Router: "10.44.40.1"},
			want:      "Learned from 10.44.40.1 (routing table)",
		},
		{
			name:      "address table",
			candidate: learn.Candidate{CIDR: "10.44.20.0/24", Source: learn.SourceAddressTable, Router: "10.44.40.2"},
			want:      "Learned from 10.44.40.2 (interface addresses)",
		},
		{
			name:      "routed host route",
			candidate: learn.Candidate{CIDR: "10.51.0.0/16", Source: learn.SourceHostRoute, Router: "10.254.200.1"},
			want:      "Learned from this host's route via 10.254.200.1",
		},
		{
			name:      "on-link host route",
			candidate: learn.Candidate{CIDR: "192.168.1.0/24", Source: learn.SourceHostRoute},
			want:      "Learned from this host's on-link route",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, st, _ := newService(config.NetworkDiscoveryConfig{})
			if _, err := svc.Learn([]learn.Candidate{tt.candidate}); err != nil {
				t.Fatalf("Learn() error = %v", err)
			}
			if len(st.cfg.TargetNetworks) != 1 {
				t.Fatalf("TargetNetworks = %+v, want 1 entry", st.cfg.TargetNetworks)
			}
			if got := st.cfg.TargetNetworks[0].Name; got != tt.want {
				t.Errorf("Name = %q, want %q", got, tt.want)
			}
		})
	}
}

// A malformed candidate is dropped rather than persisted: everything downstream
// of TargetNetworks parses the CIDR.
func TestLearnRejectsAMalformedCandidate(t *testing.T) {
	svc, st, _ := newService(config.NetworkDiscoveryConfig{})

	added, err := svc.Learn([]learn.Candidate{{CIDR: "not-a-network", Source: learn.SourceRouteTable}})
	if err != nil {
		t.Fatalf("Learn() error = %v", err)
	}
	if added != 0 || len(st.cfg.TargetNetworks) != 0 {
		t.Errorf("Learn() added %d entries %+v, want none", added, st.cfg.TargetNetworks)
	}
}

// A learned network nobody has answered is offered for review and is never
// handed to the scanner (seed#3108).
func TestPendingListsOnlyUnansweredLearnedNetworks(t *testing.T) {
	svc, _, sink := newService(config.NetworkDiscoveryConfig{
		TargetNetworks: []config.SubnetConfig{
			{CIDR: "192.168.1.0/24", Name: "Typed in by hand"},
			{CIDR: "10.51.0.0/16", Name: "Learned, unanswered", Learned: true},
			{CIDR: "10.51.1.0/24", Name: "Learned, switched on", Enabled: true, Learned: true},
			{CIDR: "10.51.2.0/24", Name: "Learned, dismissed", Learned: true, Decision: config.LearnedDismissed},
			{CIDR: "10.51.3.0/24", Name: "Learned, added then off", Learned: true, Decision: config.LearnedAdded},
		},
	})

	if _, err := svc.Learn([]learn.Candidate{
		{CIDR: "10.51.4.0/24", Source: learn.SourceRouteTable, Router: "10.51.0.1"},
	}); err != nil {
		t.Fatalf("Learn() error = %v", err)
	}

	var got []string
	for _, subnet := range svc.Pending() {
		got = append(got, subnet.CIDR)
	}
	want := []string{"10.51.0.0/16", "10.51.4.0/24"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("Pending() = %v, want %v", got, want)
	}
	if len(sink.last) != 1 || sink.last[0] != "10.51.1.0/24" {
		t.Errorf("scanner was given %v; only the switched-on network may be swept", sink.last)
	}
}

const learnedSummary = "10.51.0.0/16"

func TestDecide(t *testing.T) {
	tests := []struct {
		name        string
		cidr        string
		decision    config.LearnedDecision
		wantErr     error
		wantEnabled bool
	}{
		{name: "add switches it on", cidr: learnedSummary, decision: config.LearnedAdded, wantEnabled: true},
		{name: "dismiss keeps it off", cidr: learnedSummary, decision: config.LearnedDismissed},
		{name: "unknown answer", cidr: learnedSummary, decision: "maybe", wantErr: settings.ErrInvalidDecision},
		{
			name: "operator's own network", cidr: "192.168.1.0/24", decision: config.LearnedAdded,
			wantErr: settings.ErrNotLearned,
		},
		{
			name: "absent network", cidr: "10.99.0.0/24", decision: config.LearnedAdded,
			wantErr: settings.ErrSubnetNotFound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, st, sink := newService(config.NetworkDiscoveryConfig{
				TargetNetworks: []config.SubnetConfig{
					{CIDR: "192.168.1.0/24", Name: "Typed in by hand"},
					{CIDR: learnedSummary, Name: "Learned from 10.51.0.1 (routing table)", Learned: true},
				},
			})

			err := svc.Decide(tt.cidr, tt.decision)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Decide() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				if st.saved != 0 {
					t.Errorf("a refused decision saved the config")
				}
				return
			}

			subnet := st.cfg.TargetNetworks[1]
			if subnet.Decision != tt.decision || subnet.Enabled != tt.wantEnabled {
				t.Errorf("after Decide: %+v, want decision %q enabled %v", subnet, tt.decision, tt.wantEnabled)
			}
			if swept := len(sink.last) == 1 && sink.last[0] == learnedSummary; swept != tt.wantEnabled {
				t.Errorf("scanner was given %v; swept = %v, want %v", sink.last, swept, tt.wantEnabled)
			}
			assertAnswerSticks(t, svc, st)
		})
	}
}

// assertAnswerSticks checks that an answered network leaves the prompt, and
// that the learner seeing it again on the next sweep neither re-offers it nor
// changes the answer.
func assertAnswerSticks(t *testing.T, svc *settings.Service, st *fakeStore) {
	t.Helper()
	if pending := svc.Pending(); len(pending) != 0 {
		t.Errorf("an answered network is still offered: %+v", pending)
	}
	before := st.cfg.TargetNetworks[1]
	added, err := svc.Learn([]learn.Candidate{
		{CIDR: learnedSummary, Source: learn.SourceRouteTable, Router: "10.51.0.1"},
	})
	if err != nil || added != 0 {
		t.Fatalf("Learn() = %d, %v; want 0, nil", added, err)
	}
	if got := st.cfg.TargetNetworks[1]; got != before {
		t.Errorf("re-learning changed the answered network: %+v, was %+v", got, before)
	}
}

// Switching a learned network on in Settings answers its prompt, so switching
// it off again later does not bring the prompt back.
func TestUpdateSubnetAnswersALearnedNetwork(t *testing.T) {
	svc, st, _ := newService(config.NetworkDiscoveryConfig{
		TargetNetworks: []config.SubnetConfig{{CIDR: learnedSummary, Name: "learned", Learned: true}},
	})

	for _, enabled := range []bool{true, false} {
		err := svc.UpdateSubnet(config.SubnetConfig{CIDR: learnedSummary, Name: "learned", Enabled: enabled})
		if err != nil {
			t.Fatalf("UpdateSubnet(enabled=%v): %v", enabled, err)
		}
	}
	if got := st.cfg.TargetNetworks[0].Decision; got != config.LearnedAdded {
		t.Errorf("Decision = %q, want %q", got, config.LearnedAdded)
	}
	if pending := svc.Pending(); len(pending) != 0 {
		t.Errorf("Pending() = %+v; the operator already answered", pending)
	}
}

func TestAddScope(t *testing.T) {
	svc, st, sk := newService(config.NetworkDiscoveryConfig{
		DHCPScopes: []config.DHCPScope{{Name: "Office", Start: "10.44.20.100", End: "10.44.20.199"}},
	})

	for name, tc := range map[string]struct {
		start, end string
		want       error
	}{
		"reversed":             {start: "10.44.30.9", end: "10.44.30.1", want: ipam.ErrInvalidScope},
		"IPv6":                 {start: "2001:db8::1", end: "2001:db8::9", want: ipam.ErrInvalidScope},
		"overlaps the office":  {start: "10.44.20.50", end: "10.44.20.100", want: settings.ErrScopeOverlaps},
		"inside the office":    {start: "10.44.20.120", end: "10.44.20.130", want: settings.ErrScopeOverlaps},
		"surrounds the office": {start: "10.44.20.1", end: "10.44.20.254", want: settings.ErrScopeOverlaps},
	} {
		if err := svc.AddScope(name, tc.start, tc.end); !errors.Is(err, tc.want) {
			t.Errorf("%s: AddScope err = %v, want %v", name, err, tc.want)
		}
	}
	if st.saved != 0 {
		t.Fatalf("a rejected scope was saved %d times", st.saved)
	}

	if err := svc.AddScope("Lab", "10.44.20.200", "10.44.20.250"); err != nil {
		t.Fatalf("AddScope adjacent range: %v", err)
	}
	want := []config.DHCPScope{
		{Name: "Office", Start: "10.44.20.100", End: "10.44.20.199"},
		{Name: "Lab", Start: "10.44.20.200", End: "10.44.20.250"},
	}
	if len(st.cfg.DHCPScopes) != len(want) || st.cfg.DHCPScopes[1] != want[1] {
		t.Fatalf("DHCPScopes = %+v, want %+v", st.cfg.DHCPScopes, want)
	}
	if sk.last != nil {
		t.Errorf("a scope is not a sweep target, but the scanner was re-synced with %v", sk.last)
	}
}

func TestScopesSkipsAHandEditedRange(t *testing.T) {
	svc, _, _ := newService(config.NetworkDiscoveryConfig{
		DHCPScopes: []config.DHCPScope{
			{Start: "10.44.20.199", End: "10.44.20.100"},
			{Name: "Office", Start: "10.44.20.100", End: "10.44.20.199"},
		},
	})
	scopes := svc.Scopes()
	if len(scopes) != 1 || scopes[0].Name != "Office" {
		t.Fatalf("Scopes = %+v, want only Office", scopes)
	}
}

func TestDeleteScope(t *testing.T) {
	svc, st, _ := newService(config.NetworkDiscoveryConfig{
		DHCPScopes: []config.DHCPScope{
			{Start: "10.44.20.100", End: "10.44.20.199"},
			{Start: "10.44.30.100", End: "10.44.30.199"},
		},
	})
	if err := svc.DeleteScope("10.44.40.100"); !errors.Is(err, settings.ErrScopeNotFound) {
		t.Fatalf("DeleteScope absent err = %v, want ErrScopeNotFound", err)
	}
	if err := svc.DeleteScope("10.44.20.100"); err != nil {
		t.Fatalf("DeleteScope: %v", err)
	}
	if len(st.cfg.DHCPScopes) != 1 || st.cfg.DHCPScopes[0].Start != "10.44.30.100" {
		t.Fatalf("DHCPScopes = %+v, want only 10.44.30.100", st.cfg.DHCPScopes)
	}
}

func TestUpdateRefusesAShortScanLimit(t *testing.T) {
	for ms, want := range map[int64]error{
		-1: settings.ErrScanTimeoutTooShort, 1: settings.ErrScanTimeoutTooShort,
		19_999: settings.ErrScanTimeoutTooShort, 20_000: nil, 0: nil,
	} {
		svc, st, _ := newService(config.NetworkDiscoveryConfig{ScanTimeout: 45 * time.Second})
		if err := svc.Update(settings.Update{ScanTimeoutMs: ms}); !errors.Is(err, want) {
			t.Errorf("Update(%d ms) = %v, want %v", ms, err, want)
		}
		if want != nil && st.cfg.ScanTimeout != 45*time.Second {
			t.Errorf("a refused limit of %d ms was stored as %v", ms, st.cfg.ScanTimeout)
		}
	}
}
