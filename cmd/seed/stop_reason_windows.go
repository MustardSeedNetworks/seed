// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"errors"
	"fmt"
	"io"

	"golang.org/x/sys/windows"

	"github.com/MustardSeedNetworks/roots/pkg/winservice"

	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// stopReasonLine is the line that says why service is stopped, or empty: it runs, or
// was stopped on request.
func stopReasonLine(service winservice.Service) (string, error) {
	reason, err := service.StopReason()
	if reason == "" {
		return "", err
	}
	return "Reason:  " + reason + "\n", err
}

func writeServiceStatus(service winservice.Service, out io.Writer) error {
	state, err := service.Status()
	if err != nil {
		return notInstalledHint(err)
	}
	reason, reasonErr := stopReasonLine(service)
	_, err = fmt.Fprintf(out, "Service: %s\nStatus:  %s\n%s", windowsDisplayName, state, reason)
	return errors.Join(err, reasonErr)
}

// whyNotRunning is that line for the installed service, or how to get it. It is empty
// for an install that is not the service's.
func whyNotRunning(configPath string) string {
	env, err := winservice.InstalledEnvironment(paths.WindowsServiceName)
	if err != nil && !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return whereReason(err)
	}
	own := firstSet(winservice.Setting(env, "SEED_CONFIG_PATH"), paths.Resolve(paths.ModeSystem).ConfigFile)
	if !paths.MayBeSameFile(configPath, own) {
		return ""
	}
	line, err := stopReasonLine(seedService())
	return line + whereReason(err)
}

func whereReason(err error) string {
	const command = "`seed service status` in a terminal opened as administrator"
	switch {
	case err == nil, errors.Is(err, winservice.ErrNotInstalled):
		return ""
	case errors.Is(err, windows.ERROR_ACCESS_DENIED):
		return "Only an administrator can see why the service stopped: " + command + "\n"
	default:
		return fmt.Sprintf("Why the service stopped could not be read: %v\nTry %s\n", err, command)
	}
}
