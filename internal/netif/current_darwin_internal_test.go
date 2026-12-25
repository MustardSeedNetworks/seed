// SPDX-License-Identifier: BUSL-1.1

//go:build darwin

package netif

import (
	"errors"
	"reflect"
	"testing"
)

const testService = "USB LAN"

func TestEverySettingIsPutBackAsItWas(t *testing.T) {
	for table, want := range map[string][][]string{
		"method\tDHCP\n":                {{"-setdhcp", testService}},
		"method\tDHCP\nclient\tlab-7\n": {{"-setdhcp", testService, "lab-7"}},
		"method\tBOOTP\n":               {{"-setbootp", testService}},
		"method\tOff\n":                 {{"-setv4off", testService}},
		"method\tINFORM\naddress\t10.0.0.5\n": {
			{"-setmanualwithdhcprouter", testService, "10.0.0.5"},
		},
		"method\tManual\naddress\t10.0.0.5\nmask\t255.0.0.0\nrouter\t10.0.0.1\n": {
			{"-setmanual", testService, "10.0.0.5", "255.0.0.0", "10.0.0.1"},
		},
		"method\tManual\naddress\t10.0.0.5\nmask\t255.0.0.0\n": {
			{"-setdhcp", testService}, {"-setmanual", testService, "10.0.0.5", "255.0.0.0", ""},
		},
		"method\tManual\naddress\t10.0.0.5\naddress\t10.0.0.6\nmask\t255.0.0.0\nmask\t255.0.0.0\n": nil,
		"method\tPPP\n": nil,
		"":              nil,
	} {
		got, err := parseSettings(table).restoreArgs(testService)
		if !reflect.DeepEqual(got, want) || (err == nil) != (want != nil) {
			t.Errorf("%q: %q, %v, want %q", table, got, err, want)
		}
		// Read, but not possible to put back: not the answer for settings that
		// cannot be read.
		if want == nil && !errors.Is(err, ErrNotPossible) {
			t.Errorf("%q: %v, want ErrNotPossible", table, err)
		}
	}
}

func TestDNSServersSetByHandAreReadAndTakenAway(t *testing.T) {
	settings := parseSettings("method\tDHCP\ndns\t10.0.0.53\ndns\t10.0.0.54\n")
	if want := []string{"10.0.0.53", "10.0.0.54"}; !reflect.DeepEqual(settings.DNS, want) {
		t.Errorf("read %q, want %q", settings.DNS, want)
	}
	got, want := dnsArgs(testService, nil), []string{"-setdnsservers", testService, "Empty"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("without servers %q, want %q", got, want)
	}
}

// Reads a real service of the computer that runs the test, if it has one.
func TestTheSettingsOfARealService(t *testing.T) {
	for _, iface := range []string{"en0", "en1", "en2"} {
		service, err := getNetworkServiceName(iface)
		if err != nil {
			continue
		}
		settings, err := readSettings(iface, service)
		if err != nil || settings.Method == "" {
			t.Errorf("%s: method %q, %v", iface, settings.Method, err)
		}
		if _, err = readSettings(iface, service+" that is not there"); err == nil {
			t.Error("settings of a service that is not there")
		}
		return
	}
	t.Skip("no network service")
}
