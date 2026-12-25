// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"errors"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/hostservice"
)

// Only the job in com.seed.plist is held to the package's places.
func TestTheLaunchdJobKeepsToThePackagesPlaces(t *testing.T) {
	const ownConfig, ownData = "/etc/seed/seed.json", "/usr/local/seed"
	other := t.TempDir()
	for name, tc := range map[string]struct {
		job, config, data string
		refused           bool
	}{
		"the package's own":     {"com.seed", ownConfig, ownData, false},
		"another data folder":   {"com.seed", ownConfig, other, true},
		"another work folder":   {"com.seed", ownConfig, "", true},
		"another settings file": {"com.seed", other + "/seed.json", ownData, true},
		"run by hand":           {"0", other + "/seed.json", other, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("XPC_SERVICE_NAME", tc.job)
			err := checkServicePlace(tc.config, tc.data)
			if errors.Is(err, hostservice.ErrMovedData) != tc.refused || !tc.refused && err != nil {
				t.Errorf("checkServicePlace = %v, want refused %v", err, tc.refused)
			}
		})
	}
}
