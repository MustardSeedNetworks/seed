// SPDX-License-Identifier: BUSL-1.1

//go:build !windows

package main

import (
	"runtime"

	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// whyNotRunning names the command that shows why the installed service stopped: the
// log keeps that here. It is empty for an install that is not the service's.
func whyNotRunning(configPath string) string {
	if !paths.MayBeSameFile(configPath, paths.Resolve(paths.ModeSystem).ConfigFile) {
		return ""
	}
	return logCommand(runtime.GOOS)
}

func logCommand(goos string) string {
	command := "sudo journalctl -u seed -n 20 --no-pager"
	if goos == "darwin" {
		command = "sudo tail -n 20 /usr/local/seed/logs/seed.error.log"
	}
	return "If it runs as a service, this shows why it stopped: `" + command + "`\n"
}
