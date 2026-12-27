package api

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gopacket/gopacket/layers"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/capture/capturetest"
	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
	wificapture "github.com/MustardSeedNetworks/seed/internal/wifi/capture"
	"github.com/MustardSeedNetworks/seed/internal/wifi/radio"
	"github.com/MustardSeedNetworks/seed/internal/wifi/visibility"
)

const (
	wifiCapturePath      = APIVersionPrefix + "/wifi/capture"
	wifiCaptureStartPath = wifiCapturePath + "/start"
	wifiCaptureStopPath  = wifiCapturePath + "/stop"
)

// fakeWiFi is a host's one card and the radio behind it.
type fakeWiFi struct {
	card        string
	path        radio.Path
	otherWayOut bool
	connected   bool
	enableErr   error
	backErr     error
	saveErr     error
	wanted      wificapture.Wanted

	local, peer netip.Addr // of the last request
}

func (f *fakeWiFi) Cards(context.Context) ([]string, error) { return []string{f.card}, nil }
func (*fakeWiFi) Network(string) string                     { return "office" }
func (f *fakeWiFi) OtherWayOut(string) bool                 { return f.otherWayOut }

func (f *fakeWiFi) Connected(context.Context, string) bool { return f.connected }

func (f *fakeWiFi) RequestPath(_ string, local, peer netip.Addr) radio.Path {
	f.local, f.peer = local, peer
	return f.path
}

func (f *fakeWiFi) Enable(context.Context, string) (wificapture.Monitor, error) {
	return f, f.enableErr
}
func (*fakeWiFi) Name() string                    { return "seedmon0" }
func (*fakeWiFi) TakeAgain(context.Context) error { return nil }
func (*fakeWiFi) Removed(context.Context) bool    { return false }

func (*fakeWiFi) NextChannel(context.Context) error { return nil }
func (f *fakeWiFi) GiveBack() error                 { return f.backErr }

func (f *fakeWiFi) Load(context.Context) (wificapture.Wanted, error) { return f.wanted, nil }
func (f *fakeWiFi) Save(_ context.Context, w wificapture.Wanted) error {
	if w.Card == "" && f.saveErr != nil {
		return f.saveErr
	}
	f.wanted = w
	return nil
}

// wifiCaptureServer serves f's card, approved unless told otherwise, and
// collects what is audited.
func wifiCaptureServer(t *testing.T, f *fakeWiFi, approved bool) (*Server, *[]app.AuditRecord) {
	t.Helper()
	s := ssoGateServer(t)
	return s, addWiFiCapture(t, s, f, approved)
}

func addWiFiCapture(t *testing.T, s *Server, f *fakeWiFi, approved bool) *[]app.AuditRecord {
	t.Helper()
	host, err := hostInterfaceNames()
	require.NoError(t, err)
	require.NotEmpty(t, host)
	f.card = host[0]

	s.interfaces = ifapproval.Own(filepath.Join(t.TempDir(), ifapproval.FileName))
	if approved {
		_, err = s.interfaces.Approve(t.Context(), f.card)
		require.NoError(t, err)
	}
	var audited []app.AuditRecord
	s.auditLog = func(ctx context.Context, rec app.AuditRecord) error {
		audited = append(audited, rec)
		return ctx.Err()
	}
	s.wifiCards = f
	ctl := wificapture.NewController(
		wificapture.New(&capturetest.QuietOpener{LinkType: layers.LinkTypeIEEE80211Radio}, visibility.New(), f),
		wificapture.Host{
			Store:     f,
			Allowed:   s.wifiCaptureProblem,
			Uplink:    func(string) (wificapture.Uplink, error) { return wificapture.UplinkNone, nil },
			WaysOut:   func(string) (wificapture.WaysOut, error) { return wificapture.WaysOut{}, nil },
			Ended:     s.auditWiFiCaptureEnded,
			GivenBack: func(string) {},
			Rest:      func(string) time.Duration { return 0 },
			Owed: func(string) string {
				if f.backErr != nil {
					return "sudo put it back"
				}
				return ""
			},
			PutBack: func(context.Context, string) error { return f.backErr },
		})
	s.background = &BackgroundComponents{WiFiCapture: ctl}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); _ = ctl.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	return &audited
}

