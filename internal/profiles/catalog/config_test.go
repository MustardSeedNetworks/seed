package catalog_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/profiles/catalog"
)

func section(name, value string) map[string]json.RawMessage {
	return map[string]json.RawMessage{name: json.RawMessage(value)}
}

func TestUpdateSettings(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, stored string
		sections     map[string]json.RawMessage
		want         string
		wantErr      error
	}{
		{"into an empty profile", ``, section("a", `1`), `{"settings":{"a":1}}`, nil},
		{"into null", `null`, section("a", `1`), `{"settings":{"a":1}}`, nil},
		{"into null settings", `{"settings":null}`, section("a", `1`), `{"settings":{"a":1}}`, nil},
		{
			"beside another", `{"dns":{},"settings":{"a":1}}`, section("b", `2`),
			`{"dns":{},"settings":{"a":1,"b":2}}`, nil,
		},
		{
			"in place of the stored one", `{"settings":{"a":{"x":1}}}`, section("a", `{"y":1}`),
			`{"settings":{"a":{"y":1}}}`, nil,
		},
		{"null clears", `{"settings":{"a":1,"b":2}}`, section("a", `null`), `{"settings":{"b":2}}`, nil},
		{"nothing sent", `{"settings":{"a":1}}`, nil, `{"settings":{"a":1}}`, nil},
		{"unreadable config", `{"settings"`, section("a", `1`), `{"settings"`, catalog.ErrConfigUnreadable},
		{"unreadable settings", `{"settings":[]}`, section("a", `1`), `{"settings":[]}`, catalog.ErrConfigUnreadable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := newFakeStore()
			store.byID["p"] = catalog.Profile{Description: "kept", IsDefault: true}
			store.put("p", tt.stored)
			_, err := catalog.NewService(store, store, nil, asSent).UpdateSettings(ctx(), "p", tt.sections, "")
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("UpdateSettings = %v, want %v", err, tt.wantErr)
			}
			got := store.byID["p"]
			if got.ConfigJSON != tt.want || got.Description != "kept" || !got.IsDefault {
				t.Errorf("stored %+v, want config %s and the rest unchanged", got, tt.want)
			}
		})
	}
}

func TestUpdateSettingsKeepsAnotherWritersSection(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	store.put("p", `{"settings":{}}`)
	store.beforeWrite = func() {
		store.beforeWrite = nil
		store.put("p", `{"settings":{"theirs":1}}`)
	}
	service := catalog.NewService(store, store, nil, asSent)
	if _, err := service.UpdateSettings(ctx(), "p", section("ours", `2`), ""); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	if got, want := store.byID["p"].ConfigJSON, `{"settings":{"ours":2,"theirs":1}}`; got != want {
		t.Errorf("config = %s, want %s", got, want)
	}

	// A caller that says what it read is told instead.
	if _, err := service.UpdateSettings(ctx(), "p", section("ours", `3`), "1"); !errors.Is(err, catalog.ErrConflict) {
		t.Errorf("a stale If-Match = %v, want ErrConflict", err)
	}
}
