package probemap

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/probe"
)

// credentialParams lists the params that hold a check's credentials. The
// settings surface does not show them, so a save says only what changes.
func credentialParams() []string { return []string{"username", "password", "bearer_token"} }

// SetCredentials reports whether a stored check has credentials.
func SetCredentials(s config.CheckSignIn) bool {
	return s.Username+s.Password+s.BearerToken != ""
}

// MapCredentials replaces each credential of p with what change makes of it. A
// probe that signs in nowhere is left alone.
func MapCredentials(p *probe.Probe, change func(string) (string, error)) error {
	if !signsIn(p.Kind) {
		return nil
	}
	params, err := decodeParams(*p)
	if err != nil {
		return err
	}
	changed := false
	for _, key := range credentialParams() {
		var value string
		if json.Unmarshal(params[key], &value) != nil || value == "" {
			continue
		}
		next, changeErr := change(value)
		if changeErr != nil {
			return changeErr
		}
		if params[key], err = json.Marshal(next); err != nil {
			return fmt.Errorf("marshal %s probe params: %w", p.Kind, err)
		}
		changed = changed || next != value
	}
	if !changed {
		return nil
	}
	return encodeParams(p, params)
}

// KeepStored gives each saved probe the identity, schedule, thresholds and
// credentials of the stored probe it came from, so a save does not start its
// history over or clear its credentials. A probe that now has another target is
// a new one: stored credentials are never sent to a host they were not set for.
// Nor are they kept when the save brings its own, clears them, or changes how
// the check signs in. A stored probe that cannot be read is replaced.
func KeepStored(stored, saved []probe.Probe) error {
	rows := make([]row, 0, len(stored))
	for _, p := range stored {
		if params, err := decodeParams(p); err == nil {
			rows = append(rows, row{Probe: p, params: params})
		}
	}
	matched := make([]bool, len(saved))
	// The closest matches first, so that of two checks on one host the unchanged
	// one is not taken for the edited one.
	for _, closeEnough := range []func(row, row) bool{sameParams, sameName, sameHost} {
		for i := range saved {
			if matched[i] {
				continue
			}
			params, err := decodeParams(saved[i])
			if err != nil {
				return err
			}
			at := findRow(rows, row{Probe: saved[i], params: params}, closeEnough)
			if at < 0 {
				continue
			}
			if err = rows[at].giveTo(&saved[i], params); err != nil {
				return err
			}
			rows[at].taken, matched[i] = true, true
		}
	}
	return nil
}

type row struct {
	probe.Probe

	params map[string]json.RawMessage
	taken  bool
}

func findRow(rows []row, want row, closeEnough func(row, row) bool) int {
	for i, r := range rows {
		if !r.taken && r.Kind == want.Kind && sameTarget(r.Probe, want.Probe) && closeEnough(r, want) {
			return i
		}
	}
	return -1
}

// sameTarget compares addresses as addresses, so another spelling of the one a
// check signs in to does not cost it its credentials.
func sameTarget(a, b probe.Probe) bool {
	if signsIn(a.Kind) {
		return config.SameURL(a.Target, b.Target)
	}
	return a.Target == b.Target
}

func sameHost(_, _ row) bool { return true }

func sameName(a, b row) bool { return a.DisplayName == b.DisplayName }

func sameParams(a, b row) bool {
	return reflect.DeepEqual(shownParams(a.params), shownParams(b.params))
}

func shownParams(params map[string]json.RawMessage) map[string]string {
	shown := make(map[string]string, len(params))
	for key, value := range params {
		shown[key] = string(value)
	}
	for _, key := range credentialParams() {
		delete(shown, key)
	}
	return shown
}

func (r row) giveTo(p *probe.Probe, params map[string]json.RawMessage) error {
	if !setsCredentials(params) && string(params["auth_type"]) == string(r.params["auth_type"]) {
		for _, key := range credentialParams() {
			if value, ok := r.params[key]; ok {
				params[key] = value
			}
		}
		if err := encodeParams(p, params); err != nil {
			return err
		}
	}
	p.ID, p.CreatedAt = r.ID, r.CreatedAt
	p.IntervalSeconds, p.Warning, p.Critical = r.IntervalSeconds, r.Warning, r.Critical
	return nil
}

// setsCredentials reports whether a save names a credential, empty or not.
func setsCredentials(params map[string]json.RawMessage) bool {
	return slices.ContainsFunc(credentialParams(), func(key string) bool {
		_, given := params[key]
		return given
	})
}

func encodeParams(p *probe.Probe, params map[string]json.RawMessage) error {
	data, err := json.Marshal(params)
	if err != nil {
		return fmt.Errorf("marshal %s probe params: %w", p.Kind, err)
	}
	p.Params = data
	return nil
}

func decodeParams(p probe.Probe) (map[string]json.RawMessage, error) {
	params := map[string]json.RawMessage{}
	if len(p.Params) == 0 {
		return params, nil
	}
	if err := json.Unmarshal(p.Params, &params); err != nil {
		return nil, fmt.Errorf("unmarshal %s probe params: %w", p.Kind, err)
	}
	return params, nil
}
