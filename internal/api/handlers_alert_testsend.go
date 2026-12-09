package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	alertdelivery "github.com/MustardSeedNetworks/seed/internal/alerts/delivery"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// AlertTestSendRequest names the saved receiver to test.
type AlertTestSendRequest struct {
	Channel alerts.Channel `json:"channel" jsonschema:"enum=email,enum=syslog,enum=trap,enum=webhook"`
}

// AlertTestSendResponse reports that the receiver accepted the test alert.
type AlertTestSendResponse struct {
	Channel alerts.Channel `json:"channel" jsonschema:"enum=email,enum=syslog,enum=trap,enum=webhook"`
	Sent    bool           `json:"sent"`
}

// handleAlertTestSend serves POST /api/v1/settings/alerts/test (#2997): send a
// synthetic alert on one channel now, through the receiver that is saved, and
// answer with what the receiver said. A relay that refuses AUTH or a webhook
// that answers 401 is found here, by the operator who just configured it,
// rather than by the first real alert that silently never arrives.
//
// It tests the saved receiver, never one named in the request: the route
// would otherwise make the daemon connect wherever a caller asks.
func (s *Server) handleAlertTestSend(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := logging.FromContext(ctx)

	var req AlertTestSendRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, r, apierr.Wrap(err, apierr.InvalidInput, "The request body is not valid JSON for a test alert.",
			"Send `{\"channel\": \"email\"}` with `email`, `syslog`, `trap` or `webhook` as the channel."))
		return
	}
	// Resolve to the package constant so nothing the caller sent reaches the
	// log or the receiver lookup (CodeQL go/log-injection cannot see a guard).
	var channel alerts.Channel
	switch req.Channel {
	case alerts.ChannelEmail:
		channel = alerts.ChannelEmail
	case alerts.ChannelSyslog:
		channel = alerts.ChannelSyslog
	case alerts.ChannelTrap:
		channel = alerts.ChannelTrap
	case alerts.ChannelWebhook:
		channel = alerts.ChannelWebhook
	default:
		writeErr(w, r, apierr.Invalid("channel", "The alert channel is not one seed delivers through.",
			"Use `email`, `syslog`, `trap` or `webhook`."))
		return
	}
	if s.alertDelivery == nil {
		writeErr(w, r, apierr.New(apierr.Unavailable, "Alert delivery is not running, so no test alert can be sent.",
			"The service log from startup names why; fix it, then restart the service."))
		return
	}

	err := s.alertDelivery.SendTest(ctx, channel)
	switch {
	case err == nil:
		apierr.WriteJSON(w, r, logger, http.StatusOK, AlertTestSendResponse{Channel: channel, Sent: true})
	case errors.Is(err, alertdelivery.ErrNotConfigured):
		writeErr(
			w,
			r,
			apierr.New(apierr.Precondition, "The "+string(channel)+" channel has no receiver configured, so no test alert was sent.",
				"Configure a receiver for the channel under `Settings > Alerts`, then send the test again.").
				WithCause(err),
		)
	default:
		writeErr(
			w,
			r,
			apierr.Wrap(
				err,
				apierr.Unreachable,
				"The test alert could not be delivered through the "+string(channel)+" channel.",
				"The receiver's answer: "+err.Error()+". Check its address and credentials under `Settings > Alerts`, then send the test again.",
			),
		)
	}
}
