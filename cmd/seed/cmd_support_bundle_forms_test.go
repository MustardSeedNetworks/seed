package main

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/tokens"
)

// secretForms are the ways a log line can hold a secret without naming it.
func secretForms(secret string) map[string]string {
	raw := []byte(secret)
	return map[string]string{
		"text":               secret,
		"quoted":             strconv.Quote(secret),
		"base64":             base64.StdEncoding.EncodeToString(raw),
		"base64, no padding": base64.RawStdEncoding.EncodeToString(raw),
		"base64url":          base64.URLEncoding.EncodeToString(raw),
		"base64url, short":   base64.RawURLEncoding.EncodeToString(raw),
		"hex":                hex.EncodeToString(raw),
		"upper-case hex":     strings.ToUpper(hex.EncodeToString(raw)),
		"numbers":            fmt.Sprintf("%d", raw),
		"JSON numbers":       strings.ReplaceAll(fmt.Sprintf("%d", raw), " ", ","),
	}
}

func TestSupportBundleCarriesNoSecretInAnyForm(t *testing.T) {
	const (
		setupCode     = "ABCDE-FGHJK-23456-MNPQR"
		recoveryToken = "RRRRR-SSSSS-TTTTT-VVVVV"
		community     = "community-SENTINEL-snmp"
	)
	record, token, err := tokens.New("ana", "ci", roles.Admin)
	if err != nil {
		t.Fatal(err)
	}
	in := newOpsInstall(t, func(doc map[string]any) { setPath(doc, "alerts.trap.community", community) })
	codes := api.OneTimeCodeFiles(filepath.Dir(in.dbPath))
	in.writeFile(codes[0], setupCode+"\n")
	in.writeFile(codes[1], recoveryToken+"\n")

	forms := map[string]string{
		"API token": token, "API token in an address": "/v1/" + token + "/x",
		"setup code, no dashes":     strings.ReplaceAll(setupCode, "-", ""),
		"recovery token, no dashes": strings.ReplaceAll(recoveryToken, "-", ""),
		"used setup code":           "ZZZZZ-FGHJK-23456-MNPQR",
	}
	for _, secret := range []string{setupCode, recoveryToken, community} {
		for name, form := range secretForms(secret) {
			forms[secret[:5]+" "+name] = form
		}
	}
	harmless := []string{
		"token " + record.Prefix + " created",
		"id 52c8556935c63d16f9621237892083cb",
		"commit aaebd8f2c1d3e4f5061728394a5b6c7d8e9f0a1b",
		"bssid aa:bb:cc:dd:ee:ff",
		"8f6f8712-bdd4-4ad7-a5b7-91f4d543dcd1",
		"target=10.1.1.1",
	}
	var log strings.Builder
	for _, form := range forms {
		fmt.Fprintf(&log, "seen %s here\n", form)
	}
	log.WriteString(strings.Join(harmless, "\n") + "\n")
	in.writeFile(in.logFile, log.String())

	out := filepath.Join(t.TempDir(), "bundle.tar.gz")
	if code, stdout, stderr := in.run("support-bundle", "-o", out); code != 0 {
		t.Fatalf("exit = %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	files := readTarGz(t, out)
	for name, form := range forms {
		if strings.Contains(files.all(), strings.Trim(form, `"[]=`)) {
			t.Errorf("the bundle carries: %s", name)
		}
	}
	if seen := strings.Count(files["logs/seed.log"], "seen "); seen != len(forms) {
		t.Errorf("the log kept %d of %d lines", seen, len(forms))
	}
	for _, line := range harmless {
		if !strings.Contains(files["logs/seed.log"], line+"\n") {
			t.Errorf("the log lost %q", line)
		}
	}
	manifest := files["manifest.json"]
	if strings.Contains(manifest, "[REDACTED]") || strings.Contains(manifest, "unreadable") {
		t.Errorf("manifest.json = %s", manifest)
	}
}

func TestSupportBundleSaysWhichCodeItCouldNotRead(t *testing.T) {
	in := newOpsInstall(t, nil)
	code := api.OneTimeCodeFiles(filepath.Dir(in.dbPath))[0]
	in.writeFile(filepath.Join(code, "a-directory-in-its-place"), "")

	out := filepath.Join(t.TempDir(), "bundle.tar.gz")
	exit, stdout, stderr := in.run("support-bundle", "-o", out)
	if exit != 0 || !strings.Contains(stderr, filepath.Base(code)) {
		t.Errorf("exit = %d\nstdout: %s\nstderr: %s", exit, stdout, stderr)
	}
	if manifest := readTarGz(t, out)["manifest.json"]; !strings.Contains(manifest, `"unreadable"`) {
		t.Errorf("manifest.json = %s", manifest)
	}
}
