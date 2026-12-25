// SPDX-License-Identifier: BUSL-1.1

//go:build darwin

package netif

/*
#cgo LDFLAGS: -framework CoreFoundation -framework SystemConfiguration
#include <stdlib.h>
#include "settings_darwin.h"
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"time"
	"unsafe"

	"github.com/MustardSeedNetworks/seed/internal/platform/procrun"
)

// A new address is in use after macOS has asked whether another device has it.
const (
	confirmTimeout  = 15 * time.Second
	confirmInterval = 250 * time.Millisecond
	// refusalStands is longer than macOS takes to forget why it did not use the
	// address before this one.
	refusalStands = 2 * time.Second
)

// The ConfigMethods that networksetup can set, and methodOff for a service with
// IPv4 turned off.
const (
	methodDHCP   = "DHCP"
	methodBOOTP  = "BOOTP"
	methodInform = "INFORM"
	methodManual = "Manual"
	methodOff    = "Off"
)

// systemSettings is what was set on a network service, not what DHCP gave it.
// networksetup keeps the ClientID with every method.
type systemSettings struct {
	Method    string
	ClientID  string
	Addresses []string
	Masks     []string
	Router    string
	DNS       []string
}

func savedSettings(to target, _ *InterfaceInfo) (*savedConfig, error) {
	service, err := getNetworkServiceName(to)
	if err != nil {
		return nil, err
	}
	settings, err := readSettings(to, service)
	if err != nil {
		return nil, err
	}
	if _, err = settings.restoreArgs(service); err != nil {
		return nil, err
	}
	return &savedConfig{System: settings}, nil
}

func readSettings(iface, service string) (systemSettings, error) {
	cIface, cService := C.CString(iface), C.CString(service)
	defer C.free(unsafe.Pointer(cIface))
	defer C.free(unsafe.Pointer(cService))
	table := C.ipv4_settings(cIface, cService)
	if table == nil {
		return systemSettings{}, fmt.Errorf("the settings of network service %q cannot be read", service)
	}
	defer C.free(unsafe.Pointer(table))
	return parseSettings(C.GoString(table)), nil
}

func parseSettings(table string) systemSettings {
	var settings systemSettings
	for line := range strings.Lines(table) {
		key, value, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		switch key {
		case "method":
			settings.Method = value
		case "client":
			settings.ClientID = value
		case "address":
			settings.Addresses = append(settings.Addresses, value)
		case "mask":
			settings.Masks = append(settings.Masks, value)
		case "router":
			settings.Router = value
		case "dns":
			settings.DNS = append(settings.DNS, value)
		}
	}
	return settings
}

// restoreArgs are the networksetup commands that set the address like this. A
// change is refused where there are none.
func (s systemSettings) restoreArgs(service string) ([][]string, error) {
	switch {
	case s.Method == methodDHCP && s.ClientID != "":
		return [][]string{{"-setdhcp", service, s.ClientID}}, nil
	case s.Method == methodDHCP:
		return [][]string{{"-setdhcp", service}}, nil
	case s.Method == methodBOOTP:
		return [][]string{{"-setbootp", service}}, nil
	case s.Method == methodOff:
		return [][]string{{"-setv4off", service}}, nil
	case s.Method == methodInform && len(s.Addresses) == 1:
		return [][]string{{"-setmanualwithdhcprouter", service, s.Addresses[0]}}, nil
	case s.Method == methodManual && len(s.Addresses) == 1 && len(s.Masks) == 1:
		return manualArgs(service, s.Addresses[0], s.Masks[0], s.Router), nil
	}
	return nil, fmt.Errorf("%w: %d addresses set by %q cannot be put back", ErrNotPossible, len(s.Addresses), s.Method)
}

// manualArgs goes through DHCP where there is to be no router: networksetup
// keeps the one that the same address had before.
func manualArgs(service, address, mask, router string) [][]string {
	manual := []string{"-setmanual", service, address, mask, router}
	if router == "" {
		return [][]string{{"-setdhcp", service}, manual}
	}
	return [][]string{manual}
}

// dnsArgs without servers takes away those set by hand.
func dnsArgs(service string, servers []string) []string {
	if len(servers) == 0 {
		servers = []string{"Empty"}
	}
	return append([]string{"-setdnsservers", service}, servers...)
}

// restorePlatform puts saved back. It goes on after a step that failed, since
// the others may still bring the interface back into the network. What macOS
// shows in the end decides whether it worked.
func restorePlatform(to target, saved *savedConfig) error {
	service, err := getNetworkServiceName(to)
	if err != nil {
		return err
	}
	steps, err := saved.System.restoreArgs(service)
	if err != nil {
		return err
	}
	var stepErr error
	for _, args := range append(steps, dnsArgs(service, saved.System.DNS)) {
		stepErr = errors.Join(stepErr, networksetup(args...))
	}
	if err = confirmSettings(to, service, saved.System); err != nil {
		return errors.Join(stepErr, err)
	}
	return nil
}

// confirmSettings waits until the service has the wanted settings and, with a
// link, the interface uses the fixed address. macOS does not use an address
// that another device has.
func confirmSettings(iface, service string, want systemSettings) error {
	deadline := time.Now().Add(confirmTimeout)
	var refusedSince time.Time
	for {
		now, err := readSettings(iface, service)
		if err != nil {
			return err
		}
		set := reflect.DeepEqual(now, want)
		if set {
			var used bool
			if used, err = usesAddress(iface, want); err != nil || used {
				return err
			}
			var refused bool
			if refused, err = refusedAddress(iface); err != nil {
				return err
			}
			switch {
			case !refused:
				refusedSince = time.Time{}
			case refusedSince.IsZero():
				refusedSince = time.Now()
			case time.Since(refusedSince) > refusalStands:
				return ErrAddressInUse
			}
		}
		if time.Now().After(deadline) {
			if set {
				return fmt.Errorf("%s does not use the address", iface)
			}
			return fmt.Errorf("macOS did not take over the settings for %s", iface)
		}
		time.Sleep(confirmInterval)
	}
}

// refusedAddress reports whether macOS says that something else has the address.
func refusedAddress(iface string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), ifconfigTimeoutSeconds*time.Second)
	defer cancel()
	summary, err := procrun.Output(exec.CommandContext(ctx, "ipconfig", "getsummary", iface))
	if err != nil {
		return false, fmt.Errorf("read the state of %s: %w", iface, err)
	}
	return strings.Contains(string(summary), "LastFailureStatus : address in use"), nil
}

func usesAddress(iface string, want systemSettings) (bool, error) {
	if want.Method != methodManual {
		return true, nil
	}
	link, err := net.InterfaceByName(iface)
	if err != nil {
		return false, err
	}
	if link.Flags&net.FlagRunning == 0 {
		return true, nil
	}
	addrs, err := link.Addrs()
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(addrs, func(addr net.Addr) bool {
		prefix, parseErr := netip.ParsePrefix(addr.String())
		return parseErr == nil && prefix.Addr().String() == want.Addresses[0]
	}), nil
}
