// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	fnd "github.com/MustardSeedNetworks/roots/pkg/license"

	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/license/licensetest"
)

const (
	activatePath = "/api/v1/license/activate"
	trialPath    = "/api/v1/license/trial"
)

// licenseServer is a routed server on Free that accepts keys from issuer.
func licenseServer(t *testing.T) (*browsers, licensetest.Issuer) {
	t.Helper()
	s, _ := stepUpServer(t)
	s.licenseDir = t.TempDir()
	issuer := licensetest.NewIssuer(t)
	s.licenseVerifier = issuer.Verifier
	return newBrowsers(s), issuer
}

func activateBody(t *testing.T, key string, replace bool) string {
	t.Helper()
	return jsonBody(t, LicenseActivateRequest{LicenseKey: key, Replace: replace})
}

func savedEdition(t *testing.T, s *Server) string {
	t.Helper()
	mgr, err := s.newLicenseManager()
	if err != nil {
		t.Fatal(err)
	}
	if mgr.IsTrialValid() {
		return trialEdition
	}
	return license.EffectiveTier(mgr).String()
}

// licenseRoute is a server and a request to one of the routes that would save.
func licenseRoute(t *testing.T, path string) (*browsers, string) {
	t.Helper()
	ss, issuer := licenseServer(t)
	if path == trialPath {
		return ss, "{}"
	}
	return ss, activateBody(t, issuer.Key(t, license.TierPro, time.Time{}), false)
}

func TestLicenseRoutesAdmitOnlyAnAdministrator(t *testing.T) {
	for _, path := range []string{activatePath, trialPath} {
		ss, body := licenseRoute(t, path)
		noCSRF := ss.request(t, http.MethodPost, path, "admin", body)
		noCSRF.Header.Del("X-Csrf-Token")
		for name, refused := range map[string]struct {
			req  *http.Request
			want int
		}{
			"no session":    {httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)), http.StatusUnauthorized},
			"an operator":   {ss.request(t, http.MethodPost, path, "oper", body), http.StatusForbidden},
			"no CSRF token": {noCSRF, http.StatusForbidden},
		} {
			if w := serveRouted(ss.s, refused.req); w.Code != refused.want {
				t.Errorf("%s, %s: %d %s, want %d", path, name, w.Code, w.Body, refused.want)
			}
		}
		if got := savedEdition(t, ss.s); got != license.TierFree.String() {
			t.Fatalf("%s: a refused request saved %s", path, got)
		}
		if w := serveRouted(ss.s, ss.request(t, http.MethodPost, path, "admin", body)); w.Code != http.StatusOK {
			t.Errorf("%s, admin: %d %s", path, w.Code, w.Body)
		}
	}
}

func TestLicenseRoutesAreLimited(t *testing.T) {
	for _, path := range []string{activatePath, trialPath} {
		ss, body := licenseRoute(t, path)
		var last int
		for range endpointMaxRequests + 1 {
			last = serveRouted(ss.s, ss.request(t, http.MethodPost, path, "admin", body)).Code
		}
		if last != http.StatusTooManyRequests {
			t.Errorf("%s: the request over the limit got %d", path, last)
		}
	}
	ss, _ := licenseServer(t)
	large := activateBody(t, strings.Repeat("k", int(MaxBodySizeLicense)), false)
	if w := serveRouted(
		ss.s,
		ss.request(t, http.MethodPost, activatePath, "admin", large),
	); !strings.Contains(w.Body.String(), "larger than the 8 KiB") {
		t.Errorf("a large body: %d %s", w.Code, w.Body)
	}
}

// A license that still works is replaced only once the administrator has
// confirmed it and entered their password. A first key needs neither.
func TestLicenseKeyReplacesAWorkingLicenseOnlyWhenConfirmed(t *testing.T) {
	ss, issuer := licenseServer(t)
	send := func(key string, replace bool, token string) *httptest.ResponseRecorder {
		req := ss.request(t, http.MethodPost, activatePath, "admin", activateBody(t, key, replace))
		req.Header.Set(stepUpHeader, token)
		return serveRouted(ss.s, req)
	}
	starter, pro := issuer.Key(t, license.TierStarter, time.Time{}), issuer.Key(t, license.TierPro, time.Time{})

	if w := postLicense(t, ss.s.handleLicenseTrial, ""); w.Code != http.StatusOK {
		t.Fatalf("trial: %d %s", w.Code, w.Body)
	}
	if w := send(starter, false, ""); w.Code != http.StatusOK {
		t.Fatalf("the first key, over a trial: %d %s", w.Code, w.Body)
	}

	w := send(pro, false, "")
	if w.Code != http.StatusConflict || decodeErr(t, w).Field != licenseReplaceField ||
		!strings.Contains(w.Body.String(), "Current edition: Starter. New edition: Pro.") {
		t.Errorf("unconfirmed: %d %s", w.Code, w.Body)
	}
	if w = send(pro, true, ""); !isStepUpRefusal(t, w) {
		t.Errorf("no password: %d %s", w.Code, w.Body)
	}
	if w = postLicense(
		t,
		ss.s.handleLicenseActivate,
		activateBody(t, "MSN1.a.b", true),
	); w.Code != http.StatusBadRequest {
		t.Errorf("a bad key asks for the password: %d %s", w.Code, w.Body)
	}
	if got := savedEdition(t, ss.s); got != license.TierStarter.String() {
		t.Fatalf("a refused request saved %s", got)
	}
	if w = send(
		pro,
		true,
		adminStepUp(t, ss),
	); w.Code != http.StatusOK ||
		savedEdition(t, ss.s) != license.TierPro.String() {
		t.Errorf("confirmed: %d %s", w.Code, w.Body)
	}
}

