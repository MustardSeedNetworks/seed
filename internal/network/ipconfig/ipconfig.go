// Package ipconfig holds the network IP-configuration application (use-case)
// layer (ADR-0020). It owns the IP-configuration and MTU orchestration that
// previously lived in the api.Server network handlers — the multi-step
// "configure the interface, persist the config, refresh" sequence — behind
// narrow consumer-defined ports over the netif manager and the config store.
// Handlers keep transport concerns: request decode, input validation,
// interface-from-query resolution, and localized error mapping. The adapters
// satisfying the ports live in the composition root (internal/app).
package ipconfig

import (
	"errors"
	"fmt"
)

// IP modes.
const (
	ModeDHCP   = "dhcp"
	ModeStatic = "static"
)

// Sentinel errors, mapped by handlers to the pre-strangle HTTP responses.
var (
	ErrInvalidMode  = errors.New("invalid ip mode")
	ErrStaticConfig = errors.New("static ip configuration failed")
	// ErrInvalidConfig is a configuration the hardware refused before applying
	// anything — bad input, not a failed apply, so it is a 400 rather than a
	// 500 and the reason is worth showing (#50).
	ErrInvalidConfig = errors.New("invalid ip configuration")
	ErrDHCPConfig    = errors.New("dhcp configuration failed")
	ErrSave          = errors.New("failed to save configuration")
	ErrRefresh       = errors.New("failed to refresh interfaces")
	ErrSetMTU        = errors.New("failed to set mtu")

	// ErrNoLink is beside ErrStaticConfig or ErrDHCPConfig when the interface
	// has no link and was left alone for it.
	ErrNoLink = errors.New("the interface has no link")

	// ErrNotPossible is beside them when Seed cannot make the change on this
	// system, or not with its rights, and changed nothing.
	ErrNotPossible = errors.New("not possible on this system")

	// ErrNoManager, ErrNotAllowed, ErrFixedBySystem and ErrNoFixedAddress are
	// the same on Linux where the reason is known: no network manager runs the
	// interface, polkit does not allow Seed the change, the system's files rule
	// DHCP out, or systemd-networkd would take a fixed address back.
	ErrNoManager      = errors.New("no network manager runs the interface")
	ErrNotAllowed     = errors.New("the system does not allow Seed the change")
	ErrFixedBySystem  = errors.New("the system's configuration does not use DHCP")
	ErrNoFixedAddress = errors.New("the system does not keep a fixed address")

	// ErrPutBack and ErrNotPutBack say what became of the
	// interface, beside ErrStaticConfig or ErrDHCPConfig.
	// Without one of them the change never began.
	ErrPutBack    = errors.New("the previous settings are back")
	ErrNotPutBack = errors.New("the interface may have other settings than before")
)

// UnreadableError is a change that was refused because the interface's present
// settings could not be read, so that a failure could not be undone.
type UnreadableError struct{ Cause error }

func (e *UnreadableError) Error() string {
	return "present network settings could not be read: " + e.Cause.Error()
}

func (e *UnreadableError) Unwrap() error { return e.Cause }

// StaticIP is the use-case static-IP model.
type StaticIP struct {
	Address string
	Netmask string
	Gateway string
	DNS     []string
}

// Settings is the read model for the IP-settings GET.
type Settings struct {
	Mode    string
	Address string
	Netmask string
	Gateway string
	DNS     []string
}

// Hardware is the netif surface the use-case drives, defined at the consumer
// (ADR-0020) and satisfied by an adapter over *netif.Manager in internal/app.
type Hardware interface {
	ConfigureStaticIP(iface string, ip StaticIP) error
	ConfigureDHCP(iface string) error
	SetMTU(iface string, mtu int) error
	RefreshInterfaces() error
}

// ConfigStore reads and persists the IP block. The adapter owns the config
// locking and on-disk save.
type ConfigStore interface {
	IPSettings(iface string) Settings
	PersistStatic(iface string, ip StaticIP) error
	PersistDHCP(iface string) error
}

// Service is the IP-configuration + MTU use-case.
type Service struct {
	hw    Hardware
	store ConfigStore
}

// NewService builds the use-case over its narrow dependencies.
func NewService(hw Hardware, store ConfigStore) *Service {
	return &Service{hw: hw, store: store}
}

// Settings returns what was last set on iface.
func (s *Service) Settings(iface string) Settings {
	return s.store.IPSettings(iface)
}

// Apply configures the interface for the requested mode, persists the resulting
// config, then refreshes the interface table. Hardware configuration runs first
// so the persisted config only changes after the interface accepts it; each step
// maps to its own sentinel for faithful handler error mapping.
func (s *Service) Apply(iface, mode string, ip StaticIP) error {
	switch mode {
	case ModeStatic:
		if err := s.hw.ConfigureStaticIP(iface, ip); err != nil {
			// The reason is joined on, not swallowed: pre-flight validation
			// that reports "static ip configuration failed" tells the operator
			// nothing about which field is wrong.
			if errors.Is(err, ErrInvalidConfig) {
				return fmt.Errorf("%w: %w", ErrInvalidConfig, err)
			}
			if unread, ok := errors.AsType[*UnreadableError](err); ok {
				return unread
			}

			return fmt.Errorf("%w: %w", ErrStaticConfig, err)
		}
		if err := s.store.PersistStatic(iface, ip); err != nil {
			return ErrSave
		}
	case ModeDHCP:
		if err := s.hw.ConfigureDHCP(iface); err != nil {
			if unread, ok := errors.AsType[*UnreadableError](err); ok {
				return unread
			}
			return fmt.Errorf("%w: %w", ErrDHCPConfig, err)
		}
		if err := s.store.PersistDHCP(iface); err != nil {
			return ErrSave
		}
	default:
		return ErrInvalidMode
	}

	if err := s.hw.RefreshInterfaces(); err != nil {
		return ErrRefresh
	}
	return nil
}

// SetMTU sets the interface MTU and refreshes interfaces best-effort.
func (s *Service) SetMTU(iface string, mtu int) error {
	if err := s.hw.SetMTU(iface, mtu); err != nil {
		return ErrSetMTU
	}
	// Refresh is best-effort: the MTU change already succeeded.
	_ = s.hw.RefreshInterfaces()
	return nil
}
