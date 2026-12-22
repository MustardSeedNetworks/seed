//go:build linux

package dhcp

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeClient stands in for dhclient: script runs under sh with the lease file
// as $1, the way dhclient is handed -lf.
func fakeClient(script string) leaseCommand {
	return func(ctx context.Context, leaseFile, _ string) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", script, "sh", leaseFile)
	}
}

// A foreground dhclient writes its lease once bound and then keeps running.
// The probe must return that lease as soon as it is written, not when the
// deadline stops the client.
func TestProbeLease_ReturnsTheLeaseOnceBound(t *testing.T) {
	bound := fakeClient(`printf 'lease {\n  fixed-address 10.254.210.100;\n  option subnet-mask 255.255.255.0;\n` +
		`  option routers 10.254.210.1;\n  option dhcp-server-identifier 10.254.210.1;\n}\n' >"$1"; exec sleep 30`)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()

	started := time.Now()
	lease, err := probeLease(ctx, t.TempDir(), "lo", bound)
	if err != nil {
		t.Fatalf("probeLease: %v", err)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Errorf("probeLease returned after %s; it waited for the client instead of reading its lease", elapsed)
	}
	if lease.IPAddress != "10.254.210.100" || lease.Gateway != "10.254.210.1" || lease.SubnetMask != "255.255.255.0" {
		t.Errorf("lease = %+v, want the one the client wrote", lease)
	}
}

func TestProbeLease_ReportsWhyThereIsNoLease(t *testing.T) {
	_, err := probeLease(
		t.Context(),
		t.TempDir(),
		"lo",
		fakeClient(`echo 'DHCPDISCOVER on lo'; echo 'No DHCPOFFERS received.'; exit 2`),
	)
	if err == nil || !strings.Contains(err.Error(), "No DHCPOFFERS received.") {
		t.Errorf("probeLease error = %v, want the client's last word", err)
	}
}

func TestProbeLease_StopsAtTheDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()

	started := time.Now()
	if _, err := probeLease(ctx, t.TempDir(), "lo", fakeClient(`exec sleep 30`)); err == nil {
		t.Fatal("a client that never leases produced a lease")
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Errorf("probeLease ran %s past a 300ms deadline", elapsed)
	}
}

// The probe's files go where a confined dhclient may write them, under
// dhclient* names of their own, and none outlive it.
func TestProbeLease_UsesItsOwnFilesAndRemovesThem(t *testing.T) {
	dir := t.TempDir()
	var leases []string
	client := func(ctx context.Context, lf, pf string) *exec.Cmd {
		leases = append(leases, lf)
		if filepath.Dir(lf) != dir || filepath.Dir(pf) != dir ||
			!strings.HasPrefix(filepath.Base(lf), "dhclient-seed-probe-lo-") || !strings.HasSuffix(lf, ".lease") ||
			strings.TrimSuffix(pf, ".pid") != strings.TrimSuffix(lf, ".lease") {
			t.Errorf("probe files = %s, %s", lf, pf)
		}
		return exec.CommandContext(ctx, "sh", "-c", `echo $$ >"$2"; : >"$1"; echo 'No DHCPOFFERS received.'; exit 2`,
			"sh", lf, pf)
	}
	for range 2 {
		if _, err := probeLease(t.Context(), dir, "lo", client); err == nil {
			t.Fatal("an empty lease file was read as a lease")
		}
	}
	if len(leases) != 2 || leases[0] == leases[1] {
		t.Errorf("two probes used lease files %q; each wants its own", leases)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("probes left %d files behind, first %s", len(entries), entries[0].Name())
	}
}

// The interface name reaches a file path, so it must be one of the host's.
func TestProbeLease_RefusesAnUnknownInterface(t *testing.T) {
	dir := t.TempDir()
	ran := false
	client := func(ctx context.Context, _, _ string) *exec.Cmd {
		ran = true
		return exec.CommandContext(ctx, "true")
	}
	if _, err := probeLease(t.Context(), dir, "../../etc/seed", client); err == nil || ran {
		t.Errorf("probeLease(../../etc/seed) = %v, client ran %t; want a refusal before the client", err, ran)
	}
}

// A dhclient renewal must write the lease where the lease lookup reads it;
// left to its default file, the renewed lease is never seen.
func TestRenewCommands_DHClientRenewsIntoTheLeaseSeedReads(t *testing.T) {
	i := slices.IndexFunc(renewCommands(), func(c renewCommand) bool { return c.name == "dhclient" })
	if i < 0 {
		t.Fatal("no dhclient renew command")
	}
	args := renewCommands()[i].args("eth0")
	lf := slices.Index(args, "-lf")
	if lf < 0 || lf+1 >= len(args) {
		t.Fatalf("dhclient renew args %q name no lease file", args)
	}
	read := make([]string, 0, len(leaseFilePathTemplates()))
	for _, template := range leaseFilePathTemplates() {
		read = append(read, strings.ReplaceAll(template, "%s", "eth0"))
	}
	if !slices.Contains(read, args[lf+1]) {
		t.Errorf("dhclient renews into %s, which the lease lookup never reads (%q)", args[lf+1], read)
	}
	if args[len(args)-1] != "eth0" {
		t.Errorf("dhclient renew args %q do not end with the interface", args)
	}
}
