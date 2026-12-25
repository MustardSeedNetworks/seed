// SPDX-License-Identifier: BUSL-1.1

package validation

import (
	"errors"
	"net"
	"strings"
	"testing"
)

func TestInterfaceNamesOfEachSystem(t *testing.T) {
	t.Parallel()
	const invalid, missing, ok = "invalid", "not found", "ok"
	list := func() ([]net.Interface, error) {
		return []net.Interface{
			{Name: "Ethernet 2"},
			{Name: "vEthernet (nat)"},
			{Name: "Conexión de área local"},
			{Name: "Büro 'oben'"},
			{Name: `a"b`},
		}, nil
	}
	tests := []struct{ name, windows, linux string }{
		{"Ethernet 2", ok, invalid},
		{"vEthernet (nat)", ok, invalid},
		{"Conexión de área local", ok, invalid},
		{"Büro 'oben'", ok, invalid},
		{"ethernet 2", missing, invalid},
		{"eth0", missing, ok},
		{"enp0s3", missing, ok},
		{"lo", missing, ok},
		{"0eth", missing, invalid},
		{"verylonginterfacename", missing, invalid},
		{"*", missing, invalid},
		{strings.Repeat("ö", 256), missing, invalid},
		{strings.Repeat("ö", 257), invalid, invalid},
		{"", invalid, invalid},
		{`a"b`, invalid, invalid},
		{"Ethernet 2\n", invalid, invalid},
		{"Ethernet\xff", invalid, invalid},
	}
	answer := func(err error) string {
		switch {
		case err == nil:
			return ok
		case errors.Is(err, ErrInterfaceNotFound):
			return missing
		}
		return invalid
	}
	for _, tt := range tests {
		if got := answer(validateInterfaceOn(goosWindows, tt.name, list)); got != tt.windows {
			t.Errorf("%q on Windows: %s, want %s", tt.name, got, tt.windows)
		}
		if got := answer(validateInterfaceOn("linux", tt.name, nil)); got != tt.linux {
			t.Errorf("%q on Linux: %s, want %s", tt.name, got, tt.linux)
		}
		// A setting may name an interface that is unplugged.
		if got := checkInterfaceName(goosWindows, tt.name) == nil; got != (tt.windows != invalid) {
			t.Errorf("%q as a Windows setting: %v", tt.name, got)
		}
	}
}

func TestInterfaceNamesThatCannotBeRead(t *testing.T) {
	t.Parallel()
	unreadable := errors.New("access denied")
	err := validateInterfaceOn(goosWindows, "Ethernet", func() ([]net.Interface, error) { return nil, unreadable })
	if !errors.Is(err, unreadable) || !errors.Is(err, ErrInterfacesUnreadable) {
		t.Errorf("error = %v, want %v", err, unreadable)
	}
}
