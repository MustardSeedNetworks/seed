//go:build integration

// SPDX-License-Identifier: BUSL-1.1

package dns_test

// These tests query real resolvers on port 53 (the system's, and public ones a
// test names), so they need the network and run only under -tags integration.
// Lookup behaviour itself is covered hermetically by TestLookupOutcome.

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/dns"
)

func TestTest(t *testing.T) {
	tester := dns.NewTester("", "google.com", dns.DefaultThresholds())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	result := tester.Test(ctx)
	if result == nil {
		t.Fatal("Test returned nil")
	}

	if result.TestHostname != "google.com" {
		t.Errorf("expected test hostname google.com, got %s", result.TestHostname)
	}
	if result.Forward == nil {
		t.Error("expected forward lookup result")
	}
	if result.ForwardIPv6 == nil {
		t.Error("expected forward IPv6 lookup result")
	}
}

func TestTestWithEmptyServer(t *testing.T) {
	tester := dns.NewTester("", "google.com", dns.DefaultThresholds())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	result := tester.Test(ctx)
	if result == nil {
		t.Fatal("Test returned nil")
	}
	if result.Server != "" {
		t.Errorf("expected an empty server for the system resolver, got %q", result.Server)
	}
}

func TestTestServer(t *testing.T) {
	tester := dns.NewTester("", "google.com", dns.DefaultThresholds())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	result := tester.TestServer(ctx, "8.8.8.8")
	if result == nil {
		t.Fatal("TestServer returned nil")
	}
	if result.Server != "8.8.8.8" {
		t.Errorf("expected server '8.8.8.8', got %q", result.Server)
	}
	if result.Forward == nil {
		t.Error("expected Forward result")
	}
	if result.ForwardIPv6 == nil {
		t.Error("expected ForwardIPv6 result")
	}
}

func TestTestWithConfiguredServers(t *testing.T) {
	tester := dns.NewTester("", "google.com", dns.DefaultThresholds())
	tester.SetConfiguredServers([]dns.ConfiguredServer{
		{Address: "8.8.4.4", Enabled: true},
		{Address: "1.0.0.1", Enabled: false}, // disabled
	})

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	result := tester.Test(ctx)
	if result == nil {
		t.Fatal("Test returned nil")
	}

	// Check that enabled configured server is in the list.
	found := slices.Contains(result.Servers, "8.8.4.4")
	if !found {
		t.Error("expected enabled configured server '8.8.4.4' to be in servers list")
	}
}

func TestTestPerServerResults(t *testing.T) {
	tester := dns.NewTester("", "google.com", dns.DefaultThresholds())
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	result := tester.Test(ctx)
	if result == nil {
		t.Fatal("Test returned nil")
	}

	// PerServerResults should contain results for each system DNS server.
	if result.PerServerResults == nil {
		t.Error("PerServerResults should not be nil")
	}
}
