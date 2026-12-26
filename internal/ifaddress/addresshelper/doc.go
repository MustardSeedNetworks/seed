// SPDX-License-Identifier: BUSL-1.1

// Package addresshelper is the root side of ifaddress on Linux. It changes an
// interface's address by adding to the system's own configuration: a drop-in
// for systemd-networkd, a copy of the profile for NetworkManager. A change is
// on trial in a file under /run and goes back by itself; Keep moves it to /etc
// (ADR 0036).
package addresshelper