func startBody(f *fakeWiFi) string { return `{"card":"` + f.card + `"}` }

// startWiFiCapture sends body as an administrator who has confirmed it.
func startWiFiCapture(t *testing.T, s *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	return serveAs(s, withStepUp(t, s, authedRequest(t, s, http.MethodPost, wifiCaptureStartPath, "admin", body)))
}

func readWiFiCapture(t *testing.T, w *httptest.ResponseRecorder) WiFiCaptureResponse {
	t.Helper()
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var got WiFiCaptureResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	return got
}

func TestWiFiCaptureStartsAndStops(t *testing.T) {
	f := &fakeWiFi{path: radio.PathElsewhere}
	s, audited := wifiCaptureServer(t, f, true)

	got := readWiFiCapture(t, serveAs(s, authedRequest(t, s, http.MethodGet, wifiCapturePath, "viewer", "")))
	require.Equal(t, WiFiCaptureResponse{
		Supported: true, State: "off", RestoreCommand: radio.RestoreCommand,
		Cards: []WiFiCaptureCard{{Name: f.card}},
	}, got)

	got = readWiFiCapture(t, startWiFiCapture(t, s, startBody(f)))
	require.Equal(t, "on", got.State)
	require.Equal(t, f.card, got.Card)

	got = readWiFiCapture(t, serveAs(s, authedRequest(t, s, http.MethodPost, wifiCaptureStopPath, "admin", "")))
	require.Equal(t, "off", got.State)

	require.Len(t, *audited, 2)
	started, stopped := (*audited)[0], (*audited)[1]
	require.Equal(t, "wifi.capture.started", started.Action)
	require.Equal(t, "admin", started.User)
	require.Equal(t, f.card, started.ResourceID)
	require.Equal(t, map[string]any{"state": "on", "disconnectedFrom": "office"}, started.After)
	require.Equal(t, "wifi.capture.stopped", stopped.Action)
	require.Equal(t, f.card, stopped.ResourceID)
}

// The connection may go with the card, and the change is still made and audited.
func TestWiFiCaptureOutlivesItsRequest(t *testing.T) {
	f := &fakeWiFi{path: radio.PathElsewhere}
	s, audited := wifiCaptureServer(t, f, true)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	req := withStepUp(t, s, authedRequest(t, s, http.MethodPost, wifiCaptureStartPath, "admin", startBody(f)))
	access, _ := s.sessions.AccessToken(req)
	claims, err := s.sessions.Authenticate(access)
	require.NoError(t, err)
	ctx = auth.WithSession(ctx, claims)
	w := httptest.NewRecorder()
	s.handleWiFiCaptureStart(w, req.WithContext(ctx))
	require.Equal(t, "on", readWiFiCapture(t, w).State)
	require.Len(t, *audited, 1)
}

