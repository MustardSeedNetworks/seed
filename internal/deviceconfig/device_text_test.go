package deviceconfig_test

import (
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"

	"github.com/MustardSeedNetworks/seed/internal/deviceconfig"
)

const quotedLine = "% Invalid input: snmp-server community planted ro"

// TestADevicesQuotedCredentialStaysOutOfTheError: a device that refuses a
// line can quote it, over each way Seed reads what a device says.
func TestADevicesQuotedCredentialStaysOutOfTheError(t *testing.T) {
	t.Parallel()
	image := deviceconfig.DeviceImage{Dir: "flash:", Name: "a.bin", Size: 1}
	for name, fail := range map[string]func(t *testing.T) error{
		"what a command prints as its error": func(t *testing.T) error {
			dev := startSSHDevice(t, deviceOpts{password: "s3cret", refusal: quotedLine})
			_, err := deviceconfig.SSHFetcher{}.Fetch(fetchCtx(t),
				dev.request(t, "s3cret", "show running-config", dev.fingerprint))
			return err
		},
		"a NETCONF error": func(t *testing.T) error {
			d := &netconfDatastores{
				capabilities: []string{base10, capCandidate, capConfirmed, capValidate},
				fail:         map[string]string{"edit-config": quotedLine},
			}
			_, err := deviceconfig.SSHFetcher{}.DryRun(fetchCtx(t), startNETCONFDatastores(t, d))
			return err
		},
		"what the CLI prints": func(t *testing.T) error {
			dev := startSSHDevice(t, deviceOpts{password: "s3cret", exec: func(string) (string, bool) {
				return quotedLine + "\r\n", true
			}})
			fr := dev.request(t, "s3cret", "", dev.fingerprint)
			_, err := deviceconfig.SSHFetcher{}.ImageFacts(fetchCtx(t), deviceconfig.DeviceRequest{
				Host: fr.Host, Port: fr.Port, User: fr.User, Password: fr.Password,
				PinnedHostKey: fr.PinnedHostKey, Platform: deviceconfig.PlatformCiscoIOS,
			})
			return err
		},
		"a refused copy": func(t *testing.T) error {
			dev := startSSHDevice(t, deviceOpts{password: "s3cret", scp: func(ch ssh.Channel, _ string) {
				_, _ = io.WriteString(ch, "\x01"+quotedLine+"\n")
			}})
			fr := dev.request(t, "s3cret", "", dev.fingerprint)
			return deviceconfig.SSHFetcher{}.CopyImage(fetchCtx(t), deviceconfig.DeviceRequest{
				Host: fr.Host, Port: fr.Port, User: fr.User, Password: fr.Password,
				PinnedHostKey: fr.PinnedHostKey, Platform: deviceconfig.PlatformCiscoIOS,
			}, image, strings.NewReader("x"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := fail(t)
			require.ErrorIs(t, err, deviceconfig.ErrCommand)
			require.ErrorContains(t, err, "% Invalid input: snmp-server community [REDACTED] ro")
			require.NotContains(t, err.Error(), "planted")
		})
	}
}

// TestABackupKeepsADevicesErrorWithoutItsCredentials looks at what a run answers
// and what it stores, for the ways a configuration writes a credential. What a
// device says without one stays as it is.
func TestABackupKeepsADevicesErrorWithoutItsCredentials(t *testing.T) {
	t.Parallel()
	for said, want := range map[string]string{
		quotedLine: "% Invalid input: snmp-server community [REDACTED] ro",
		"% Invalid input: enable secret 5 $1$planted":           "% Invalid input: enable secret [REDACTED]",
		"% Invalid input: username ops password 0 planted":      "% Invalid input: username ops password [REDACTED]",
		"% Invalid input: tacacs-server key 7 planted":          "% Invalid input: tacacs-server key [REDACTED]",
		`error: encrypted-password "$6$planted"`:                "error: encrypted-password [REDACTED]",
		`error: authentication-key "$9$planted"; bad`:           "error: authentication-key [REDACTED]; bad",
		`error: pre-shared-key ascii-text "$9$planted"`:         "error: pre-shared-key ascii-text [REDACTED]",
		"% Invalid input: tacacs-server key planted":            "% Invalid input: tacacs-server key [REDACTED]",
		"% Invalid input: radius-server key planted":            "% Invalid input: radius-server key [REDACTED]",
		"% Invalid input: radius-server host r1 key planted":    "% Invalid input: radius-server host r1 key [REDACTED]",
		"% Invalid input: key-string planted":                   "% Invalid input: key-string [REDACTED]",
		"% Invalid input: username ops password planted":        "% Invalid input: username ops password [REDACTED]",
		"% Invalid input: api-key planted":                      "% Invalid input: api-key [REDACTED]",
		"% password required":                                   "% password required",
		"% host key mismatch":                                   "% host key mismatch",
		"% invalid key length":                                  "% invalid key length",
		"% Authorization failed":                                "% Authorization failed",
		"% Invalid input detected at '^' marker.":               "% Invalid input detected at '^' marker.",
		"% Error copying to flash:/x (No space left on device)": "% Error copying to flash:/x (No space left on device)",
	} {
		t.Run(said, func(t *testing.T) {
			t.Parallel()
			dev := startSSHDevice(t, deviceOpts{password: "s3cret", refusal: said})
			fr := dev.request(t, "s3cret", "", dev.fingerprint)
			tgt := target("dct-1", fr.Host, deviceconfig.PlatformCiscoIOS)
			tgt.Port, tgt.HostKeySHA256 = fr.Port, dev.fingerprint
			repo := newMemRepo(tgt)
			svc, err := deviceconfig.NewService(
				repo,
				sshCreds(),
				prefixCipher{},
				deviceconfig.SSHFetcher{},
				&memAlerts{},
			)
			require.NoError(t, err)

			res, err := svc.Run(fetchCtx(t), client, nil, func(float64) {})
			require.NoError(t, err)
			answered, err := json.Marshal(res)
			require.NoError(t, err)
			stored, err := json.Marshal(repo.backups)
			require.NoError(t, err)
			require.Len(t, res.Results, 1)
			require.Len(t, repo.backups, 1)
			require.True(t, strings.HasSuffix(res.Results[0].Error, ": "+want), "answered %s", answered)
			require.True(t, strings.HasSuffix(repo.backups[0].Error, ": "+want), "stored %s", stored)
			require.NotContains(t, string(answered)+string(stored), "planted")
		})
	}
}
