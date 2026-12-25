package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/capabilities"
)

// A request without a protocol traces with ICMP. Only where nothing else works:
// elsewhere this process may not be allowed to.
func TestTraceWithoutAProtocolUsesICMP(t *testing.T) {
	if capabilities.Supported(capabilities.TracerouteTCPUDP) {
		t.Skip("this system also has TCP and UDP")
	}
	s := &Server{}
	for body, handler := range map[string]http.HandlerFunc{
		`{"target":"127.0.0.1"}`:                                    s.handleTraceroute,
		`{"source":"self","destination":"127.0.0.1","method":"l3"}`: s.handlePath,
	} {
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"protocol":"icmp"`) {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
}

// A protocol that this system cannot trace with is refused with the reason, not
// answered with a wrong path.
func TestTCPAndUDPTracesAreRefusedWhereTheyCannotWork(t *testing.T) {
	if capabilities.Supported(capabilities.TracerouteTCPUDP) {
		t.Skip("this system can")
	}
	s := &Server{}
	for _, protocol := range []string{"tcp", "udp"} {
		for name, handler := range map[string]http.HandlerFunc{
			`{"target":"127.0.0.1","protocol":"` + protocol + `"}`:                      s.handleTraceroute,
			`{"source":"self","destination":"127.0.0.1","protocol":"` + protocol + `"}`: s.handlePath,
		} {
			w := httptest.NewRecorder()
			handler(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(name)))
			if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "which router answered") {
				t.Errorf("%s: %d %s", name, w.Code, w.Body)
			}
		}
	}
}
