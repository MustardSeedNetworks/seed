// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"errors"
	"net/http"
	"sync"
	"time"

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
// replaces a license that still works, or ends a trial.
const licenseReplaceField = "replace"

// trialEdition is what the UI calls Pro on a trial.
const trialEdition = "Trial"

// LicenseActivateRequest is the body of POST /api/v1/license/activate.
type LicenseActivateRequest struct {
	LicenseKey string `json:"licenseKey"`
	// Replace confirms that the key may replace a license that still works, or end a trial.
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
// A key that would replace a license that still works, or end a trial, is saved
// only once the administrator has confirmed that; for a license, with their
// password.
func (s *Server) handleLicenseActivate(w http.ResponseWriter, r *http.Request) {
	var req LicenseActivateRequest
	if !decodeJSONStrict(w, r, &req, MaxBodySizeLicense) {
		return
	}
	s.saveLicense(w, r, auditLicenseActivated, func(m *license.Manager) (string, *licenseRefusal) {
		key := s.keyVerifier().Validate(req.LicenseKey)
		if !key.Valid {
			return "", keyRefused(r, key.Reason, key.ExpiresAt)
		}
		if m.IsActivated() {
			if !req.Replace {
				return "", &licenseRefusal{err: errReplacesLicense(r, m, license.Tier(key.Tier))}
			}
			if err := s.confirmReplace(r, m); err != nil {
				return "", &licenseRefusal{err: err}
			}
		}
		res := m.Activate(req.LicenseKey)
		if !res.Success {
			return "", keyNotSaved(r, res, key.ExpiresAt)
		}
		return license.Tier(res.Tier).String(), nil
	})
}

// handleLicenseTrial starts the trial, as `seed license trial` does.
func (s *Server) handleLicenseTrial(w http.ResponseWriter, r *http.Request) {
	s.saveLicense(w, r, auditLicenseTrialStarted, func(m *license.Manager) (string, *licenseRefusal) {
		if m.IsActivated() {
			return "", trialConflict(r, "active", "errors.license.alreadyActive")
		}
		res := m.StartTrial()
		if !res.Success {
			return "", trialRefused(r, m, res)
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
		if reason := license.RejectedFor(err); reason != "" {
			writeErr(w, r, reasonErr(r, apierr.Unavailable, reason, nil))
			return
		}
		writeErr(w, r, localErr(r, apierr.Unavailable, "errors.license.unavailable", "errors.license.unavailableHint"))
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

// confirmReplace asks for the password again before a license that still works
// is replaced. A trial is not one.
func (s *Server) confirmReplace(r *http.Request, m *license.Manager) error {
	if m.GetState().IsTrialMode {
		return nil
	}
	return s.checkStepUp(r)
}

// errReplacesLicense asks for the confirmation, naming what the key gives and
// what it ends.
func errReplacesLicense(r *http.Request, m *license.Manager, next license.Tier) error {
	key, hint := "errors.license.replaces", "errors.license.replacesHint"
	if m.GetState().IsTrialMode {
		key, hint = "errors.license.endsTrial", "errors.license.endsTrialHint"
	}
	loc := i18n.FromRequest(r)
	return apierr.New(apierr.Conflict,
		loc.TWithData(key, map[string]any{"current": license.EffectiveTier(m).String(), "next": next.String()}),
		loc.T(hint)).WithField(licenseReplaceField)
}

// keyRefused is why a key that ends at expires was not accepted.
func keyRefused(r *http.Request, reason fnd.Reason, expires time.Time) *licenseRefusal {
	date := map[string]any{"date": expires.UTC().Format(time.DateOnly)}
	return &licenseRefusal{
		reason: string(reason),
		err:    reasonErr(r, apierr.InvalidInput, reason, date).WithField("licenseKey"),
	}
}

// reasonErr is a refusal for a reason of roots, in the caller's language.
func reasonErr(r *http.Request, code apierr.Code, reason fnd.Reason, data map[string]any) *apierr.Error {
	key, loc := "errors.license.reason."+string(reason), i18n.FromRequest(r)
	return apierr.New(code, loc.TWithData(key+".message", data), loc.T(key+".hint"))
}

// keyNotSaved is a key that passed the check and was not saved: refused after
// all, such as one that ended in between, or not written.
func keyNotSaved(r *http.Request, res *license.ActivationResult, expires time.Time) *licenseRefusal {
	if res.Reason != "" {
		return keyRefused(r, res.Reason, expires)
	}
	return errLicenseNotSaved(r, res)
}

// trialRefused is why a trial was not started.
func trialRefused(r *http.Request, m *license.Manager, res *license.ActivationResult) *licenseRefusal {
	return trialRefusal(r, license.InactiveReason(m), m.LoadStatus().Usable(), res)
}

func trialRefusal(r *http.Request, saved string, usable bool, res *license.ActivationResult) *licenseRefusal {
	switch {
	case saved == license.ReasonWithdrawn:
		return &licenseRefusal{reason: saved, err: reasonErr(r, apierr.Conflict, fnd.ReasonWithdrawn, nil)}
	case saved == license.ReasonNewerVersion:
		return &licenseRefusal{reason: saved, err: reasonErr(r, apierr.Conflict, fnd.ReasonNewerVersion, nil)}
	case !usable:
		return trialConflict(r, saved, "errors.license.trialUnusable")
	case saved == license.ReasonOtherDevice:
		return trialConflict(r, saved, "errors.license.trialOtherDevice")
	case res.Reason == fnd.ReasonTrialUsed:
		return &licenseRefusal{reason: string(res.Reason), err: reasonErr(r, apierr.Conflict, res.Reason, nil)}
	case res.Reason != "":
		return trialConflict(r, string(res.Reason), "errors.license.trialEnded")
	case res.IsTrialMode:
		return trialConflict(r, license.ReasonTrialExpired, "errors.license.trialUsed")
	default:
		return errLicenseNotSaved(r, res)
	}
}

func trialConflict(r *http.Request, reason, key string) *licenseRefusal {
	return &licenseRefusal{reason: reason, err: localErr(r, apierr.Conflict, key, key+"Hint")}
}

// errLicenseNotSaved is a good key or trial that could not be written. The
// cause names a path on the host, so it is logged and not sent.
func errLicenseNotSaved(r *http.Request, res *license.ActivationResult) *licenseRefusal {
	return &licenseRefusal{reason: "not_saved", err: localErr(r, apierr.Internal,
		"errors.license.notSaved", "errors.license.notSavedHint").WithCause(errors.New(res.Message))}
}
