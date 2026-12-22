package probemap

import (
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/MustardSeedNetworks/seed/internal/probe"
)

// hiddenParams lists the params the settings surface does not show, so a save
// cannot carry them.
func hiddenParams() []string {
	return []string{
		"username", "password", "bearer_token", "client_id", "client_secret", "token_url",
		"test_query", "domain", "bind_dn", "bind_password", "consumer_key", "consumer_secret",
		"deployment_id", "platform_url", "cert_path", "key_path",
	}
}

// KeepStored gives each saved probe the identity, schedule, thresholds and
// hidden params of the stored probe it came from, so a save does not start its
// history over or clear its credentials. A probe that now has another target is
// a new one: stored credentials are never sent to a host they were not set for.
func KeepStored(stored, saved []probe.Probe) error {
	rows := make([]row, len(stored))
	for i, p := range stored {
		params, err := decodeParams(p)
		if err != nil {
			return err
		}
		rows[i] = row{Probe: p, params: params}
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
		if !r.taken && r.Kind == want.Kind && r.Target == want.Target && closeEnough(r, want) {
			return i
		}
	}
	return -1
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
	for _, key := range hiddenParams() {
		delete(shown, key)
	}
	return shown
}

func (r row) giveTo(p *probe.Probe, params map[string]json.RawMessage) error {
	for _, key := range hiddenParams() {
		if value, ok := r.params[key]; ok {
			params[key] = value
		}
	}
	data, err := json.Marshal(params)
	if err != nil {
		return fmt.Errorf("marshal %s probe params: %w", p.Kind, err)
	}
	p.ID, p.CreatedAt, p.Params = r.ID, r.CreatedAt, data
	p.IntervalSeconds, p.Warning, p.Critical = r.IntervalSeconds, r.Warning, r.Critical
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