func TestWiFiCaptureRefusals(t *testing.T) {
	for _, tt := range []struct {
		name       string
		wifi       fakeWiFi
		unapproved bool
		body       string
		listed     string // what the page is told before the operator tries
		code       apierr.Code
		message    string
		hint       string
	}{
		{
			name: "over the card itself", wifi: fakeWiFi{path: radio.PathCard, otherWayOut: true},
			listed: refusalOwnConnection, code: apierr.Precondition, message: "would cut that connection",
		},
		{
			name: "unknown path, no other way out", wifi: fakeWiFi{path: radio.PathUnknown},
			listed: refusalUnknownConnection, code: apierr.Precondition, message: "cannot tell",
		},
		{
			name: "not approved", wifi: fakeWiFi{path: radio.PathElsewhere}, unapproved: true,
			listed: refusalNotApproved, code: apierr.InterfaceNotApproved, message: "capture Wi-Fi frames",
		},
		{
			name: "no such card", wifi: fakeWiFi{path: radio.PathElsewhere}, body: `{"card":"seed-test-absent"}`,
			code: apierr.InterfaceNotFound,
		},
		{
			name: "someone else's seedmon0", wifi: fakeWiFi{path: radio.PathElsewhere, enableErr: radio.ErrNotOurs},
			code: apierr.Conflict, message: "called seedmon0",
		},
		{
			name: "another Seed captures", wifi: fakeWiFi{path: radio.PathElsewhere, enableErr: radio.ErrInUse},
			code: apierr.Conflict, message: "Another instance of Seed",
		},
		{
			name: "the host's only way out", wifi: fakeWiFi{path: radio.PathElsewhere, enableErr: radio.ErrOnlyWayOut},
			code: apierr.Precondition, message: "only way to its network",
		},
		{
			name: "on a network", wifi: fakeWiFi{path: radio.PathElsewhere, connected: true},
			listed: refusalConnected, code: apierr.Precondition, message: "not connected", hint: "second Wi-Fi adapter",
		},
		{
			name: "it joined a network just now", wifi: fakeWiFi{path: radio.PathElsewhere, enableErr: wificapture.ErrConnected},
			code: apierr.Precondition, message: "not connected", hint: "second Wi-Fi adapter",
		},
		{
			name: "released moments ago", wifi: fakeWiFi{path: radio.PathElsewhere, enableErr: wificapture.ErrReleased},
			code: apierr.Precondition, message: "released moments ago", hint: "half a minute",
		},
		{
			name: "nothing manages the card", wifi: fakeWiFi{path: radio.PathElsewhere, enableErr: radio.ErrUnmanaged},
			code: apierr.Precondition, message: "Nothing on the Seed host manages",
		},
		{
			name: "part of a bond", wifi: fakeWiFi{path: radio.PathElsewhere, enableErr: radio.ErrInGroup},
			code: apierr.Precondition, message: "part of a bond",
		},
		{
			name: "the link is down", wifi: fakeWiFi{path: radio.PathElsewhere, enableErr: radio.ErrDown},
			code: apierr.Precondition, message: "turned off", hint: "sudo ip link set dev ",
		},
		{
			name: "the radio is off", wifi: fakeWiFi{path: radio.PathElsewhere, enableErr: radio.ErrSwitchedOff},
			code: apierr.Precondition, message: "switched off",
		},
		{
			name: "the network service is slow", wifi: fakeWiFi{path: radio.PathElsewhere, enableErr: radio.ErrNoAnswer},
			code: apierr.Precondition, message: "did not answer",
		},
		{
			name: "too slow", wifi: fakeWiFi{path: radio.PathElsewhere, enableErr: wificapture.ErrTooSlow},
			code: apierr.Internal, message: "took too long",
		},
		{
			name: "the card does not do it", wifi: fakeWiFi{path: radio.PathElsewhere, enableErr: errors.New("no")},
			code: apierr.Internal, message: "could not capture",
		},
		{
			name: "it fails with the card taken", code: apierr.Internal, message: "could not capture",
			wifi: fakeWiFi{path: radio.PathElsewhere, enableErr: wificapture.ErrCutOff},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, audited := wifiCaptureServer(t, &tt.wifi, !tt.unapproved)
			got := readWiFiCapture(t, serveAs(s, authedRequest(t, s, http.MethodGet, wifiCapturePath, "admin", "")))
			require.Equal(t, tt.listed, got.Cards[0].Refusal)
			require.Equal(t, tt.listed != "", got.Cards[0].Network != "", "the network only of a card that is refused")

			body := tt.body
			if body == "" {
				body = startBody(&tt.wifi)
			}
			w := startWiFiCapture(t, s, body)
			var refused apierr.Body
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &refused))
			require.Equal(t, tt.code, refused.Code, w.Body.String())
			require.Contains(t, refused.Message, tt.message)
			require.NotEmpty(t, refused.Hint)
			require.Contains(t, refused.Hint, tt.hint)
			if tt.wifi.enableErr != nil {
				require.Len(t, *audited, 1)
				failed := (*audited)[0]
				require.Equal(t, "wifi.capture.start_failed", failed.Action)
				require.Equal(t, "admin", failed.User)
				require.Contains(t, failed.After, "error")
				_, cutOff := failed.After.(map[string]any)["disconnectedFrom"]
				require.Equal(t, errors.Is(tt.wifi.enableErr, wificapture.ErrCutOff), cutOff)
			} else {
				require.Empty(t, *audited)
			}
			require.Equal(t, wificapture.StateOff, s.wifiCapture().Status().State)
		})
	}
}

