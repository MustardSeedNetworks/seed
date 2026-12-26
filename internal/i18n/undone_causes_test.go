// SPDX-License-Identifier: BUSL-1.1

package i18n_test

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/update"
)

// The page has a text for each cause that roots can report for an undone update, and
// no other. CauseInUse undoes nothing: it has its text at the last attempt.
func TestUndoneUpdateCausesHaveTheirText(t *testing.T) {
	data, err := os.ReadFile("locales/en/settings.json")
	if err != nil {
		t.Fatal(err)
	}
	var texts struct {
		Update struct {
			Outcome map[string]string `json:"outcome"`
			Undone  struct {
				Cause map[update.Cause]string `json:"cause"`
			} `json:"undone"`
		} `json:"update"`
	}
	if err = json.Unmarshal(data, &texts); err != nil {
		t.Fatal(err)
	}
	got := slices.Sorted(maps.Keys(texts.Update.Undone.Cause))
	if texts.Update.Outcome["in_use"] != "" {
		got = slices.Sorted(slices.Values(append(got, update.CauseInUse)))
	}
	if want := slices.Sorted(slices.Values(update.Causes())); !slices.Equal(got, want) {
		t.Errorf("texts for %v, causes are %v", got, want)
	}
}
