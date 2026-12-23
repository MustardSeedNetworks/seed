// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"errors"
	"net/http"
	"sync"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	fnd "github.com/MustardSeedNetworks/roots/pkg/license"

	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// The audit log's actions for a license entered or a trial started in Settings.
const (
	auditLicenseActivated    = "license.activated"
	auditLicenseTrialStarted = "license.trial_started"
	auditLicenseRefused      = "license.refused"
)

// licenseReplaceField names the confirmation a 409 asks for before a key
// replaces a license that still works.
const licenseReplaceField = "replace"

// trialEdition is what the UI calls Pro on a trial.
const trialEdition = "Trial"

// LicenseActivateRequest is the body of POST /api/v1/license/activate.
type LicenseActivateRequest struct {
	LicenseKey string `json:"licenseKey"`
	// Replace confirms that the key may replace a license that still works.
	Replace bool `json:"replace,omitempty"`
}

// LicenseSavedResponse answers a license or trial saved from Settings. Seed
// fixes its edition when it starts, so it runs on Edition after a restart.
type LicenseSavedResponse struct {
	Edition string `json:"edition"`
}

// savedLicense is the edition Settings saved since this start.
type savedLicense struct {
	// saving makes the saves one at a time. mu guards now alone, so reading the
	// status never waits for the disk.
	saving sync.Mutex
	mu     sync.Mutex
	now    string
}

func (l *savedLicense) edition() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.now
}

func (l *savedLicense) set(edition string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.now = edition
}

// licenseRefusal is why nothing was saved: err for the administrator, reason
// for the audit log. A request that only has to be confirmed has no reason.
type licenseRefusal struct {
	reason string
	err    error
}

// handleLicenseActivate saves a license key, as `seed license activate` does.
// A key that would replace a license that still works is saved only once the
// administrator has confirmed that, with their password.
func (s *Server) handleLicenseActivate(w http.ResponseWriter, r *http.Request) {
	var req LicenseActivateRequest
	if !decodeJSONStrict(w, r, &req, MaxBodySizeLicense) {
		return
	}
	s.saveLicense(w, r, auditLicenseActivated, func(m *license.Manager) (string, *licenseRefusal) {
		key := s.keyVerifier().Validate(req.LicenseKey)
		if !key.Valid {
			return "", &licenseRefusal{
				reason: string(key.Reason),
				err:    apierr.Invalid("licenseKey", key.ErrorMsg, key.Hint),
			}
		}
		if m.IsActivated() && !m.GetState().IsTrialMode {
			if !req.Replace {
				return "", &licenseRefusal{err: errReplacesLicense(r, license.EffectiveTier(m), license.Tier(key.Tier))}
			}
			if err := s.checkStepUp(r); err != nil {
				return "", &licenseRefusal{err: err}
			}
		}
		res := m.Activate(req.LicenseKey)
		if !res.Success {
			return "", errLicenseNotSaved(res)
		}
		return license.Tier(res.Tier).String(), nil
	})
}

// handleLicenseTrial starts the trial, as `seed license trial` does.
func (s *Server) handleLicenseTrial(w http.ResponseWriter, r *http.Request) {
	s.saveLicense(w, r, auditLicenseTrialStarted, func(m *license.Manager) (string, *licenseRefusal) {
		if m.IsActivated() {
			return "", &licenseRefusal{reason: "active", err: apierr.New(apierr.Conflict,
				"This Seed already has a license or a trial.",
				"If the page still shows the Free edition, restart Seed.")}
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
	w http.ResponseWriter, r *http.Request, action string,
	save func(*license.Manager) (string, *licenseRefusal),
) {
	s.licenseSaved.saving.Lock()
	defer s.licenseSaved.saving.Unlock()

	mgr, err := s.newLicenseManager()
	if err != nil {
		logging.FromContext(r.Context()).ErrorContext(r.Context(), "license manager init failed", "error", err)
		writeErr(w, r, apierr.New(apierr.Unavailable, "Seed cannot read or write its license on this computer.",
			"Run `seed license status` on it to see why."))
		return
	}
	before := license.EffectiveTier(mgr).String()
	edition, refused := save(mgr)
	if refused != nil {
		if refused.reason != "" {
			s.recordAudit(r, auditLicenseRefused, "license", "edition",
				nil, map[string]string{"attempt": action, "reason": refused.reason})
		}
		writeErr(w, r, refused.err)
		return
	}
	s.licenseSaved.set(edition)
	s.recordAudit(r, action, "license", "edition",
		map[string]string{"edition": before}, map[string]string{"edition": edition})
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, LicenseSavedResponse{Edition: edition})
}

// errReplacesLicense asks for the confirmation, naming both editions.
func errReplacesLicense(r *http.Request, current, next license.Tier) error {
	loc := i18n.FromRequest(r)
	return apierr.New(apierr.Conflict,
		loc.TWithData("errors.license.replaces", map[string]any{"current": current.String(), "next": next.String()}),
		loc.T("errors.license.replacesHint")).WithField(licenseReplaceField)
}

// trialRefused is why a trial was not started.
func trialRefused(m *license.Manager, res *license.ActivationResult) *licenseRefusal {
	switch {
	case !m.LoadStatus().Usable():
		return &licenseRefusal{reason: m.LoadStatus().String(), err: apierr.New(apierr.Conflict,
			"There is a license on this computer that Seed cannot use. A trial does not replace it.",
			"Enter your license key again, or run `seed license status` on that computer to see why.")}
	case license.InactiveReason(m) == license.ReasonOtherDevice:
		return &licenseRefusal{reason: license.ReasonOtherDevice, err: apierr.New(apierr.Conflict,
			"There is a license on this computer that was activated on another one. A trial does not replace it.",
			fnd.ReasonWrongDevice.Hint())}
	case res.Reason == fnd.ReasonExpired:
		return &licenseRefusal{reason: string(res.Reason), err: apierr.New(apierr.Conflict, res.Message, res.Hint)}
	case res.IsTrialMode:
		return &licenseRefusal{reason: license.ReasonTrialExpired, err: apierr.New(apierr.Conflict,
			"The trial on this computer has already been used.",
			"Enter a license key to use the paid features.")}
	default:
		return errLicenseNotSaved(res)
	}
}

// errLicenseNotSaved is a good key or trial that could not be written. The
// cause names a path on the host, so it is logged and not sent.
func errLicenseNotSaved(res *license.ActivationResult) *licenseRefusal {
	return &licenseRefusal{reason: "not_saved", err: apierr.Wrap(errors.New(res.Message), apierr.Internal,
		"Seed could not save the license.",
		"Check that the disk is not full and that Seed's account can write its settings directory, then try again.")}
}