// With another way to the network, a request from this host itself may start it.
func TestWiFiCaptureStartsOnAnUnknownPathWithACable(t *testing.T) {
	f := &fakeWiFi{path: radio.PathUnknown, otherWayOut: true}
	s, _ := wifiCaptureServer(t, f, true)
	w := startWiFiCapture(t, s, startBody(f))
	require.Equal(t, "on", readWiFiCapture(t, w).State)
}

// What a header claims about the client says nothing about the connection.
func TestWiFiCaptureJudgesTheConnectionItself(t *testing.T) {
	f := &fakeWiFi{path: radio.PathElsewhere}
	s, _ := wifiCaptureServer(t, f, true)
	req := httptest.NewRequest(http.MethodGet, wifiCapturePath, nil)
	req.RemoteAddr = "192.0.2.7:4711"
	req.Header.Set("X-Forwarded-For", "203.0.113.9")
	local := &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 8443}
	req = req.WithContext(context.WithValue(req.Context(), http.LocalAddrContextKey, net.Addr(local)))
	s.handleWiFiCapture(httptest.NewRecorder(), req)
	require.Equal(t, "192.0.2.1", f.local.Unmap().String())
	require.Equal(t, "192.0.2.7", f.peer.String())
}

// A Stop that was not saved says so, and is audited as the stop it was.
func TestWiFiCaptureStopThatIsNotSaved(t *testing.T) {
	f := &fakeWiFi{path: radio.PathElsewhere}
	s, audited := wifiCaptureServer(t, f, true)
	readWiFiCapture(t, startWiFiCapture(t, s, startBody(f)))
	f.saveErr = errors.New("disk full")
	w := serveAs(s, authedRequest(t, s, http.MethodPost, wifiCaptureStopPath, "admin", ""))
	require.Equal(t, http.StatusInternalServerError, w.Code)
	require.Contains(t, w.Body.String(), "The capture has stopped")
	require.Contains(t, w.Body.String(), "the capture starts again")
	last := (*audited)[len(*audited)-1]
	require.Equal(t, "wifi.capture.stopped", last.Action)
	require.Contains(t, last.After.(map[string]any)["error"], "disk full")
}

// The body limit is the route's own, so the API's documentation names it.
func TestWiFiCaptureStartTakesASmallBody(t *testing.T) {
	f := &fakeWiFi{path: radio.PathElsewhere}
	s, _ := wifiCaptureServer(t, f, true)
	body := `{"card":"` + strings.Repeat("x", maxWiFiCaptureBodySize) + `"}`
	w := startWiFiCapture(t, s, body)
	require.Contains(t, w.Body.String(), "larger than the 4 KiB")
	require.Equal(t, wificapture.StateOff, s.wifiCapture().Status().State)
}

func TestWiFiCaptureNamesTheCommandForACardThatStaysOff(t *testing.T) {
	f := &fakeWiFi{path: radio.PathElsewhere, backErr: wificapture.ErrNotGivenBack}
	s, audited := wifiCaptureServer(t, f, true)
	readWiFiCapture(t, startWiFiCapture(t, s, startBody(f)))
	w := serveAs(s, authedRequest(t, s, http.MethodPost, wifiCaptureStopPath, "admin", ""))
	require.Contains(t, w.Body.String(), "sudo put it back")
	require.Equal(t, "wifi.capture.stop_failed", (*audited)[len(*audited)-1].Action)
	got := readWiFiCapture(t, serveAs(s, authedRequest(t, s, http.MethodGet, wifiCapturePath, "admin", "")))
	require.Equal(t, "not_given_back", got.Problem)
	require.Equal(t, "sudo put it back", got.RestoreCommand)
}

