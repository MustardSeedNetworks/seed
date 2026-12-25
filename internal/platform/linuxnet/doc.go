// SPDX-License-Identifier: BUSL-1.1

// Package linuxnet asks the network manager that runs an interface,
// systemd-networkd or NetworkManager, to give it back its own settings, to use
// DHCP or to renew the lease. Seed's service is not root: polkit decides, and
// is asked before anything changes.
package linuxnet
