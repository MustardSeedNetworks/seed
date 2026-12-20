package snmp

import (
	"context"
	"fmt"
	"time"

	"github.com/gosnmp/gosnmp"
)

// communityProbeTimeout bounds each GET of the community probe. The probe is
// a yes/no question asked after a full v3 walk, and an agent that refuses a
// community stays silent rather than answering, so every refused community
// costs this long.
const communityProbeTimeout = 2 * time.Second

// AnswersCommunity reports whether the agent at ip, which the caller already
// reached over SNMPv3, also answers an SNMPv2c GET of sysObjectID.0 with one
// of the communities the operator configured in cfg. It sends one GET per
// community, with no retries, and stops at the first answer. With no
// community configured it sends nothing: it never guesses one.
//
// It asks v2c only. An agent that accepts a community over v1 accepts the
// same community over v2c in practice, so a second v1 probe would add packets
// without adding findings.
//
// The answer deliberately does not say which community answered. The probe
// exists to raise a finding, and that finding must not name a secret.
func AnswersCommunity(ctx context.Context, ip string, cfg *Session) bool {
	if cfg == nil {
		return false
	}
	return answersCommunity(ctx, cfg.Communities, func(ctx context.Context, community string) error {
		return getSysObjectIDv2c(ctx, ip, community, cfg.Port)
	})
}

// answersCommunity tries get with each community in turn and reports whether
// any succeeded, stopping at the first that does or when ctx ends.
func answersCommunity(
	ctx context.Context,
	communities []Community,
	get func(ctx context.Context, community string) error,
) bool {
	for _, c := range communities {
		if ctx.Err() != nil {
			return false
		}
		if get(ctx, c.String) == nil {
			return true
		}
	}
	return false
}

// getSysObjectIDv2c sends one v2c GET of sysObjectID.0. Any response, even
// one carrying an error status, means the agent accepted the community: a v2c
// agent drops a request whose community it does not accept without a reply.
func getSysObjectIDv2c(ctx context.Context, ip, community string, port int) error {
	params := &gosnmp.GoSNMP{
		Context:   ctx,
		Target:    ip,
		Port:      uint16(port), // #nosec G115 -- Port validated by config (1-65535)
		Community: community,
		Version:   gosnmp.Version2c,
		Timeout:   communityProbeTimeout,
		Retries:   0,
	}
	if err := params.Connect(); err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer func() { _ = params.Conn.Close() }()

	if _, err := params.Get([]string{OIDSysObjectID}); err != nil {
		return fmt.Errorf("get: %w", err)
	}
	return nil
}