// Starting ends the host's Wi-Fi connection, so it takes the password. A refusal
// that has nothing to confirm comes first, and Stop, which gives the card back,
// asks for none.
func TestWiFiCaptureStartTakesThePassword(t *testing.T) {
	f := &fakeWiFi{path: radio.PathElsewhere}
	s, audited := wifiCaptureServer(t, f, true)
	send := func(path, body string) *httptest.ResponseRecorder {
		return serveAs(s, authedRequest(t, s, http.MethodPost, path, "admin", body))
	}
	w := send(wifiCaptureStartPath, startBody(f))
	require.True(t, isStepUpRefusal(t, w), w.Body.String())
	require.Equal(t, wificapture.StateOff, s.wifiCapture().Status().State)
	require.Empty(t, *audited)

	require.False(t, isStepUpRefusal(t, send(wifiCaptureStartPath, `{"card":"seed-test-absent"}`)))
	f.path = radio.PathCard
	require.False(t, isStepUpRefusal(t, send(wifiCaptureStartPath, startBody(f))))
	f.path = radio.PathElsewhere

	require.Equal(t, "on", readWiFiCapture(t, startWiFiCapture(t, s, startBody(f))).State)
	require.Equal(t, "off", readWiFiCapture(t, send(wifiCaptureStopPath, "")).State)
}

func TestWiFiCaptureNeedsAnOperator(t *testing.T) {
	f := &fakeWiFi{path: radio.PathElsewhere}
	s, _ := wifiCaptureServer(t, f, true)
	for _, path := range []string{wifiCaptureStartPath, wifiCaptureStopPath} {
		w := serveAs(s, authedRequest(t, s, http.MethodPost, path, "viewer", startBody(f)))
		require.Equal(t, http.StatusForbidden, w.Code, path)
	}
	require.Equal(t, wificapture.StateOff, s.wifiCapture().Status().State)
}

func TestWiFiCaptureWhereSeedCannot(t *testing.T) {
	s := ssoGateServer(t)
	s.background = nil
	got := readWiFiCapture(t, serveAs(s, authedRequest(t, s, http.MethodGet, wifiCapturePath, "admin", "")))
	require.False(t, got.Supported)
	require.NotNil(t, got.Cards)
	for _, path := range []string{wifiCaptureStartPath, wifiCaptureStopPath} {
		w := serveAs(s, authedRequest(t, s, http.MethodPost, path, "admin", `{"card":"wlan0"}`))
		require.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	}
}

// A card that is off its network, as every one is while it captures, has none.
func TestACardOffItsNetworkHasNoNetwork(t *testing.T) {
	require.Empty(t, hostWiFiCards{radio.New()}.Network("seed-test-absent"))
}

// TestWiFiCaptureChecksTheCallerAgain: a caller whose access goes while the
// body is still coming neither takes the card nor gives it back.
func TestWiFiCaptureChecksTheCallerAgain(t *testing.T) {
	for _, change := range accessChanges() {
		t.Run(change.name, func(t *testing.T) {
			s, db := heldServer(t)
			f := &fakeWiFi{path: radio.PathElsewhere}
			audited := addWiFiCapture(t, s, f, true)
			start := withStepUp(t, s, newBrowsers(s).request(t, http.MethodPost, wifiCaptureStartPath, "admin", ""))
			stop := newBrowsers(s).request(t, http.MethodPost, wifiCaptureStopPath, "admin", "")

			send := func(req *http.Request, body string, before func()) int {
				hold(req, body, before)
				return serveRouted(s, req).Code
			}
			require.Equal(t, change.want, send(start, startBody(f), func() { require.NoError(t, change.make(t, db)) }))
			require.Equal(t, wificapture.StateOff, s.wifiCapture().Status().State)

			require.NoError(t, s.wifiCapture().Start(t.Context(), f.card))
			require.Equal(t, change.want, send(stop, "{}", nil))
			require.Equal(t, wificapture.StateOn, s.wifiCapture().Status().State)
			require.Empty(t, *audited)
		})
	}
}
