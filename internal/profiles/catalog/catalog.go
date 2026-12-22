// Package catalog holds the profiles application (use-case) layer (ADR-0020).
// It owns the CRUD, active-profile resolution, duplicate, and import/export
// orchestration that previously lived in the api.Server profile handlers,
// behind a narrow consumer-defined ProfileRepository/ActiveProfileStore ports — so handlers depend on a
// use-case instead of reaching into the database repositories. Handlers keep
// transport concerns (decode/encode, localized error mapping), license
// feature-gating, and the config-apply/SSE side effects.
package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Sentinel errors. The use-case returns these so handlers can map each to the
// exact HTTP status + localized message the pre-strangle code used, without the
// app layer importing the database or i18n packages.
var (
	ErrNotFound      = errors.New("profile not found")
	ErrNameExists    = errors.New("profile name already exists")
	ErrNameRequired  = errors.New("profile name is required")
	ErrIDRequired    = errors.New("profile id is required")
	ErrDeleteDefault = errors.New("cannot delete the default profile")
	ErrDeleteActive  = errors.New("cannot delete the active profile")
	// ErrConflict is an optimistic-concurrency conflict: the caller's If-Match
	// ETag no longer matches the stored profile (a concurrent writer won).
	ErrConflict = errors.New("profile was modified by another writer")

	// ErrActiveLookup and the ErrNoActiveOrDefault/ErrDefaultLookup/
	// ErrActiveNotFound cases below each map to a distinct active-profile
	// handler message, preserving the pre-strangle responses.
	ErrActiveLookup      = errors.New("failed to read the active profile id")
	ErrNoActiveOrDefault = errors.New("no active or default profile")
	ErrDefaultLookup     = errors.New("failed to read the default profile")
	ErrActiveNotFound    = errors.New("active profile missing and no default")

	// ErrConfigApply wraps a fatal failure to persist the running config after an
	// activated profile's settings were applied. The transport layer maps it to a
	// 500 "failed to save" — the active-id is already set, only the save failed.
	ErrConfigApply = errors.New("failed to persist config after profile activation")
)

// Profile is the use-case profile model. The adapter maps it to/from
// database.Profile so the app layer stays free of persistence types.
type Profile struct {
	ID          string
	Name        string
	Description string
	ConfigJSON  string
	IsDefault   bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
	// RowVersion is the optimistic-concurrency token surfaced as the ETag. It is
	// opaque to the use-case (the ifMatch string is passed through to the ProfileRepository).
	RowVersion int64
}

// NewProfile is the input for Create.
type NewProfile struct {
	Name        string
	Description string
	ConfigJSON  string
	IsDefault   bool
}

// ProfileUpdate is the input for Update. Name "" keeps the existing name. Each
// key in Config replaces that key of the stored config, null removes it, and a
// key that is left out is kept. Description and IsDefault are always applied.
type ProfileUpdate struct {
	Name        string
	Description string
	Config      map[string]json.RawMessage
	IsDefault   bool
}

// ImportItem is one entry in an Import request.
type ImportItem struct {
	Name        string
	Description string
	ConfigJSON  string
}

// ImportResult tallies an Import run.
type ImportResult struct {
	Created int
	Updated int
	Skipped int
	Errors  []string
}

// ProfileRepository is the profile-record persistence surface the use-case
// needs, defined at the consumer (ADR-0016). The adapter satisfies it over the
// database Profiles repository, mapping its ErrProfileNotFound/
// ErrProfileNameExists to ErrNotFound/ErrNameExists.
type ProfileRepository interface {
	// Available reports whether the backing persistence is wired. A false result
	// means the profiles subsystem cannot serve any request (the 503 path).
	Available() bool
	List(ctx context.Context) ([]Profile, error)
	Get(ctx context.Context, id string) (Profile, error)
	// GetByName returns ok=false (and a nil error) when no profile has the name.
	GetByName(ctx context.Context, name string) (Profile, bool, error)
	GetDefault(ctx context.Context) (Profile, error)
	Create(ctx context.Context, p Profile) error
	// Update writes p. An empty ifMatch is unconditional; a non-empty ifMatch
	// makes the write optimistic-concurrency-checked against that version
	// (ETag), returning ErrConflict on mismatch.
	Update(ctx context.Context, p Profile, ifMatch string) error
	Delete(ctx context.Context, id string) error
	Count(ctx context.Context) (int, error)
}

// ActiveProfileStore is the active-profile-pointer persistence surface. It is
// segregated from ProfileRepository because the adapter backs it with a
// different repository (Settings, not Profiles) — the two seams are not
// substitutable for each other, only for a caller that genuinely needs both.
type ActiveProfileStore interface {
	ActiveID(ctx context.Context) (string, error)
	SetActiveID(ctx context.Context, id string) error
}

