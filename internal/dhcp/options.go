package dhcp

import (
	"time"

	"github.com/MustardSeedNetworks/seed/internal/capture"
	"github.com/MustardSeedNetworks/seed/internal/capture/nullcapture"
)

// Option configures optional dependencies of the dhcp constructors
// (NewMonitor, NewRogueDetector).
type Option func(*captureConfig)

// captureConfig collects optional construction settings.
type captureConfig struct {
	opener capture.Opener
	quiet  time.Duration
}

// WithCapture injects the live packet-capture Opener used to sniff DHCP traffic.
// The composition root passes the libpcap-backed adapter (internal/capture/pcap)
// under CGO; absent an override the default is the CGO-free no-op (nullcapture),
// so the dhcp package and its tests never link libpcap. A nil opener is ignored.
func WithCapture(opener capture.Opener) Option {
	return func(c *captureConfig) {
		if opener != nil {
			c.opener = opener
		}
	}
}

// WithQuietWindow sets how long a DHCP server may go without an offer before
// the rogue detector counts it as no longer offering; the default is the 24
// hours a server is kept after its last offer. A non-positive window is
// ignored.
func WithQuietWindow(quiet time.Duration) Option {
	return func(c *captureConfig) {
		if quiet > 0 {
			c.quiet = quiet
		}
	}
}

// resolveOptions applies opts over the CGO-free default opener and the
// default quiet window.
func resolveOptions(opts ...Option) captureConfig {
	cfg := captureConfig{opener: nullcapture.New(), quiet: serverExpiry}
	for _, opt := range opts {
		opt(&cfg)
	}
	return cfg
}

// resolveCapture applies opts over the CGO-free default opener.
func resolveCapture(opts ...Option) capture.Opener {
	return resolveOptions(opts...).opener
}
