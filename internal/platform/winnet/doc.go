// SPDX-License-Identifier: BUSL-1.1

// Package winnet reads the network settings Windows holds: adapters, their DNS
// servers, gateways and DHCP leases, and the routing table. It asks Windows
// itself, because the text of ipconfig, netsh and route is translated (D-SEED-331).
package winnet
