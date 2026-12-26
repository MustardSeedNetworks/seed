// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"github.com/MustardSeedNetworks/roots/pkg/clihelp"
	"github.com/spf13/cobra"
)

// showExamplesFor makes root's help show its examples as they are typed on goos.
// They are written for a Unix shell.
func showExamplesFor(goos string, root *cobra.Command) {
	if goos != windowsOS {
		return
	}
	walkCommands(root, func(c *cobra.Command) {
		switch c.CommandPath() {
		case "seed install", "seed uninstall":
			c.Example = "" // both work only on Linux
		default:
			c.Example = clihelp.WindowsExample("seed", c.Example)
		}
	})
}

// walkCommands calls fn with c and every command below it.
func walkCommands(c *cobra.Command, fn func(*cobra.Command)) {
	fn(c)
	for _, sub := range c.Commands() {
		walkCommands(sub, fn)
	}
}
