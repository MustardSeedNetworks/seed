// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/snmpclient"
)

// The poller and MIB browser dial with the install's snmp config (#4151).
func TestSNMPClientOptions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		cfg  config.SNMPConfig
		want snmpclient.Options
	}{
		{
			name: "config values",
			cfg:  config.SNMPConfig{Timeout: 3 * time.Second, Retries: 1, Port: 1161, MaxRepetitions: 5},
			want: snmpclient.Options{Timeout: 3 * time.Second, Retries: 1, Port: 1161, MaxRepetitions: 5},
		},
		{
			name: "the shipped defaults",
			cfg:  config.DefaultConfig().SNMP,
			want: snmpclient.Options{Timeout: 5 * time.Second, Retries: 2, Port: 161, MaxRepetitions: 10},
		},
		{name: "zero leaves the client's defaults", want: snmpclient.Options{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := snmpClientOptions(tc.cfg); got != tc.want {
				t.Errorf("snmpClientOptions = %+v, want %+v", got, tc.want)
			}
		})
	}
}
