// SPDX-License-Identifier: BUSL-1.1

//go:build windows

package winnet

import (
	"cmp"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	// networkDrivers has one numbered key for the driver settings of each adapter.
	networkDrivers = `SYSTEM\CurrentControlSet\Control\Class\{4d36e972-e325-11ce-bfc1-08002be10318}`
	vlanSetting    = "VlanID"
	adapterGUID    = "NetCfgInstanceId"
)

// ErrNoVLANSetting is an adapter whose driver does not offer Windows a VLAN.
// Its maker's own tool may still have set one.
var ErrNoVLANSetting = errors.New("the adapter's driver has no VLAN setting")

// VLAN is the VLAN that the adapter's driver tags all of its traffic with, 0
// for none, or ErrNoVLANSetting.
func (a Adapter) VLAN() (int, error) {
	classes, err := registry.OpenKey(registry.LOCAL_MACHINE, networkDrivers, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return 0, fmt.Errorf("read the network drivers: %w", err)
	}
	defer func() { _ = classes.Close() }()
	names, err := classes.ReadSubKeyNames(-1)
	if err != nil {
		return 0, fmt.Errorf("read the network drivers: %w", err)
	}
	var unreadable error
	for _, name := range names {
		// Beside the numbered keys there is one that only the system may read.
		if _, err = strconv.Atoi(name); err != nil {
			continue
		}
		vlan, found, readErr := a.vlanIn(networkDrivers + `\` + name)
		if found {
			return vlan, readErr
		}
		// It may be another adapter's.
		unreadable = cmp.Or(unreadable, readErr)
	}
	if unreadable != nil {
		return 0, unreadable
	}
	return 0, fmt.Errorf("%w: %s", ErrNoVLANSetting, a.Name)
}

// vlanIn reports whether path is the adapter's key, and the VLAN there.
func (a Adapter) vlanIn(path string) (int, bool, error) {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
	if err != nil {
		return 0, false, fmt.Errorf("read a network driver: %w", err)
	}
	defer func() { _ = key.Close() }()
	guid, _, err := key.GetStringValue(adapterGUID)
	if err != nil || !strings.EqualFold(guid, a.GUID) {
		return 0, false, nil
	}
	text, _, err := key.GetStringValue(vlanSetting)
	if errors.Is(err, registry.ErrNotExist) {
		return 0, true, a.withoutVLAN(path)
	}
	if err != nil {
		return 0, true, fmt.Errorf("read the VLAN of %s: %w", a.Name, err)
	}
	vlan, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return 0, true, fmt.Errorf("read the VLAN of %s: %w", a.Name, err)
	}
	return vlan, true, nil
}

// withoutVLAN tells a setting that nobody has changed from none at all.
func (a Adapter) withoutVLAN(path string) error {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, path+`\Ndi\params\`+vlanSetting, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("%w: %s", ErrNoVLANSetting, a.Name)
	}
	if err != nil {
		return fmt.Errorf("read the VLAN of %s: %w", a.Name, err)
	}
	return key.Close()
}
