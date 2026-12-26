// SPDX-License-Identifier: BUSL-1.1

//go:build !linux

package main

import "github.com/spf13/cobra"

// addressCommands: macOS and Windows store an address themselves.
func addressCommands() []*cobra.Command { return nil }
