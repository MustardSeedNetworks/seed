// SPDX-License-Identifier: BUSL-1.1

//go:build windows

package winnet_test

import (
	"encoding/json"
	"errors"
	"net"
	"os/exec"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/platform/winnet"
)

// The adapters of this computer, compared with what PowerShell says of them.
func TestAdaptersAgreeWithPowerShell(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "powershell", "-NoProfile", "-Command",
		"ConvertTo-Json @(Get-NetAdapter | Where-Object Status -eq Up | "+
			"Select-Object Name,InterfaceDescription,TransmitLinkSpeed,InterfaceType,HardwareInterface)").Output()
	if err != nil {
		t.Fatal(err)
	}
	var want []struct {
		Name                 string
		InterfaceDescription string
		TransmitLinkSpeed    uint64
		InterfaceType        uint32
		HardwareInterface    bool
	}
	if err = json.Unmarshal(out, &want); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	compared := 0
	for _, w := range want {
		// PowerShell also lists adapters without TCP/IP, such as those of a switch.
		if _, netErr := net.InterfaceByName(w.Name); netErr != nil {
			continue
		}
		compared++
		got, readErr := winnet.AdapterByName(w.Name)
		if readErr != nil {
			t.Errorf("%s: %v", w.Name, readErr)
			continue
		}
		if got.Description != w.InterfaceDescription || got.LinkSpeed != w.TransmitLinkSpeed {
			t.Errorf("got %+v, PowerShell says %+v", got, w)
		}
		var kind winnet.Kind
		if w.HardwareInterface {
			kind = map[uint32]winnet.Kind{6: winnet.Ethernet, 71: winnet.WiFi}[w.InterfaceType]
		}
		if got.Kind != kind {
			t.Errorf("%s is of kind %d, PowerShell says %+v", w.Name, got.Kind, w)
		}
	}
	if compared == 0 {
		t.Error("no adapter was compared")
	}
}

func TestAnUnknownAdapter(t *testing.T) {
	if _, err := winnet.AdapterByName("no such adapter"); !errors.Is(err, winnet.ErrNoAdapter) {
		t.Errorf("error = %v, want ErrNoAdapter", err)
	}
}

func TestTheVLANAgreesWithPowerShell(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "powershell", "-NoProfile", "-Command",
		"ConvertTo-Json @(Get-NetAdapterAdvancedProperty -RegistryKeyword VlanID -ErrorAction Ignore | "+
			"ForEach-Object { @{ Name = $_.Name; VLAN = [int]$_.RegistryValue[0] } })").Output()
	if err != nil {
		t.Fatal(err)
	}
	var settings []struct {
		Name string
		VLAN int
	}
	if err = json.Unmarshal(out, &settings); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	want := map[string]int{}
	for _, setting := range settings {
		want[setting.Name] = setting.VLAN
	}
	adapters, err := winnet.Adapters()
	if err != nil {
		t.Fatal(err)
	}
	for _, adapter := range adapters {
		got, readErr := adapter.VLAN()
		vlan, has := want[adapter.Name]
		if has != (readErr == nil) || !has && !errors.Is(readErr, winnet.ErrNoVLANSetting) || got != vlan {
			t.Errorf("%s: %d, %v; PowerShell says %d, %t", adapter.Name, got, readErr, vlan, has)
		}
		t.Logf("%s: VLAN %d, %v", adapter.Name, got, readErr)
	}
}
