// SPDX-License-Identifier: BUSL-1.1

// Package wlanapi reads and changes a Windows computer's Wi-Fi through the
// Native Wifi API in wlanapi.dll. It does not run netsh, whose text is
// translated and leaves out what the API reports.
//
// Windows names nearby networks, and the connected one, only to a process that
// the computer's location permission covers. Being an administrator or the system
// account does not replace it. Without it the calls that would name a network
// return [ErrLocationDenied].
//
// It reports what Windows says, not what it means, and makes up nothing that
// Windows leaves out: there is no noise figure. The information elements of a
// [BSS] go to [github.com/MustardSeedNetworks/roots/pkg/dot11.ParseBSS]. An
// interface is known by its GUID; the name that users see is in the computer's
// adapter list.
//
// The package has no code for other systems.
package wlanapi
