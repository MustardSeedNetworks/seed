package discoveryanomaly

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

// EvidenceClassedBy is the evidence key naming who gave the device the
// class that raised it.
const EvidenceClassedBy = "classedBy"

// goneAfter is how long a classed device goes unheard before its anomaly
// clears. It matches the 24 hours discovery keeps an unheard device listed. A
// shorter wait would clear and raise again for a device one sweep missed.
const goneAfter = 24 * time.Hour

// ErrInvalidClass is an authorization class that does not exist.
var ErrInvalidClass = errors.New("invalid authorization class")

// ErrInvalidMAC is a hardware address that does not parse.
var ErrInvalidMAC = errors.New("invalid hardware address")

var errNilAuthorizationStore = errors.New("discoveryanomaly: nil authorization store")

// AuthorizationStore keeps the class an operator gave each hardware address.
type AuthorizationStore interface {
	List(ctx context.Context) ([]discovery.DeviceAuthorization, error)
	// Set stores a, or removes the stored class for AuthorizationUnknown, and
	// returns the class it replaces.
	Set(ctx context.Context, a discovery.DeviceAuthorization) (discovery.AuthorizationClass, error)
}

// Authorizations holds the operator's classes and raises an anomaly for each
// unauthorized or flagged device discovery hears. Unknown, authorized and
// neighbor devices raise nothing.
type Authorizations struct {
	coord  *anomaly.Coordinator
	store  AuthorizationStore
	device func(mac string) *discovery.DiscoveredDevice
	logger *slog.Logger

	// mu makes reading the classes and acting on them one step, so a sweep
	// that began before an operator's change cannot reopen what it cleared.
	mu sync.Mutex
}

