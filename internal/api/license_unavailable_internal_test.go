// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"slices"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/engine"
	"github.com/MustardSeedNetworks/seed/internal/license"
)

// startWithoutLicensing starts Seed on a host where no license manager can be
// built.
func startWithoutLicensing(t *testing.T, persist *app.Persistence) *Server {
	t.Helper()
	s := &Server{
		licenseDir: "not/absolute",
		persist:    persist,
		config:     config.DefaultConfig(),
		engines:    engine.NewRegistry(nil),
	}
	s.initLicense()
	s.auditLicense(t.Context())
	if s.licenseMgr != nil {
		t.Fatal("a manager was built")
	}
	return s
}

func TestWithoutLicensingSeedRunsAsFree(t *testing.T) {
	t.Parallel()
	s := startWithoutLicensing(t, app.NewPersistence(newTestDB(t)))

	if got := s.effectiveTier(); got != license.TierFree {
		t.Errorf("the edition is %s", got)
	}
	for _, feature := range license.FeaturesForTier(license.TierPro) {
		if s.hasFeature(feature) {
			t.Errorf("%s is granted", feature)
		}
	}
	if s.licenseAllowsMultiUser() {
		t.Error("a second account is allowed")
	}
	if got := s.pollingTargetLimit(); got != freePollingTargets {
		t.Errorf("polling targets: %d", got)
	}
	if got := s.dnsServerLimit(); got != freeDNSServers {
		t.Errorf("DNS servers: %d", got)
	}
	if got := s.certCheckLimit(); got != freeCertChecks {
		t.Errorf("certificate checks: %d", got)
	}

	all := []string{"probe", "retention", "snmp-poller", "alert-listener-pipeline", "syslog-udp", "snmp-anomaly"}
	for _, name := range all {
		if err := s.registerEngineIfLicensed(&gatingTestEngine{name: name}); err != nil {
			t.Fatal(err)
		}
	}
	var ran []string
	for _, e := range s.engines.Engines() {
		ran = append(ran, e.Name())
	}
	if want := []string{"probe", "retention"}; !slices.Equal(ran, want) {
		t.Errorf("engines %v, want %v", ran, want)
	}
}

// The page has to say why, and that the last run had more.
func TestWithoutLicensingTheStatusSaysWhy(t *testing.T) {
	t.Parallel()
	persist := app.NewPersistence(newTestDB(t))
	before := &Server{persist: persist, licenseMgr: licenseManagerAt(t, license.TierPro)}
	before.licenseHistory = app.NewLicenseHistory(persist, timeNow)
	store := license.StoreAt(t.TempDir())
	before.reportLicense(t.Context(), store, nil)

	s := startWithoutLicensing(t, persist)
	got := licenseStatusJSON(t, s)
	if got.Tier != license.TierFree.String() || got.Activated || got.CanMintTokens || len(got.Features) != 0 {
		t.Errorf("the status grants more than Free: %+v", got)
	}
	if got.Reason != license.ReasonUnavailable || got.Fix == nil || got.Fix.Command == "" {
		t.Errorf("reason %q, fix %+v", got.Reason, got.Fix)
	}
	if pro := license.TierPro.String(); got.PreviousTier != pro || got.HistoryTier != pro {
		t.Errorf("previous edition %q, history of %q, want Pro for both", got.PreviousTier, got.HistoryTier)
	}
}

// Every start without licensing keeps the last paid edition's history, not only
// the first.
func TestStartsWithoutLicensingKeepThePaidHistory(t *testing.T) {
	t.Parallel()
	db := newTestDB(t)
	startAndPurge(t, db, licensed(t))
	addRollups(t, db)
	for _, start := range []string{"first start without licensing", "second start without licensing"} {
		s := startAndPurge(t, db, "not/absolute")
		wantRollups(t, db, start, 1)
		if got := s.licenseHistory.Current().Edition; got != license.TierPro {
			t.Errorf("%s: history is kept by the limits of %s", start, got)
		}
	}
}
