// SPDX-License-Identifier: BUSL-1.1

//go:build !windows

package netif

// target is the interface a change goes to, which its name says here.
type target = string

func resolveTarget(iface string) (target, error) { return iface, nil }