func TestLicenseTrialNeverReplacesALicense(t *testing.T) {
	issuer := licensetest.NewIssuer(t)
	paid := func(exp time.Time, device string) license.ActivationState {
		return license.ActivationState{
			LicenseKey: issuer.Key(t, license.TierPro, exp),
			DeviceHash: device,
			ExpiresAt:  exp,
		}
	}
	tampered := paid(time.Time{}, thisDevice(t))
	tampered.LicenseKey += "x"
	for name, tc := range map[string]struct {
		state  license.ActivationState
		says   string
		reason string
	}{
		"ended":          {paid(time.Now().Add(-time.Hour), thisDevice(t)), "expired", "expired"},
		"another device": {paid(time.Time{}, "another-device"), "activated on another one", "otherDevice"},
		"tampered":       {tampered, "cannot use", "unverified"},
		"working":        {paid(time.Time{}, thisDevice(t)), "already has a license", "active"},
	} {
		t.Run(name, func(t *testing.T) {
			db := newTestDB(t)
			s := auditedServer(t, db, t.TempDir())
			s.licenseVerifier = issuer.Verifier
			licensetest.WriteState(t, s.licenseDir, tc.state)
			refusedLicense(t, s, s.handleLicenseTrial, "", http.StatusConflict, tc.says)
			if got := auditedRefusals(t, db); !strings.Contains(got, `"reason":"`+tc.reason+`"`) {
				t.Errorf("audit: %s", got)
			}
		})
	}
}

// What a failed save tells the caller, the audit log and the file's mode.
func TestLicenseKeyStaysOutOfErrorsAndTheAuditLog(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes mean nothing on Windows")
	}
	issuer, db, dir := licensetest.NewIssuer(t), newTestDB(t), t.TempDir()
	s := auditedServer(t, db, dir)
	s.licenseVerifier = issuer.Verifier
	key := issuer.Key(t, license.TierPro, time.Time{})

	// The store refuses a directory that others can write to.
	if err := os.Chmod(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	failed := postLicense(t, s.handleLicenseActivate, activateBody(t, key, false))
	if failed.Code != http.StatusInternalServerError || strings.Contains(failed.Body.String(), dir) {
		t.Errorf("not saved: %d %s", failed.Code, failed.Body)
	}
	foreign := licensetest.NewIssuer(t).Key(t, license.TierPro, time.Time{})
	forged := postLicense(t, s.handleLicenseActivate, activateBody(t, foreign, false))
	if forged.Code != http.StatusBadRequest {
		t.Errorf("forged: %d %s", forged.Code, forged.Body)
	}
	audit := auditedRefusals(t, db)
	for _, reason := range []string{"not_saved", string(fnd.ReasonBadSignature)} {
		if !strings.Contains(audit, reason) {
			t.Errorf("no %s in the audit log: %s", reason, audit)
		}
	}
	for _, said := range []string{failed.Body.String(), forged.Body.String(), audit} {
		if strings.Contains(said, key[:20]) {
			t.Errorf("the key is in %s", said)
		}
	}

	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if saved := postLicense(t, s.handleLicenseActivate, activateBody(t, key, false)); saved.Code != http.StatusOK {
		t.Fatalf("saved: %d %s", saved.Code, saved.Body)
	}
	info, err := os.Stat(licensetest.Path(dir))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the license file: %v, %v", info, err)
	}
}

// atOnce runs both handlers together and returns their answers.
func atOnce(t *testing.T, first, second func() *httptest.ResponseRecorder) (int, int) {
	t.Helper()
	var wg sync.WaitGroup
	var a, b int
	wg.Go(func() { a = first().Code })
	wg.Go(func() { b = second().Code })
	wg.Wait()
	return a, b
}

func TestLicenseSavesAtTheSameTime(t *testing.T) {
	issuer := licensetest.NewIssuer(t)
	key := activateBody(t, issuer.Key(t, license.TierStarter, time.Time{}), false)
	for range 20 {
		s := &Server{licenseDir: t.TempDir(), licenseVerifier: issuer.Verifier}
		trial := func() *httptest.ResponseRecorder { return postLicense(t, s.handleLicenseTrial, "") }
		a, b := atOnce(t, trial, trial)
		if min(a, b) != http.StatusOK || max(a, b) != http.StatusConflict {
			t.Fatalf("two trials: %d and %d", a, b)
		}

		s = &Server{licenseDir: t.TempDir(), licenseVerifier: issuer.Verifier}
		saved, tried := atOnce(t, func() *httptest.ResponseRecorder {
			return postLicense(t, s.handleLicenseActivate, key)
		}, trial)
		if saved != http.StatusOK || (tried != http.StatusOK && tried != http.StatusConflict) {
			t.Fatalf("a key and a trial: %d and %d", saved, tried)
		}
		if got := savedEdition(t, s); got != license.TierStarter.String() || s.licenseSaved.edition() != got {
			t.Fatalf("a trial replaced the key: %s on disk, %s to restart for", got, s.licenseSaved.edition())
		}
	}
}