// LiveConfig applies an activated profile's saved settings to the running config
// and persists them. A nil-backed applier is a no-op (no live config wired, e.g.
// tests). Apply returns ErrConfigApply only for a fatal persistence failure; a
// profile whose JSON cannot be parsed is logged and skipped by the adapter
// (best-effort), so a malformed saved config never fails activation.
type LiveConfig interface {
	Apply(ctx context.Context, profileJSON string) error
}

// AcceptConfig returns the settings document to store for one a caller sent,
// given the one already stored ("" for a new profile).
type AcceptConfig func(document, stored string) (string, error)

// Service is the profiles use-case.
type Service struct {
	records ProfileRepository
	active  ActiveProfileStore
	live    LiveConfig
	accept  AcceptConfig
}

// NewService builds the use-case over its ProfileRepository + ActiveProfileStore
// ports and an optional LiveConfig applier (nil = activation does not touch the
// running config). records and active are typically backed by the same adapter
// (see internal/app.profilesStore), but are accepted as separate segregated
// interfaces so a consumer that only needs one seam is not forced onto the other.
func NewService(
	records ProfileRepository, active ActiveProfileStore, live LiveConfig, accept AcceptConfig,
) *Service {
	return &Service{records: records, active: active, live: live, accept: accept}
}

// Available reports whether the profiles subsystem can serve requests.
func (s *Service) Available() bool {
	return s.records.Available()
}

// List returns all profiles.
func (s *Service) List(ctx context.Context) ([]Profile, error) {
	return s.records.List(ctx)
}

// Count returns the number of stored profiles (used by the multi_client gate).
func (s *Service) Count(ctx context.Context) (int, error) {
	return s.records.Count(ctx)
}

// Get returns a profile by id (ErrNotFound when absent).
func (s *Service) Get(ctx context.Context, id string) (Profile, error) {
	return s.records.Get(ctx, id)
}

// Create validates and stores a new profile, returning the created record.
func (s *Service) Create(ctx context.Context, in NewProfile) (Profile, error) {
	if in.Name == "" {
		return Profile{}, ErrNameRequired
	}
	configJSON, err := s.accept(in.ConfigJSON, "")
	if err != nil {
		return Profile{}, fmt.Errorf("%w: %w", ErrConfigUnreadable, err)
	}
	p := Profile{
		ID:          uuid.New().String(),
		Name:        in.Name,
		Description: in.Description,
		ConfigJSON:  configJSON,
		IsDefault:   in.IsDefault,
	}
	if err = s.records.Create(ctx, p); err != nil {
		return Profile{}, err
	}
	// What is stored can hold less than what was sent.
	return s.records.Get(ctx, p.ID)
}

// Update applies a partial update to an existing profile. When ifMatch is
// non-empty the write is optimistic-concurrency-checked against that ETag
// (ErrConflict on mismatch); an empty ifMatch applies the update to whatever is
// stored. The returned profile carries the fresh version (the new ETag).
func (s *Service) Update(ctx context.Context, id string, u ProfileUpdate, ifMatch string) (Profile, error) {
	return s.save(ctx, id, ifMatch, func(p *Profile) error {
		if u.Name != "" {
			p.Name = u.Name
		}
		p.Description = u.Description
		p.IsDefault = u.IsDefault
		var err error
		p.ConfigJSON, err = overlay(p.ConfigJSON, u.Config)
		return err
	})
}

// Delete removes a profile, refusing to delete the default or active profile.
func (s *Service) Delete(ctx context.Context, id string) error {
	p, err := s.records.Get(ctx, id)
	if err != nil {
		return err
	}
	if p.IsDefault {
		return ErrDeleteDefault
	}
	// A failed active-id read must not block deletion (best-effort, as before).
	if activeID, activeErr := s.active.ActiveID(ctx); activeErr == nil && activeID == id {
		return ErrDeleteActive
	}
	return s.records.Delete(ctx, id)
}

// ActiveProfile resolves the active profile, falling back to the default and
// self-healing a stale active-id pointer, mirroring the pre-strangle handler.
func (s *Service) ActiveProfile(ctx context.Context) (Profile, error) {
	activeID, err := s.active.ActiveID(ctx)
	if err != nil {
		return Profile{}, ErrActiveLookup
	}

	if activeID == "" {
		def, defErr := s.records.GetDefault(ctx)
		if defErr != nil {
			if errors.Is(defErr, ErrNotFound) {
				return Profile{}, ErrNoActiveOrDefault
			}
			return Profile{}, ErrDefaultLookup
		}
		return def, nil
	}

	p, err := s.records.Get(ctx, activeID)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			return Profile{}, err
		}
		// Active profile was deleted — fall back to default and repoint.
		def, defErr := s.records.GetDefault(ctx)
		if defErr != nil {
			return Profile{}, ErrActiveNotFound
		}
		_ = s.active.SetActiveID(ctx, def.ID)
		return def, nil
	}
	return p, nil
}

