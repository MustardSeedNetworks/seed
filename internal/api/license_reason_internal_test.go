// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	fnd "github.com/MustardSeedNetworks/roots/pkg/license"

	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/license/licensetest"
)

func readJSON(t *testing.T, into any, path ...string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(path...))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, into); err != nil {
		t.Fatal(err)
	}
}

// Fails when roots gives a reason that Seed has no sentences for.
func TestEveryLicenseReasonHasItsSentences(t *testing.T) {
	t.Parallel()
	for _, language := range []string{"en", "es"} {
		var sentences struct {
			License struct {
				Reason map[fnd.Reason]struct{ Message, Hint string } `json:"reason"`
			} `json:"license"`
		}
		readJSON(t, &sentences, "..", "i18n", "locales", language, "errors.json")
		for _, reason := range fnd.Reasons() {
			if said := sentences.License.Reason[reason]; said.Message == "" || said.Hint == "" {
				t.Errorf("%s: no sentences for %q: %+v", language, reason, said)
			}
		}
		if got, want := len(sentences.License.Reason), len(fnd.Reasons()); got != want {
			t.Errorf("%s: sentences for %d reasons, roots has %d", language, got, want)
		}
	}
}

// The page knows the reasons of the schema, so each that Seed gives is there and
// has its sentence.
func TestEveryStatusReasonIsInTheSchemaAndOnThePage(t *testing.T) {
	t.Parallel()
	given := []string{
		license.ReasonExpired, license.ReasonTrialExpired, license.ReasonTrialStart, license.ReasonOtherDevice,
		license.ReasonWithdrawn, license.ReasonNewerVersion,
		license.ReasonMisplaced, license.ReasonMissing, license.ReasonUnavailable,
	}
	for status := fnd.StatusLoaded; status <= fnd.StatusUnverified; status++ {
		if !status.Usable() {
			given = append(given, status.String())
		}
	}
	slices.Sort(given)

	var schema struct {
		Defs map[string]struct {
			Properties map[string]struct{ Enum []string } `json:"properties"`
		} `json:"$defs"`
	}
	readJSON(t, &schema, "..", "..", "docs", "schemas", "api", "license-status-response.schema.json")
	known := schema.Defs["LicenseStatusResponse"].Properties["reason"].Enum
	slices.Sort(known)
	if !slices.Equal(known, given) {
		t.Errorf("the schema has %v, Seed gives %v", known, given)
	}
	for _, language := range []string{"en", "es"} {
		var texts struct {
			LicenseNotice struct{ Reason map[string]string } `json:"licenseNotice"`
		}
		readJSON(t, &texts, "..", "i18n", "locales", language, "common.json")
		for _, reason := range given {
			if texts.LicenseNotice.Reason[reason] == "" {
				t.Errorf("%s: no sentence for %q", language, reason)
			}
		}
	}
}

// Removing a trial or a license offers no trial again, the refusal says why, and
// a key still activates.
func TestARemovedLicenseBringsNoTrial(t *testing.T) {
	t.Parallel()
	issuer := licensetest.NewIssuer(t)
	key := issuer.Key(t, license.TierPro, time.Time{})
	for name, use := range map[string]func(*license.Manager) *license.ActivationResult{
		"trial":   (*license.Manager).StartTrial,
		"license": func(m *license.Manager) *license.ActivationResult { return m.Activate(key) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := newTestDB(t)
			s := auditedServer(t, db, t.TempDir())
			s.licenseVerifier = issuer.Verifier
			mgr, err := s.newLicenseManager()
			if err != nil {
				t.Fatal(err)
			}
			if res := use(mgr); !res.Success {
				t.Fatal(res.Message)
			}
			if err = mgr.Deactivate(); err != nil {
				t.Fatal(err)
			}
			s.initLicense()

			if got := licenseStatusJSON(t, s); got.TrialAvailable || got.Activated || got.Reason != "" {
				t.Errorf("status after the removal: %+v", got)
			}
			refusedLicense(t, s, s.handleLicenseTrial, "", http.StatusConflict, "already had a license or a trial")
			if got := auditedRefusals(t, db); !strings.Contains(got, `"reason":"trial_used"`) {
				t.Errorf("audit: %s", got)
			}
			if w := postLicense(t, s.handleLicenseActivate, activateBody(t, key, false)); w.Code != http.StatusOK {
				t.Errorf("a key after the removal: %d %s", w.Code, w.Body)
			}
		})
	}
}

// A refusal is said in the language of the page.
func TestLicenseRefusalsAreTranslated(t *testing.T) {
	t.Parallel()
	r := httptest.NewRequest(http.MethodPost, trialPath, http.NoBody)
	r = r.WithContext(context.WithValue(r.Context(), i18n.LocalizerKey, i18n.NewLocalizer("es")))
	for name, tc := range map[string]struct {
		refused *licenseRefusal
		status  int
		says    string
	}{
		"a withdrawn key": {
			keyRefused(r, fnd.ReasonWithdrawn, time.Time{}), http.StatusBadRequest, "ya no es válida",
		},
		"a key that ended": {
			keyRefused(r, fnd.ReasonExpired, time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)),
			http.StatusBadRequest, "caducó el 2026-12-23 (UTC)",
		},
		"a trial over a withdrawn key": {
			trialRefusal(r, license.ReasonWithdrawn, false, &license.ActivationResult{}),
			http.StatusConflict, "obtener una clave nueva",
		},
		"a trial over a license of a newer version": {
			trialRefusal(r, license.ReasonNewerVersion, false, &license.ActivationResult{}),
			http.StatusConflict, "Vuelva a instalar la versión de Seed que guardó la licencia",
		},
		"a trial after a removal": {
			trialRefusal(r, "", true, &license.ActivationResult{Reason: fnd.ReasonTrialUsed}),
			http.StatusConflict, "ya tuvo una licencia o una prueba",
		},
	} {
		w := httptest.NewRecorder()
		writeErr(w, r, tc.refused.err)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.says) {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
}

// A damaged license file never keeps Seed from starting or from being ready, and
// the readiness answer, which anyone can read, does not mention the license.
func TestADamagedLicenseFileIsOnlyAWarning(t *testing.T) {
	db := newTestDB(t)
	s := auditedServer(t, db, t.TempDir())
	if err := os.WriteFile(licensetest.Path(s.licenseDir), []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	logs := captureLogs(t, s.initLicense)

	if got := s.effectiveTier(); got != license.TierFree {
		t.Errorf("the edition is %s", got)
	}
	w := httptest.NewRecorder()
	s.handleHealthReady(w, httptest.NewRequest(http.MethodGet, "/health/ready", http.NoBody))
	if w.Code != http.StatusOK || strings.Contains(strings.ToLower(w.Body.String()), "licen") {
		t.Errorf("readiness: %d %s", w.Code, w.Body)
	}
	if len(logs) != 1 || logs[0]["msg"] != "the stored license is not in use" || logs[0]["level"] != "WARN" {
		t.Errorf("logs: %v", logs)
	}
}

// The reason is found under the errors that callers add around it.
func TestReasonOfAWrappedRejection(t *testing.T) {
	t.Parallel()
	typed := &fnd.RejectError{Reason: fnd.ReasonNoMachineID, Message: "no machine ID"}
	if got := license.RejectedFor(errors.Join(errors.New("start"), typed)); got != fnd.ReasonNoMachineID {
		t.Errorf("reason %q", got)
	}
	if got := license.RejectedFor(errors.New("disk")); got != "" {
		t.Errorf("reason %q for another error", got)
	}
}
