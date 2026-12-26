// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func allCommands() *cobra.Command {
	state := newCLIState()
	initCommands(state)
	return state.rootCmd
}

func TestHelpOnWindowsHasNoUnixCommands(t *testing.T) {
	const note = "Run these in a terminal opened as administrator."
	root := allCommands()
	cmdLine := regexp.MustCompile(`cmd /c "[^"]*"`)

	showExamplesFor("windows", root)
	walkCommands(root, func(c *cobra.Command) {
		text := c.Long + "\n" + c.UsageString()
		plain := cmdLine.ReplaceAllString(text, "")
		for _, word := range []string{"sudo", "launchctl", "journalctl", " && ", " < ", "| seed", "elevated", "/dev/null"} {
			if strings.Contains(plain, word) {
				t.Errorf("%s has %q on Windows:\n%s", c.CommandPath(), word, text)
			}
		}
		if strings.Count(text, note) > 1 {
			t.Errorf("%s says more than once that it needs an administrator:\n%s", c.CommandPath(), text)
		}
	})
}

func TestShowExamplesForLeavesUnixAlone(t *testing.T) {
	root := allCommands()
	showExamplesFor("linux", root)
	if want := allCommands().Example; root.Example != want {
		t.Errorf("example = %q, want %q", root.Example, want)
	}
}
