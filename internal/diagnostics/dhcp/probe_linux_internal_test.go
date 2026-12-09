//go:build linux

package dhcp

import (
	"context"
	"os/exec"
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
	lease, err := probeLease(ctx, "eth0", bound)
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
		"eth0",
		fakeClient(`echo 'DHCPDISCOVER on eth0'; echo 'No DHCPOFFERS received.'; exit 2`),
	)
	if err == nil || !strings.Contains(err.Error(), "No DHCPOFFERS received.") {
		t.Errorf("probeLease error = %v, want the client's last word", err)
	}
}

func TestProbeLease_StopsAtTheDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()

	started := time.Now()
	if _, err := probeLease(ctx, "eth0", fakeClient(`exec sleep 30`)); err == nil {
		t.Fatal("a client that never leases produced a lease")
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Errorf("probeLease ran %s past a 300ms deadline", elapsed)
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
