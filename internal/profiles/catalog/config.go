package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
)

// ErrConfigUnreadable reports a profile config, stored or sent, that is not the
// JSON object it should be.
var ErrConfigUnreadable = errors.New("the profile config cannot be read")

// saveAttempts bounds how often a save starts over after another writer got in
// between its read and its write.
const saveAttempts = 10

// UpdateSettings saves sections to the settings block of a profile's config. A
// section that is given replaces the stored one, null removes it, and one that
// is not given is kept, as is the rest of the profile. ifMatch is as in Update.
func (s *Service) UpdateSettings(
	ctx context.Context, id string, sections map[string]json.RawMessage, ifMatch string,
) (Profile, error) {
	return s.save(ctx, id, ifMatch, func(p *Profile) error {
		config, err := decodeObject(p.ConfigJSON)
		if err != nil {
			return err
		}
		settings, err := overlay(string(config["settings"]), sections)
		if err != nil {
			return fmt.Errorf("settings: %w", err)
		}
		p.ConfigJSON, err = overlay(p.ConfigJSON, map[string]json.RawMessage{
			"settings": json.RawMessage(settings),
		})
		return err
	})
}

// save reads a profile, changes it and writes it back. With an empty ifMatch it
// starts over when another writer got in between, so neither write is lost.
// Otherwise a profile that has changed since is ErrConflict.
func (s *Service) save(
	ctx context.Context, id, ifMatch string, change func(*Profile) error,
) (Profile, error) {
	var err error
	for range saveAttempts {
		var p Profile
		if p, err = s.records.Get(ctx, id); err != nil {
			return Profile{}, err
		}
		stored := p.ConfigJSON
		if err = change(&p); err != nil {
			return Profile{}, err
		}
		if p.ConfigJSON, err = s.accept(p.ConfigJSON, stored); err != nil {
			return Profile{}, fmt.Errorf("%w: %w", ErrConfigUnreadable, err)
		}
		version := ifMatch
		if version == "" {
			version = strconv.FormatInt(p.RowVersion, 10)
		}
		if err = s.records.Update(ctx, p, version); err == nil {
			// Re-read so the caller gets the persisted version for the next ETag.
			if current, getErr := s.records.Get(ctx, id); getErr == nil {
				return current, nil
			}
			return p, nil
		}
		if ifMatch != "" || !errors.Is(err, ErrConflict) {
			break
		}
	}
	return Profile{}, err
}

// overlay puts each given key in place of the one in a stored JSON object, and
// removes those given as null.
func overlay(stored string, given map[string]json.RawMessage) (string, error) {
	merged, err := decodeObject(stored)
	if err != nil {
		return "", err
	}
	for key, value := range given {
		if string(value) == "null" {
			delete(merged, key)
			continue
		}
		merged[key] = value
	}
	data, err := json.Marshal(merged)
	if err != nil {
		return "", fmt.Errorf("encode profile config: %w", err)
	}
	return string(data), nil
}

// decodeObject reads a JSON object. Nothing and null are an empty one.
func decodeObject(text string) (map[string]json.RawMessage, error) {
	var object map[string]json.RawMessage
	if text != "" {
		if err := json.Unmarshal([]byte(text), &object); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrConfigUnreadable, err)
		}
	}
	if object == nil {
		object = map[string]json.RawMessage{}
	}
	return object, nil
}
