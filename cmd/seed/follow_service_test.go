// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"bytes"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func commandNamed(t *testing.T, args ...string) (*cobra.Command, *cliState) {
	t.Helper()
	state := newCLIState()
	initCommands(state)
	cmd, _, err := state.rootCmd.Find(args)
	if err != nil {
		t.Fatal(err)
	}
	return cmd, state
}

// A command that comes later is decided here, too.
func TestFollowServiceEveryCommandIsDecided(t *testing.T) {
	alone := []string{
		"completion", "help", "install", "install-ca", "interface", "license", "open", "platform",
		"serve", "service", "uninstall", "update", "version",
	}
	root, _ := commandNamed(t)
	for _, cmd := range root.Commands() {
		if got, want := readsTheServicesConfig(cmd.Name()), !slices.Contains(alone, cmd.Name()); got != want {
			t.Errorf("readsTheServicesConfig(%q) = %v, want %v", cmd.Name(), got, want)
		}
	}
}

func TestFollowService(t *testing.T) {
	const moved, own = "/moved/seed.json", "/own/seed.json"
	for name, tc := range map[string]struct {
		args                  []string
		flag, caller, service string
		want                  string
	}{
		"backup":                  {[]string{"backup"}, "", "", moved, moved},
		"a command below another": {[]string{"token", "create"}, "", "", moved, moved},
		"setup link":              {[]string{"setup", "link"}, "", "", moved, moved},
		"--config":                {[]string{"backup"}, own, "", moved, ""},
		"the caller's variable":   {[]string{"backup"}, "", own, moved, own},
		"not moved":               {[]string{"backup"}, "", "", "", ""},
		"the daemon":              {nil, "", "", moved, ""},
		"an update asks itself":   {[]string{"update"}, "", "", moved, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(configPathEnv, tc.caller)
			cmd, state := commandNamed(t, tc.args...)
			state.cfgFile = tc.flag
			settings := func(string) ([]string, error) { return []string{configPathEnv + "=" + tc.service}, nil }
			if err := followService(cmd, state, settings); err != nil {
				t.Fatal(err)
			}
			if got := os.Getenv(configPathEnv); got != tc.want {
				t.Errorf("%s = %q, want %q", configPathEnv, got, tc.want)
			}
		})
	}
}

func TestFollowServiceTakesThePortAndBothCertificateFilesOrNeither(t *testing.T) {
	service := []string{httpsPortEnv + "=9443", certFileEnv + "=/site.crt", keyFileEnv + "=/site.key"}
	for name, tc := range map[string]struct {
		command      string
		caller, want [3]string
	}{
		"the service's":                 {"backup", [3]string{}, [3]string{"9443", "/site.crt", "/site.key"}},
		"the caller's certificate":      {"backup", [3]string{"", "/own.crt", "/own.key"}, [3]string{"9443", "/own.crt", "/own.key"}},
		"the caller names one of them":  {"status", [3]string{"", "/own.crt", ""}, [3]string{"9443", "/own.crt", ""}},
		"the caller's port":             {"status", [3]string{"8080", "", ""}, [3]string{"8080", "/site.crt", "/site.key"}},
		"a command that saves the file": {"setup", [3]string{}, [3]string{}},
	} {
		t.Run(name, func(t *testing.T) {
			names := [3]string{httpsPortEnv, certFileEnv, keyFileEnv}
			t.Setenv(configPathEnv, "")
			for i, variable := range names {
				t.Setenv(variable, tc.caller[i])
			}
			cmd, state := commandNamed(t, tc.command)
			ask := func(string) ([]string, error) { return service, nil }
			if err := followService(cmd, state, ask); err != nil {
				t.Fatal(err)
			}
			for i, variable := range names {
				if got := os.Getenv(variable); got != tc.want[i] {
					t.Errorf("%s = %q, want %q", variable, got, tc.want[i])
				}
			}
		})
	}
}

func TestFollowServiceThatCannotBeAsked(t *testing.T) {
	t.Setenv(configPathEnv, "")
	broken := errors.New("wrong type")
	ask := func(string) ([]string, error) { return nil, broken }
	for command, code := range map[string]int{"backup": exitFailure, "status": exitStatusUnknown} {
		cmd, state := commandNamed(t, command)
		if err := followService(cmd, state, ask); !errors.Is(err, broken) || exitCodeFor(err) != code {
			t.Errorf("%s: %v (exit %d), want it refused with %d", command, err, exitCodeFor(err), code)
		}
	}
	cmd, state := commandNamed(t, "support-bundle")
	var stderr bytes.Buffer
	cmd.SetErr(&stderr)
	if err := followService(cmd, state, ask); err != nil || !strings.Contains(stderr.String(), "wrong type") {
		t.Errorf("support-bundle: %v, printed %q; want it to go on with a warning", err, &stderr)
	}
}