// SetActiveProfile verifies the target exists, persists it as active, and
// returns it (the handler then applies its config and broadcasts the change).
func (s *Service) SetActiveProfile(ctx context.Context, id string) (Profile, error) {
	if id == "" {
		return Profile{}, ErrIDRequired
	}
	p, err := s.records.Get(ctx, id)
	if err != nil {
		return Profile{}, err
	}
	if setErr := s.active.SetActiveID(ctx, id); setErr != nil {
		return Profile{}, setErr
	}

	// Activating a profile applies its saved settings to the running config. The
	// applier is best-effort on a malformed saved config (logged and skipped) and
	// returns ErrConfigApply only when the post-apply persist fails — in which case
	// the profile is already active but the config save did not land.
	if p.ConfigJSON != "" && s.live != nil {
		if applyErr := s.live.Apply(ctx, p.ConfigJSON); applyErr != nil {
			return p, applyErr
		}
	}
	return p, nil
}

// Duplicate copies a source profile under a new name (defaulting to
// "<name> (Copy)"), retrying once with a timestamped name on a name collision.
func (s *Service) Duplicate(ctx context.Context, sourceID, requestedName string) (Profile, error) {
	source, err := s.records.Get(ctx, sourceID)
	if err != nil {
		return Profile{}, err
	}

	name := requestedName
	if name == "" {
		name = source.Name + " (Copy)"
	}
	dup := Profile{
		ID:          uuid.New().String(),
		Name:        name,
		Description: source.Description,
		ConfigJSON:  source.ConfigJSON,
		IsDefault:   false, // duplicates are never default
	}

	err = s.records.Create(ctx, dup)
	if err == nil {
		return dup, nil
	}
	if !errors.Is(err, ErrNameExists) {
		return Profile{}, err
	}
	// Retry with a timestamp suffix.
	dup.Name = fmt.Sprintf("%s (%s)", source.Name, time.Now().Format("2006-01-02 15:04"))
	if retryErr := s.records.Create(ctx, dup); retryErr != nil {
		return Profile{}, ErrNameExists
	}
	return dup, nil
}

// Import creates or (when overwrite is set) updates each profile, never marking
// imports as default. It collects per-item errors rather than failing the batch.
func (s *Service) Import(ctx context.Context, items []ImportItem, overwrite bool) ImportResult {
	result := ImportResult{Errors: make([]string, 0)}

	for i, item := range items {
		if item.Name == "" {
			result.Errors = append(result.Errors, fmt.Sprintf("Profile %d: name is required", i+1))
			result.Skipped++
			continue
		}

		// Matches the pre-strangle handler, which ignored a GetByName error and
		// branched only on presence.
		existing, found, _ := s.records.GetByName(ctx, item.Name)
		if found {
			s.importExisting(ctx, existing, item, overwrite, &result)
			continue
		}

		if err := s.importNew(ctx, item); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("Profile '%s': failed to create - %v", item.Name, err))
			result.Skipped++
			continue
		}
		result.Created++
	}

	return result
}

func (s *Service) importNew(ctx context.Context, item ImportItem) error {
	configJSON, err := s.accept(item.ConfigJSON, "")
	if err != nil {
		return err
	}
	return s.records.Create(ctx, Profile{
		ID:          uuid.New().String(),
		Name:        item.Name,
		Description: item.Description,
		ConfigJSON:  configJSON,
	})
}

func (s *Service) importExisting(
	ctx context.Context,
	existing Profile,
	item ImportItem,
	overwrite bool,
	result *ImportResult,
) {
	if !overwrite {
		result.Errors = append(
			result.Errors,
			fmt.Sprintf("Profile '%s': already exists (use overwrite=true to update)", item.Name),
		)
		result.Skipped++
		return
	}

	existing.Description = item.Description
	configJSON, err := s.accept(item.ConfigJSON, existing.ConfigJSON)
	if err == nil {
		existing.ConfigJSON = configJSON
		err = s.records.Update(ctx, existing, "")
	}
	if err != nil {
		result.Errors = append(result.Errors, fmt.Sprintf("Profile '%s': failed to update - %v", item.Name, err))
		result.Skipped++
		return
	}
	result.Updated++
}
