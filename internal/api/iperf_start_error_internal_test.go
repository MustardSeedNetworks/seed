package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/iperf"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
)

func TestIperfStartErrNamesWhoHoldsThePort(t *testing.T) {
	t.Parallel()
	held := fmt.Errorf("start: %w", &iperf.PortHeldError{Port: 5201, Program: "iperf3", PID: 4711})
	for language, want := range map[string]string{
		"en": "iperf3 (process 4711) already listens on port 5201, so the iperf3 server did not start.",
		"es": "iperf3 (proceso 4711) ya escucha en el puerto 5201, así que el servidor iperf3 no se inició.",
	} {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/iperf/server", http.NoBody)
		r.Header.Set("Accept-Language", language)
		var got *apierr.Error
		i18n.Middleware()(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			got = iperfStartErr(r, held)
		})).ServeHTTP(httptest.NewRecorder(), r)
		assert.Equal(t, apierr.Conflict, got.Code)
		assert.Equal(t, want, got.Message)
		assert.NotEmpty(t, got.Hint)
	}
}