// NewAuthorizations builds the service over the server-owned Coordinator.
// device looks up what discovery holds for a hardware address, nil when it
// has not heard it.
func NewAuthorizations(
	coord *anomaly.Coordinator, store AuthorizationStore,
	device func(mac string) *discovery.DiscoveredDevice, logger *slog.Logger,
) (*Authorizations, error) {
	if coord == nil {
		return nil, errNilCoordinator
	}
	if store == nil {
		return nil, errNilAuthorizationStore
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Authorizations{coord: coord, store: store, device: device, logger: logger}, nil
}

// List returns every classed device.
func (a *Authorizations) List(ctx context.Context) ([]discovery.DeviceAuthorization, error) {
	return a.store.List(ctx)
}

// Set gives the device at mac a class and applies it at once: a device
// discovery holds opens the anomaly its new class raises, and the one its old
// class raised resolves. It returns the stored record and the class it
// replaced. A failure to update the anomaly is logged, not returned, because
// the class is stored and the next sweep applies it again.
func (a *Authorizations) Set(
	ctx context.Context, mac string, class discovery.AuthorizationClass, actor string, at time.Time,
) (discovery.DeviceAuthorization, discovery.AuthorizationClass, error) {
	if !class.Valid() {
		return discovery.DeviceAuthorization{}, "", ErrInvalidClass
	}
	canonical, err := discovery.CanonicalMAC(mac)
	if err != nil {
		return discovery.DeviceAuthorization{}, "", fmt.Errorf("%w: %w", ErrInvalidMAC, err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	rec := discovery.DeviceAuthorization{MAC: canonical, Class: class, SetBy: actor, SetAt: at.UTC()}
	before, err := a.store.Set(ctx, rec)
	if err != nil {
		return discovery.DeviceAuthorization{}, "", err
	}
	if err = a.apply(ctx, rec, at); err != nil {
		a.logger.WarnContext(ctx, "device authorization stored but its anomaly was not updated",
			"mac", canonical, "class", class, "error", err)
	}
	return rec, before, nil
}

// apply brings the anomalies of one device in line with its class.
func (a *Authorizations) apply(ctx context.Context, rec discovery.DeviceAuthorization, at time.Time) error {
	raises := raisedBy(rec.Class)
	var errs []error
	for _, def := range []string{DefUnauthorizedDevice, DefFlaggedDevice} {
		if def != raises {
			_, err := a.coord.ResolveInstance(ctx, def, deviceSubject(rec.MAC), at.UTC())
			errs = append(errs, err)
		}
	}
	if dev := a.device(rec.MAC); raises != "" && dev != nil && heardWithin(dev.LastSeen, at) {
		errs = append(errs, a.coord.Observe(ctx, authorizationDetection(raises, rec, dev), dev.LastSeen.UTC()))
	}
	return errors.Join(errs...)
}

// Sweep applies the stored classes to what a discovery sweep heard. It opens
// or refreshes the anomaly of each unauthorized or flagged device, and
// resolves every open one whose device lost the class or has gone unheard for
// a day. The day counts from the anomaly's own last sighting, which survives a
// restart, so the sweep after one does not clear what it has yet to hear.
func (a *Authorizations) Sweep(ctx context.Context, devices []*discovery.DiscoveredDevice, at time.Time) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	stored, err := a.store.List(ctx)
	if err != nil {
		return err
	}
	classed := make(map[string]discovery.DeviceAuthorization, len(stored))
	for _, rec := range stored {
		classed[rec.MAC] = rec
	}

	var errs []error
	for _, dev := range devices {
		mac, macErr := discovery.CanonicalMAC(dev.MAC)
		if macErr != nil {
			continue // answered ping or SNMP only, so it has no hardware address
		}
		rec := classed[mac]
		if def := raisedBy(rec.Class); def != "" && heardWithin(dev.LastSeen, at) {
			errs = append(errs, a.coord.Observe(ctx, authorizationDetection(def, rec, dev), dev.LastSeen.UTC()))
		}
	}
	for _, open := range a.coord.Engine().Snapshot() {
		if open.DefKey != DefUnauthorizedDevice && open.DefKey != DefFlaggedDevice {
			continue
		}
		if raisedBy(classed[open.Subject.ID].Class) == open.DefKey && heardWithin(open.LastSeen, at) {
			continue
		}
		_, resolveErr := a.coord.ResolveInstance(ctx, open.DefKey, open.Subject, at.UTC())
		errs = append(errs, resolveErr)
	}
	errs = append(errs, a.coord.Flush(ctx))
	return errors.Join(errs...)
}

func heardWithin(lastSeen, now time.Time) bool { return now.Sub(lastSeen) < goneAfter }

// raisedBy is the def a class raises, empty for one that raises nothing.
func raisedBy(class discovery.AuthorizationClass) string {
	switch class {
	case discovery.AuthorizationUnauthorized:
		return DefUnauthorizedDevice
	case discovery.AuthorizationFlagged:
		return DefFlaggedDevice
	case discovery.AuthorizationUnknown, discovery.AuthorizationAuthorized, discovery.AuthorizationNeighbor:
	}
	return ""
}

func deviceSubject(mac string) anomaly.SubjectRef {
	return anomaly.SubjectRef{Kind: anomaly.SubjectDevice, ID: mac}
}

func authorizationDetection(
	def string, rec discovery.DeviceAuthorization, dev *discovery.DiscoveredDevice,
) anomaly.Detection {
	name := dev.ComputeDisplayName()
	var where []string
	for _, part := range []string{dev.IP, dev.Vendor} {
		if part != "" && part != name {
			where = append(where, part)
		}
	}
	finding := fmt.Sprintf("Discovery heard %s (%s), which %s classed %s.",
		name, strings.Join(append([]string{rec.MAC}, where...), ", "), rec.SetBy, rec.Class)
	return anomaly.Detection{
		DefKey:  def,
		Subject: deviceSubject(rec.MAC),
		Source:  anomaly.SourceWired,
		Evidence: map[string]string{
			anomaly.EvidenceFinding: finding,
			anomaly.EvidenceTarget:  rec.MAC,
			anomaly.EvidenceDevice:  name,
			EvidenceClassedBy:       rec.SetBy,
		},
	}
}
