package delivery_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/alerts/delivery"
)

// outcome keeps what the inbox shows of a delivery.
type outcome struct{ text string }

func (o *outcome) RecordDelivery(
	_ context.Context, _ int64, _ alerts.Channel, _ string, _ time.Time, text string,
) error {
	o.text = text
	return nil
}

// The path of a receiver's address is its credential, and net/http quotes the
// address, a redirect's or a proxy's in its errors.
func TestWebhookErrorsWithholdTheAddress(t *testing.T) {
	t.Parallel()
	const (
		slack = "/services/T0SENTINEL/B1SENTINEL/pathSENTINEL"
		teams = "/webhookb2/aSENTINEL-11@bSENTINEL-22/IncomingWebhook/cSENTINEL/dSENTINEL?sig=eSENTINEL"
	)
	stop := make(chan struct{})
	stalled := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-stop }))
	t.Cleanup(stalled.Close)
	t.Cleanup(func() { close(stop) })
	untrusted := httptest.NewTLSServer(http.NotFoundHandler())
	untrusted.Config.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)
	t.Cleanup(untrusted.Close)
	closed := httptest.NewServer(http.NotFoundHandler())
	closedAddress := closed.Listener.Addr().String()
	closed.Close()
	redirects := func(to string) string {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", to)
			w.WriteHeader(http.StatusTemporaryRedirect)
		}))
		t.Cleanup(srv.Close)
		return srv.URL
	}
	proxied := func(proxy string, err error) http.RoundTripper {
		return &http.Transport{Proxy: func(*http.Request) (*url.URL, error) {
			if err != nil {
				return nil, err
			}
			return url.Parse(proxy)
		}}
	}
	noDNS := &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) {
		return nil, &net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{
			Err: "no such host", Name: "hooks.example.com", IsNotFound: true,
		}}
	}}

	for name, tt := range map[string]struct {
		base      string
		transport http.RoundTripper
		says      string
	}{
		"no DNS":            {"https://hooks.example.com", noDNS, "lookup hooks.example.com: no such host"},
		"refused":           {"http://" + closedAddress, nil, closedAddress},
		"timeout":           {stalled.URL, nil, "imeout"},
		"bad certificate":   {untrusted.URL, nil, "certificate"},
		"redirect, refused": {redirects("http://" + closedAddress + slack), nil, closedAddress},
		"redirect, broken":  {redirects("http://h:pSENTINEL" + slack), nil, "could not send alert"},
		"redirect, loop":    {redirects(slack), nil, "could not send alert"},
		"proxy, refused":    {"http://hooks.example.com", proxied("http://u:pwSENTINEL@"+closedAddress, nil), closedAddress},
		"proxy, broken": {
			"http://hooks.example.com", proxied("", errors.New(`invalid proxy address "http://u:pwSENTINEL@h"`)),
			"http://hooks.example.com",
		},
	} {
		for _, path := range []string{slack, teams} {
			t.Run(fmt.Sprintf("%s %.8s", name, path), func(t *testing.T) {
				t.Parallel()
				client := &http.Client{Transport: tt.transport, Timeout: time.Second}
				checkFailedWebhook(t, tt.base+path, client, tt.says)
			})
		}
	}
}

// checkFailedWebhook sends to address, which fails, and checks each place that
// says why.
func checkFailedWebhook(t *testing.T, address string, client *http.Client, says string) {
	t.Helper()
	var log bytes.Buffer
	inbox := &outcome{}
	n, err := delivery.NewWebhook(delivery.WebhookConfig{
		URL:         address,
		Secret:      signingKey,
		Client:      client,
		Logger:      slog.New(slog.NewTextHandler(&log, nil)),
		Recorder:    inbox,
		MaxAttempts: 1,
	})
	if err != nil {
		t.Fatalf("NewWebhook: %v", err)
	}
	testSend := n.SendNow(t.Context(), testAlert())
	if testSend == nil {
		t.Fatal("the test alert was sent")
	}
	n.Start()
	n.Deliver(context.Background(), testAlert())
	if !waitFor(t, func() bool { return n.Status().Failed == 1 }) {
		t.Fatal("the delivery did not fail")
	}
	n.Stop(context.Background())

	for where, text := range map[string]string{
		"log": log.String(), "status": n.Status().LastError, "inbox": inbox.text, "test alert": testSend.Error(),
	} {
		if strings.Contains(text, "SENTINEL") || strings.Contains(text, "services") ||
			strings.Contains(text, "webhookb2") {
			t.Errorf("the %s holds a part of the address: %s", where, text)
		}
		if !strings.Contains(text, says) {
			t.Errorf("the %s does not say %q: %s", where, says, text)
		}
	}
}

func TestRefusedWebhookAddressIsNotQuoted(t *testing.T) {
	t.Parallel()
	err := delivery.ValidateURL("https://hooks.example.com:pSENTINEL/services/%zz")
	if !errors.Is(err, delivery.ErrInvalidConfig) || strings.Contains(err.Error(), "SENTINEL") {
		t.Errorf("ValidateURL = %v", err)
	}
}
