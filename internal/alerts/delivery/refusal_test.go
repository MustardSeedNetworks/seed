package delivery_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/alerts/delivery"
)

// A refusal is logged, so it names the field and never what was typed there:
// some people type a password into an address.
func TestRefusalsDoNotRepeatTheHost(t *testing.T) {
	t.Parallel()
	const typed = "user:typed-secret@host"
	for name, err := range map[string]error{
		"email":  delivery.ValidateEmail(delivery.EmailConfig{Host: typed, From: "a@example.com", To: []string{"b@example.com"}}),
		"trap":   delivery.ValidateTrap(delivery.TrapConfig{Host: typed, Community: "c"}),
		"syslog": delivery.ValidateSyslog(delivery.SyslogConfig{Host: typed}),
	} {
		require.ErrorIs(t, err, delivery.ErrInvalidConfig, name)
		require.ErrorContains(t, err, "host must be a bare host name", name)
		require.NotContains(t, err.Error(), "typed-secret", name)
	}
}
