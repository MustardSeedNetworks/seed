// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/ifpolicy"

	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
	"github.com/MustardSeedNetworks/seed/internal/testutil/accesstest"
)

func TestInterfaceCommand(t *testing.T) {
	host, err := ifpolicy.HostInterfaces()
	if err != nil || len(host) == 0 {
		t.Skip("no network interface available")
	}
	name := host[0]
	store := ifapproval.Own(filepath.Join(t.TempDir(), ifapproval.FileName))
	list := func(_ context.Context, out io.Writer) error { return listApprovals(store, out) }
	approve := func(n string) func(context.Context, io.Writer) error {
		return func(ctx context.Context, out io.Writer) error { return approveInterface(ctx, store, n, out) }
	}
	remove := func(n string) func(context.Context, io.Writer) error {
		return func(_ context.Context, out io.Writer) error { return removeInterface(store, n, out) }
	}

	steps := []struct {
		name    string
		run     func(context.Context, io.Writer) error
		wantOut string
		wantErr string
	}{
		{name: "list nothing", run: list, wantOut: "No interface is approved"},
		{name: "approve", run: approve(name), wantOut: "Approved " + name},
		{name: "approve again", run: approve(name), wantOut: "already approved"},
		{name: "list it", run: list, wantOut: name + "\n"},
		{name: "remove", run: remove(name), wantOut: "Withdrew " + name},
		{name: "remove again", run: remove(name), wantErr: "is not approved"},
		{name: "approve a missing interface", run: approve("seed-nosuch0"), wantErr: "does not exist on this host"},
	}
	for _, step := range steps {
		var out bytes.Buffer
		runErr := step.run(t.Context(), &out)
		if step.wantErr != "" {
			if runErr == nil || !strings.Contains(runErr.Error(), step.wantErr) {
				t.Fatalf("%s: err = %v, want %q", step.name, runErr, step.wantErr)
			}
			continue
		}
		if runErr != nil || !strings.Contains(out.String(), step.wantOut) {
			t.Fatalf("%s: out %q, err %v; want %q", step.name, out.String(), runErr, step.wantOut)
		}
	}
}

// Only the administrator account edits the installed file, and the refusal
// is the exact command to run instead, with the refused exit status.
func TestInterfaceCommandNamesSudoWhenNotTheOwner(t *testing.T) {
	accesstest.AsUser(t, func() { requireAdministratorCommand(t) })
}

func requireAdministratorCommand(t *testing.T) {
	t.Helper()
	store := ifapproval.Installed()
	for _, run := range []func() error{
		func() error { return approveInterface(t.Context(), store, "eth1", io.Discard) },
		func() error { return removeInterface(store, "eth1", io.Discard) },
	} {
		err := run()
		if code, ok := codeOf(err); !ok || code != exitRefused {
			t.Fatalf("err = %v, want exit status %d", err, exitRefused)
		}
		if !strings.Contains(err.Error(), ifapproval.AdminCommand("interface ")) ||
			!strings.Contains(err.Error(), " eth1`") {
			t.Fatalf("err = %v, want the administrator command", err)
		}
	}
}

// A name a terminal could read as something else is never put into a command.
func TestInterfaceCommandLeavesOddNamesOut(t *testing.T) {
	accesstest.AsUser(t, func() { requireNoCommandForAnOddName(t) })
}

func requireNoCommandForAnOddName(t *testing.T) {
	t.Helper()
	store := ifapproval.Installed()
	const name = "LAN & more"
	for _, err := range []error{
		approveInterface(t.Context(), store, name, io.Discard),
		removeInterface(store, name, io.Discard),
	} {
		if err == nil || strings.Contains(err.Error(), "more`") || strings.Contains(err.Error(), "interface approve") {
			t.Errorf("err = %v, want words and no command", err)
		}
	}
}
