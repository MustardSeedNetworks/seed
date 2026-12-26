// Package ipconfig holds the network IP-configuration application (use-case)
// layer (ADR-0020). It owns the IP-configuration and MTU orchestration that
// previously lived in the api.Server network handlers — the multi-step
// "configure the interface, refresh" sequence — behind a narrow
// consumer-defined port over the netif manager.
// Handlers keep transport concerns: request decode, input validation,
// interface-from-query resolution, and localized error mapping. The adapters
// satisfying the ports live in the composition root (internal/app).
package ipconfig

import (
	"errors"
	"fmt"
	"net/netip"

	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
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
	ErrRefresh       = errors.New("failed to refresh interfaces")
	ErrSetMTU        = errors.New("failed to set mtu")

	// ErrNoLink is beside ErrStaticConfig or ErrDHCPConfig when the interface
	// has no link and was left alone for it.
	ErrNoLink = errors.New("the interface has no link")

	// ErrAddressInUse is beside ErrStaticConfig when something else on the
	// network has the address.
	ErrAddressInUse = errors.New("the address is in use on the network")

	// ErrNotPossible is beside them when Seed cannot make the change on this
	// system, or not with its rights, and changed nothing. On Linux an
	// [ifaddress.CodeError] beside it is the reason.
	ErrNotPossible = errors.New("not possible on this system")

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

// Settings are what an interface is set to, whoever set it. Mode is empty when
// it is neither DHCP nor a fixed address, or the system does not tell.
type Settings struct {
	StaticIP

	Mode string
	// NoDHCP and NoStatic say why the interface cannot be set so.
	NoDHCP, NoStatic error
	// Seeds is what Seed itself has set, on trial or kept, on Linux.
	Seeds *ifaddress.State
}

// Hardware is the netif surface the use-case drives, defined at the consumer
// (ADR-0020) and satisfied by an adapter over *netif.Manager in internal/app.
type Hardware interface {
	Settings(iface string) (Settings, error)
	ConfigureStaticIP(iface string, ip StaticIP) error
	ConfigureDHCP(iface string) error
	Keep(iface string, address netip.Prefix) error
	EndTrial(iface string) error
	Reset(iface string) error
	SetMTU(iface string, mtu int) error
	RefreshInterfaces() error
}

// Service is the IP-configuration + MTU use-case.
type Service struct {
	hw Hardware
}

// NewService builds the use-case over its narrow dependencies.
func NewService(hw Hardware) *Service {
	return &Service{hw: hw}
}

// Settings reads what iface is set to.
func (s *Service) Settings(iface string) (Settings, error) {
	return s.hw.Settings(iface)
}

// Apply configures the interface for the requested mode, then refreshes the
// interface table; each step maps to its own sentinel for faithful handler error
// mapping.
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
	case ModeDHCP:
		if err := s.hw.ConfigureDHCP(iface); err != nil {
			if unread, ok := errors.AsType[*UnreadableError](err); ok {
				return unread
			}
			return fmt.Errorf("%w: %w", ErrDHCPConfig, err)
		}
	default:
		return ErrInvalidMode
	}

	if err := s.hw.RefreshInterfaces(); err != nil {
		return ErrRefresh
	}
	return nil
}

// Keep makes what is on trial permanent. An address that is not valid means DHCP.
func (s *Service) Keep(iface string, address netip.Prefix) error { return s.hw.Keep(iface, address) }

// EndTrial ends the trial, leaves what was kept before it, and refreshes the
// interfaces best-effort.
func (s *Service) EndTrial(iface string) error {
	err := s.hw.EndTrial(iface)
	_ = s.hw.RefreshInterfaces()
	return err
}

// Reset takes away what Seed has set, on trial and kept, and refreshes the
// interfaces best-effort.
func (s *Service) Reset(iface string) error {
	err := s.hw.Reset(iface)
	_ = s.hw.RefreshInterfaces()
	return err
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
