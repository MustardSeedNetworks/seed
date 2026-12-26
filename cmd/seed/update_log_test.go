// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/update"
)

// What an undone update keeps of the log. The lines are from real starts, good and
// bad; those with a value in braces were made up.
func TestUndoneUpdateLogLines(t *testing.T) {
	dir := t.TempDir()
	cli := updateCLI(
		layout{DBPath: filepath.Join(dir, "seed.db"), LogFile: filepath.Join(dir, "seed.log")},
		io.Discard,
		io.Discard,
	)
	// Put together here, so that no scanner takes one for a real secret.
	random := strings.Repeat("q7Xv2LmP", 4)
	values := map[string]string{
		"{code}":    strings.Join([]string{"7KQ4M", "X2WRT", "9HNBC", "P5VDE"}, "-"),
		"{session}": "eyJ" + random + ".eyJ" + random + "." + random,
		"{random}":  random,
		"{plain}":   "planted",
	}
	for _, tc := range []struct{ line, want string }{
		{`time=2026-12-24T09:05:27.807Z level=INFO msg="Database initialized" path=/var/lib/seed/seed.db`, `time=2026-12-24T09:05:27.807Z level=INFO msg="Database initialized" path=/var/lib/seed/seed.db`},
		{`time=2026-12-24T09:05:27.807Z level=INFO msg="engine skipped: license tier below minimum" engine=snmp-poller current_tier=0 min_tier=1`, `time=2026-12-24T09:05:27.807Z level=INFO msg="engine skipped: license tier below minimum" engine=snmp-poller current_tier=0 min_tier=1`},
		{`time=2026-12-24T09:05:27.807Z level=INFO msg="Link monitor started" interface=en0 state=up`, `time=2026-12-24T09:05:27.807Z level=INFO msg="Link monitor started" interface=en0 state=up`},
		{`time=2026-12-24T09:05:27.807Z level=INFO msg="Starting HTTPS server" addr=[::]:8443 tls_version=1.3`, `time=2026-12-24T09:05:27.807Z level=INFO msg="Starting HTTPS server" addr=[::]:8443 tls_version=1.3`},
		{`time=2026-12-24T09:05:27.807Z level=INFO msg="MIB database initialized" oid_entries=1137 mib_count=0`, `time=2026-12-24T09:05:27.807Z level=INFO msg="MIB database initialized" oid_entries=1137 mib_count=0`},
		{`time=2026-12-24T09:05:27.807Z level=INFO msg="Received signal, shutting down gracefully (press Ctrl+C again to force)" signal=terminated`, `time=2026-12-24T09:05:27.807Z level=INFO msg="Received signal, shutting down gracefully (press Ctrl+C again to force)" signal=terminated`},
		{"Error: cannot open the database /var/lib/seed/seed.db: check database: file is not a database (26).", "Error: cannot open the database /var/lib/seed/seed.db: check database: file is not a database (26)."},
		{`time=2026-12-24T09:05:27.807Z level=INFO msg="Setup pending: enter the setup code from this file in the setup wizard" event=auth.setup.code_issued path=/var/lib/seed/setup/setup-code`, `time=2026-12-24T09:05:27.807Z level=INFO msg="Setup pending: enter the setup code [REDACTED] this file in the setup wizard" event=auth.setup.code_issued path=[REDACTED]`},
		{"GET /api/v1/auth/sso/corp/callback?code={plain}&state={random} status=502", "GET /api/v1/auth/sso/corp/callback?code=[REDACTED]&[REDACTED] status=502"},
		{"the code {code} was refused", "the code [REDACTED] was refused"},
		{"open https://localhost:8443/setup#code={code}", "open https://localhost:8443/[REDACTED]"},
		{"session {session} refused", "session [REDACTED] refused"},
		{"Cookie: seed_session={session}", "Cookie: [REDACTED]"},
		{"api token sd_pat_{random} refused", "api token [REDACTED] refused"},
		{"redirect to https://login.example.com/authorize?login_hint={plain}", "redirect to https://login.example.com/[REDACTED]"},
		{"sign-in of admin@example.com refused", "sign-in of [REDACTED] refused"},
		// Nothing marks this one as a secret, so it stays. Only an administrator is
		// shown the lines, who can read the service's log as well.
		{"auth failed for {plain}", "auth failed for planted"},
	} {
		line := tc.line
		for name, value := range values {
			line = strings.ReplaceAll(line, name, value)
		}
		if got := strings.Join(update.LogLines(cli.Redact, []byte(line)), "|"); got != tc.want {
			t.Errorf("%q\nbecame %q\nwant   %q", line, got, tc.want)
		}
	}
}
