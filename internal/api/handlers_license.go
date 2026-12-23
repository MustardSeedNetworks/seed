// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"errors"
	"net/http"
	"sync"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	fnd "github.com/MustardSeedNetworks/roots/pkg/license"

	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// The audit log's actions for a license entered or a trial started in Settings.
const (
	auditLicenseActivated    = "license.activated"
	auditLicenseTrialStarted = "license.trial_started"
)

// trialEdition is what the UI calls Pro on a trial.
const trialEdition = "Trial"

// LicenseActivateRequest is the body of POST /api/v1/license/activate.
type LicenseActivateRequest struct {
	LicenseKey string `json:"licenseKey"`
}

// LicenseSavedResponse answers a license or trial saved from Settings. Seed
// fixes its edition when it starts, so it runs on Edition after a restart.
type LicenseSavedResponse struct {
	Edition string `json:"edition"`
}

// savedLicense is the edition Settings saved since this start. Its lock also
// makes the saves one at a time.
type savedLicense struct {
	mu  sync.Mutex
	now string
}

func (l *savedLicense) edition() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.now
}

// handleLicenseActivate saves a license key, as `seed license activate` does.
func (s *Server) handleLicenseActivate(w http.ResponseWriter, r *http.Request) {
	var req LicenseActivateRequest
	if !decodeJSONStrict(w, r, &req, MaxBodySizeJSON) {
		return
	}
	s.saveLicense(w, r, auditLicenseActivated, func(m *license.Manager) (string, error) {
		res := m.Activate(req.LicenseKey)
		if !res.Success {
			return "", keyRefused(res)
		}
		return license.Tier(res.Tier).String(), nil
	})
}

// handleLicenseTrial starts the trial, as `seed license trial` does.
func (s *Server) handleLicenseTrial(w http.ResponseWriter, r *http.Request) {
	s.saveLicense(w, r, auditLicenseTrialStarted, func(m *license.Manager) (string, error) {
		if m.IsActivated() {
			return "", apierr.New(apierr.Conflict, "This Seed already has a license or a trial.",
				"If the page still shows the Free edition, restart Seed.")
		}
		res := m.StartTrial()
		if !res.Success {
			return "", trialRefused(m, res)
		}
		return trialEdition, nil
	})
}

// saveLicense runs save on a manager that has just read the file, so it sees
// what `seed license` wrote since Seed started and a trial never replaces it.
func (s *Server) saveLicense(
	w http.ResponseWriter, r *http.Request, action string, save func(*license.Manager) (string, error),
) {
	s.licenseSaved.mu.Lock()
	defer s.licenseSaved.mu.Unlock()

	mgr, err := s.newLicenseManager()
	if err != nil {
		logging.FromContext(r.Context()).ErrorContext(r.Context(), "license manager init failed", "error", err)
		writeErr(w, r, apierr.New(apierr.Unavailable, "Seed cannot read or write its license on this computer.",
			"Run `seed license status` on it to see why."))
		return
	}
	before := license.EffectiveTier(mgr).String()
	edition, err := save(mgr)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	s.licenseSaved.now = edition
	s.recordAudit(r, action, "license", "edition",
		map[string]string{"edition": before}, map[string]string{"edition": edition})
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, LicenseSavedResponse{Edition: edition})
}

// keyRefused is why a key was not saved. Without a reason the key was good and
// the file could not be written.
func keyRefused(res *license.ActivationResult) error {
	if res.Reason == "" {
		return errLicenseNotSaved(res)
	}
	return apierr.Invalid("licenseKey", res.Message, res.Hint)
}

// trialRefused is why a trial was not started.
func trialRefused(m *license.Manager, res *license.ActivationResult) error {
	switch {
	case !m.LoadStatus().Usable():
		return apierr.New(apierr.Conflict,
			"There is a license on this computer that Seed cannot use. A trial does not replace it.",
			"Enter your license key again, or run `seed license status` on that computer to see why.")
	case res.Reason == fnd.ReasonExpired:
		return apierr.New(apierr.Conflict, res.Message, res.Hint)
	case res.IsTrialMode:
		return apierr.New(apierr.Conflict, "The trial on this computer has already been used.",
			"Enter a license key to use the paid features.")
	default:
		return errLicenseNotSaved(res)
	}
}

func errLicenseNotSaved(res *license.ActivationResult) error {
	return apierr.Wrap(errors.New(res.Message), apierr.Internal, "Seed could not save the license.",
		"Check that the disk is not full and that Seed's account can write its settings directory, then try again.")
}
