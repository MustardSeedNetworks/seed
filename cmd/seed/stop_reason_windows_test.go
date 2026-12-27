// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/MustardSeedNetworks/roots/pkg/winservice"
)

const (
	helperServiceEnv = "SEED_TEST_SERVICE"
	helperRefusalEnv = "SEED_TEST_SERVICE_REFUSES" // it refuses to start while this file exists
	helperRefusal    = "the data directory is not private"
)

// TestServiceHelper is the service of TestServiceStatusSaysWhyItStopped.
func TestServiceHelper(t *testing.T) {
	name := os.Getenv(helperServiceEnv)
	if name == "" {
		t.Skip("only the service manager runs this")
	}
	err := winservice.Service{Name: name}.Run(func() (func(context.Context) error, error) {
		if _, err := os.Stat(os.Getenv(helperRefusalEnv)); err == nil {
			return nil, errors.New(helperRefusal)
		}
		return func(ctx context.Context) error { <-ctx.Done(); return nil }, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestServiceStatusSaysWhyItStopped(t *testing.T) {
	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("needs an elevated token")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		t.Fatal(err)
	}
	refuses := filepath.Join(t.TempDir(), "refuses")
	name := fmt.Sprintf("SeedStopReason%d", os.Getpid())
	service := winservice.Service{
		Name: name, DisplayName: name, Args: []string{"-test.run=^TestServiceHelper$"},
		InstallDir: filepath.Dir(exe), StartType: winservice.StartManual,
		Environment: []string{helperServiceEnv + "=" + name, helperRefusalEnv + "=" + refuses},
	}
	t.Cleanup(func() { _ = service.Uninstall() })
	if _, err = service.Install(); err != nil {
		t.Fatal(err)
	}
	status := func() string {
		t.Helper()
		var out bytes.Buffer
		if statusErr := writeServiceStatus(service, &out); statusErr != nil {
			t.Fatal(statusErr)
		}
		t.Logf("service status:\n%s", out.String())
		return out.String()
	}

	if err = os.WriteFile(refuses, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err = service.Start(); err == nil || !strings.Contains(err.Error(), helperRefusal) {
		t.Errorf("service start = %v, want the reason", err)
	}
	if got := status(); !strings.Contains(got, "Status:  Stopped\nReason:  ") || !strings.Contains(got, helperRefusal) {
		t.Errorf("after a refused start: %q", got)
	}

	if err = os.Remove(refuses); err != nil {
		t.Fatal(err)
	}
	if err = service.Start(); err != nil {
		t.Fatal(err)
	}
	if got := status(); strings.Contains(got, "Reason:") {
		t.Errorf("while it runs: %q", got)
	}
	if err = service.Stop(); err != nil {
		t.Fatal(err)
	}
	if got := status(); !strings.Contains(got, "Stopped") || strings.Contains(got, "Reason:") {
		t.Errorf("after a good start and a stop: %q", got)
	}
}

func TestWhereToSeeTheReason(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"read":                {nil, ""},
		"no service":          {fmt.Errorf("%w: Seed", winservice.ErrNotInstalled), ""},
		"not as this account": {fmt.Errorf("connect: %w", windows.ERROR_ACCESS_DENIED), "Only an administrator can see"},
		"another fault":       {errors.New("the registry is damaged"), "the registry is damaged"},
	} {
		got := whereReason(tc.err)
		if !strings.Contains(got, tc.want) || (tc.want == "") != (got == "") {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
		if got != "" && !strings.Contains(got, "`seed service status`") {
			t.Errorf("%s: %q names no command", name, got)
		}
	}
}
