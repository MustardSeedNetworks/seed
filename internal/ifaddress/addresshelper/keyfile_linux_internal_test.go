// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package addresshelper

import "testing"

// NetworkManager's files keep spaces after a value. One that begins with a
// space has it escaped.
func TestSpacesInValues(t *testing.T) {
	t.Parallel()
	const text = "  [802-1x]  \r\n  identity = someone\n  # a note\npassword=ends in two  \npin=\\sbegins with one\npath=a\\\\b\\s\n"
	profile := parseKeyfile(text)
	for key, want := range map[string]string{
		"identity": "someone", "password": "ends in two  ", "pin": `\sbegins with one`, "path": `a\\b\s`,
	} {
		if got := profile.get("802-1x", key); got != want {
			t.Errorf("%s is %q, want %q", key, got, want)
		}
	}
	if again := parseKeyfile(
		profile.String(),
	); again.String() != profile.String() ||
		again.settings() != profile.settings() {
		t.Errorf("written again: %q", again.String())
	}
	if other := parseKeyfile(
		"[802-1x]\npassword=ends in two\n",
	); other.get(
		"802-1x",
		"password",
	) == profile.get(
		"802-1x",
		"password",
	) {
		t.Error("the spaces do not count")
	}
}
