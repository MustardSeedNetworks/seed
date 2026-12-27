package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	wificapture "github.com/MustardSeedNetworks/seed/internal/wifi/capture"
	"github.com/MustardSeedNetworks/seed/internal/wifi/radio"
	"github.com/MustardSeedNetworks/seed/internal/wifi/visibility"
)

// settingKeyWiFiCapture holds the Wi-Fi capture the operator turned on.
const settingKeyWiFiCapture = "wifi.capture"

// NewWiFiCapture builds the monitor-mode capture with cards that feeds sink. What the
// operator turned on is kept in p; allowed reports why Seed may not capture on a
// card, if it may not, and ended records one that went off by itself.
func NewWiFiCapture(
	cards radio.Radio, sink *visibility.Service, p *Persistence, allowed func(card string) wificapture.Problem,
	ended func(ctx context.Context, card string, why wificapture.Problem),
) *wificapture.Controller {
	return wificapture.NewController(
		wificapture.New(wificapture.DefaultOpener(), sink, cards),
		wificapture.Host{
			Store:     wifiCaptureStore{db: p.handle},
			Allowed:   allowed,
			Uplink:    radio.Uplink,
			WaysOut:   radio.WaysOut,
			Owed:      cards.Owed,
			GivenBack: cards.GivenBack,
			Rest:      cards.Rest,
			PutBack:   cards.PutBack,
			Ended:     ended,
		})
}

type wifiCaptureStore struct{ db func() *database.DB }

var errNoDatabase = errors.New("no database")

// Load answers a value that cannot be parsed as no capture: nothing would ever
// mend it, and the next Start replaces it.
func (s wifiCaptureStore) Load(ctx context.Context) (wificapture.Wanted, error) {
	db := s.db()
	if db == nil {
		return wificapture.Wanted{}, errNoDatabase
	}
	stored, err := db.Settings().GetValue(ctx, settingKeyWiFiCapture)
	if err != nil || stored == "" {
		return wificapture.Wanted{}, err
	}
	var w wificapture.Wanted
	if err = json.Unmarshal([]byte(stored), &w); err != nil {
		logging.GetLogger().WarnContext(ctx, "the stored Wi-Fi capture is damaged; the capture stays off", "error", err)
		return wificapture.Wanted{}, nil
	}
	return w, nil
}

func (s wifiCaptureStore) Save(ctx context.Context, w wificapture.Wanted) error {
	value, err := json.Marshal(w)
	if err != nil {
		return fmt.Errorf("store the Wi-Fi capture: %w", err)
	}
	db := s.db()
	if db == nil {
		return errNoDatabase
	}
	return db.Settings().Set(ctx, settingKeyWiFiCapture, string(value))
}
