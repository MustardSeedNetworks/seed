package app

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	wificapture "github.com/MustardSeedNetworks/seed/internal/wifi/capture"
)

func TestWiFiCaptureStore(t *testing.T) {
	db := dbtest.Open(t)
	store := wifiCaptureStore{db: func() *database.DB { return db }}

	got, err := store.Load(t.Context())
	require.NoError(t, err)
	require.Equal(t, wificapture.Wanted{}, got, "nothing stored")

	failed := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	want := wificapture.Wanted{Card: "wlan0", Failures: []time.Time{failed}}
	require.NoError(t, store.Save(t.Context(), want))
	got, err = store.Load(t.Context())
	require.NoError(t, err)
	require.Equal(t, want, got)

	want = wificapture.Wanted{Ended: wificapture.Ended{Card: "wlan0", Problem: wificapture.ProblemRemoved}}
	require.NoError(t, store.Save(t.Context(), want))
	got, err = store.Load(t.Context())
	require.NoError(t, err)
	require.Equal(t, want, got)

	require.NoError(t, db.Settings().Set(t.Context(), settingKeyWiFiCapture, `{"card":`))
	got, err = store.Load(t.Context())
	require.NoError(t, err, "a damaged value would be damaged on every try")
	require.Empty(t, got.Card)
}

func TestWiFiCaptureStoreWithoutADatabase(t *testing.T) {
	store := wifiCaptureStore{db: func() *database.DB { return nil }}
	_, err := store.Load(t.Context())
	require.ErrorIs(t, err, errNoDatabase)
	require.ErrorIs(t, store.Save(t.Context(), wificapture.Wanted{}), errNoDatabase)
}
