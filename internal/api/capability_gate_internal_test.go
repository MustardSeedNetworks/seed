package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/capabilities"
)

// #750's point is that the three refusals must not be confused: 403 means you
// may not, a licence refusal names the tier and its upgrade command, and a platform gap says this operating
// system cannot and no amount of privilege or money changes that here. An
// operator sent to the wrong remedy loses an afternoon.
func TestRequirePlatformRefusesWithNotImplemented(t *testing.T) {
	t.Parallel()

	// Chosen because no platform in the matrix supports it, so this asserts the
	// same thing on every OS the suite runs on.
	unsupported := capabilities.Capability("a_capability_no_platform_has")
	if capabilities.Supported(unsupported) {
		t.Fatal("the fixture capability is supported somewhere; pick another")
	}

	server := &Server{}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/telemetry/cable", nil)

	if server.requirePlatform(recorder, request, unsupported) {
		t.Error("requirePlatform allowed a capability no platform supports")
	}
	// A platform gap is a precondition the operator can act on (run Seed
	// where the feature works), not a role or licence refusal.
	var body apierr.Body
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != http.StatusUnprocessableEntity || body.Code != apierr.Precondition || body.Hint == "" {
		t.Errorf("refusal = %d %+v, want 422 precondition with a hint", recorder.Code, body)
	}
}

// A supported capability must pass straight through and write nothing, or every
// gated handler would emit two responses.
func TestRequirePlatformAllowsASupportedCapability(t *testing.T) {
	t.Parallel()

	// Interface listing is Full on all three platforms.
	if !capabilities.Supported(capabilities.InterfaceListing) {
		t.Skip("interface listing is unsupported here; nothing to assert")
	}

	server := &Server{}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/interfaces", nil)

	if !server.requirePlatform(recorder, request, capabilities.InterfaceListing) {
		t.Error("requirePlatform refused a fully supported capability")
	}
	if recorder.Body.Len() != 0 {
		t.Errorf("requirePlatform wrote a body when allowing: %s", recorder.Body.String())
	}
}
