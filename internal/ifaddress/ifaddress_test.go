// SPDX-License-Identifier: BUSL-1.1

package ifaddress_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
)

func TestRequests(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		line string
		ok   bool
	}{
		"set":            {`{"op":"set","interface":"eth0.10","address":"10.0.0.5/24","gateway":"10.0.0.1","dns":["10.0.0.53"]}`, true},
		"without router": {`{"op":"set","interface":"br-lan","address":"10.0.0.5/24"}`, true},
		"point to point": {`{"op":"set","interface":"eth0","address":"10.0.0.0/31","gateway":"10.0.0.1"}`, true},
		"one address":    {`{"op":"set","interface":"eth0","address":"10.0.0.5/32","gateway":"10.0.0.1"}`, true},
		"keep DHCP":      {`{"op":"keep","interface":"eth0"}`, true},
		"reset":          {`{"op":"reset","interface":"eth0"}`, true},

		"no JSON":                  {`set eth0`, false},
		"two":                      {`{"op":"reset","interface":"eth0"}{"op":"reset","interface":"eth1"}`, false},
		"an unknown field":         {`{"op":"reset","interface":"eth0","path":"/etc"}`, false},
		"an unknown operation":     {`{"op":"run","interface":"eth0"}`, false},
		"no operation":             {`{"interface":"eth0"}`, false},
		"no interface":             {`{"op":"reset"}`, false},
		"a path":                   {`{"op":"reset","interface":"../eth0"}`, false},
		"an option":                {`{"op":"reset","interface":"-eth0"}`, false},
		"a hidden name":            {`{"op":"reset","interface":".eth0"}`, false},
		"two dots":                 {`{"op":"reset","interface":"eth0..1"}`, false},
		"a line break":             {`{"op":"reset","interface":"eth0\n[Match]"}`, false},
		"too long":                 {`{"op":"reset","interface":"eth0123456789012"}`, false},
		"no address":               {`{"op":"set","interface":"eth0"}`, false},
		"no length":                {`{"op":"set","interface":"eth0","address":"10.0.0.5"}`, false},
		"IPv6":                     {`{"op":"set","interface":"eth0","address":"fd00::5/64"}`, false},
		"the network":              {`{"op":"set","interface":"eth0","address":"10.0.0.0/24"}`, false},
		"broadcast":                {`{"op":"set","interface":"eth0","address":"10.0.0.255/24"}`, false},
		"this computer":            {`{"op":"set","interface":"eth0","address":"127.0.0.1/8"}`, false},
		"everything":               {`{"op":"set","interface":"eth0","address":"10.0.0.5/0"}`, false},
		"itself as router":         {`{"op":"set","interface":"eth0","address":"10.0.0.5/24","gateway":"10.0.0.5"}`, false},
		"text as DNS server":       {`{"op":"set","interface":"eth0","address":"10.0.0.5/24","dns":["a\nb"]}`, false},
		"values to write in keep":  {`{"op":"keep","interface":"eth0","address":"10.0.0.5/24","gateway":"10.0.0.1"}`, false},
		"an address in the status": {`{"op":"status","interface":"eth0","address":"10.0.0.5/24"}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			request, err := ifaddress.ParseRequest([]byte(tc.line + "\n"))
			if (err == nil) != tc.ok {
				t.Fatalf("%s: %v", tc.line, err)
			}
			if err != nil {
				return
			}
			line, err := json.Marshal(request)
			if err != nil {
				t.Fatal(err)
			}
			again, err := ifaddress.ParseRequest(line)
			if err != nil || !reflect.DeepEqual(again, request) {
				t.Errorf("sent as %s, read as %+v, %v", line, again, err)
			}
		})
	}
}

func TestTooManyServers(t *testing.T) {
	t.Parallel()
	line := `{"op":"set","interface":"eth0","address":"10.0.0.5/24","dns":[` +
		strings.TrimSuffix(strings.Repeat(`"10.0.0.53",`, 9), ",") + `]}`
	if _, err := ifaddress.ParseRequest([]byte(line)); err == nil {
		t.Error("nine servers were accepted")
	}
}
