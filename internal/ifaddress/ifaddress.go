// SPDX-License-Identifier: BUSL-1.1

// Package ifaddress is what Seed and its root helper on Linux say to each other
// about an interface's address: one request and one reply, each a line of JSON
// on a socket. The helper's side is in addresshelper.
package ifaddress

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
)

const (
	// SocketPath is where seed-interface-address.socket listens.
	SocketPath = "/run/seed-interface-address.sock"
	// Trial is how long an address stays that nobody keeps. The unit
	// seed-interface-revert@.service gives its program four minutes more.
	Trial = 5 * time.Minute

	// MaxRequestBytes bounds the line of a request.
	MaxRequestBytes = 4 << 10
	maxServers      = 8
)

// Op is what a request asks for.
type Op string

const (
	// Set puts a fixed address on trial.
	Set Op = "set"
	// DHCP goes back to DHCP, on trial where the system's own profile has a
	// fixed address.
	DHCP Op = "dhcp"
	// Keep makes the trial permanent.
	Keep Op = "keep"
	// End ends a trial. An address that was kept before it applies again.
	End Op = "end"
	// Reset takes away what Seed set, on trial and kept.
	Reset Op = "reset"
	// Renew asks the DHCP server for the lease again.
	Renew Op = "renew"
	// Status changes nothing.
	Status Op = "status"
)

// Request is one line to the helper.
type Request struct {
	Op        Op     `json:"op"`
	Interface string `json:"interface"`
	// Address is what Set sets. Keep names the address that is on trial, none
	// for DHCP; the helper compares it and never writes it.
	Address netip.Prefix `json:"address,omitzero"`
	Gateway netip.Addr   `json:"gateway,omitzero"`
	// DNS leaves the servers of the system's configuration when it is empty.
	DNS []netip.Addr `json:"dns,omitempty"`
}

// ParseRequest reads one line and answers why it is not a request.
func ParseRequest(line []byte) (Request, error) {
	var r Request
	decoder := json.NewDecoder(bytes.NewReader(line))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&r); err != nil {
		return Request{}, fmt.Errorf("read the request: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return Request{}, errors.New("the request goes on after its end")
	}
	if err := ifapproval.CheckLinuxName(r.Interface); err != nil {
		return Request{}, err
	}
	switch r.Op {
	case Set:
		return r, r.checkAddress()
	case Keep:
		if r.Gateway.IsValid() || r.DNS != nil {
			return Request{}, errors.New("keep names only the address")
		}
	case DHCP, End, Reset, Renew, Status:
		if r.Address.IsValid() || r.Gateway.IsValid() || r.DNS != nil {
			return Request{}, fmt.Errorf("%s names only the interface", r.Op)
		}
	default:
		return Request{}, fmt.Errorf("unknown request %q", r.Op)
	}
	return r, nil
}

func (r Request) checkAddress() error {
	if !r.Address.IsValid() || !host(r.Address.Addr()) || r.Address.Bits() == 0 {
		return fmt.Errorf("%s is not an address for an interface", r.Address)
	}
	if r.Address.Bits() < 31 && !insideOf(r.Address) {
		return fmt.Errorf("%s is the network or broadcast address", r.Address)
	}
	if r.Gateway.IsValid() && (!host(r.Gateway) || r.Gateway == r.Address.Addr()) {
		return fmt.Errorf("%s is not a gateway for %s", r.Gateway, r.Address)
	}
	if len(r.DNS) > maxServers {
		return fmt.Errorf("more than %d DNS servers", maxServers)
	}
	for _, server := range r.DNS {
		if !server.Is4() || server.IsUnspecified() || server.IsMulticast() {
			return fmt.Errorf("%s is not a DNS server's IPv4 address", server)
		}
	}
	return nil
}

func host(a netip.Addr) bool {
	return a.Is4() && !a.IsUnspecified() && !a.IsLoopback() && !a.IsMulticast() && a.As4()[0] < 240
}

// insideOf reports whether the address is neither the first nor the last of its
// network.
func insideOf(p netip.Prefix) bool {
	network := p.Masked()
	return p.Addr() != network.Addr() && network.Contains(p.Addr().Next())
}

// CodeError is why a request was not carried out, for [errors.Is] on both sides.
type CodeError string

const (
	// ErrInvalid is a request that is none.
	ErrInvalid CodeError = "invalid"
	// ErrRefused is a peer that is not Seed's account.
	ErrRefused CodeError = "refused"
	// ErrNotApproved is an interface that no administrator approved.
	ErrNotApproved CodeError = "not_approved"
	// ErrNotFound is an interface that the computer does not have.
	ErrNotFound CodeError = "not_found"
	// ErrNoManager is an interface that neither systemd-networkd nor
	// NetworkManager runs.
	ErrNoManager CodeError = "no_manager"
	// ErrNoProfile is an interface for which NetworkManager has no profile that it
	// could start now, as without a cable.
	ErrNoProfile CodeError = "no_profile"
	// ErrFixedBySystem is an address in the system's own configuration, which only
	// the administrator can change there.
	ErrFixedBySystem CodeError = "fixed_by_system"
	// ErrNoDHCP is DHCP where the system's own configuration has neither DHCP nor an
	// address, which only the administrator can change there.
	ErrNoDHCP CodeError = "no_dhcp"
	// ErrUnsupported is a NetworkManager profile that is not for an Ethernet, VLAN
	// or Wi-Fi interface.
	ErrUnsupported CodeError = "unsupported"
	// ErrOldNetworkd is a systemd-networkd that does not notice the helper's file.
	ErrOldNetworkd CodeError = "networkd_too_old"
	// ErrNotStored is a NetworkManager profile that is not in a file.
	ErrNotStored CodeError = "not_stored"
	// ErrSecretElsewhere is a profile whose password NetworkManager does not have.
	ErrSecretElsewhere CodeError = "secret_elsewhere"
	// ErrTrialRunning is a change during a trial.
	ErrTrialRunning CodeError = "trial_running"
	// ErrNoTrial is Keep or End without a trial, or Keep for another one.
	ErrNoTrial CodeError = "no_trial"
	// ErrNoHardware is Keep for an interface without a hardware address of its own.
	ErrNoHardware CodeError = "no_hardware"
	// ErrSystemChanged is Keep after the system's configuration changed.
	ErrSystemChanged CodeError = "system_changed"
	// ErrUndone is a change that failed; the earlier settings are back.
	ErrUndone CodeError = "undone"
	// ErrNoAddress means that the system's settings apply again, and give the
	// interface no address.
	ErrNoAddress CodeError = "no_address"
	// ErrNoHelper is a computer without the helper, on Seed's side only.
	ErrNoHelper CodeError = "no_helper"
	// ErrFailed is anything else.
	ErrFailed CodeError = "failed"
)

func (c CodeError) Error() string { return string(c) }

// State is what Seed set on an interface, if anything.
type State struct {
	OnTrial bool `json:"onTrial"`
	Kept    bool `json:"kept"`
	// Address is the fixed one. Not valid for DHCP, or without a change.
	Address netip.Prefix `json:"address,omitzero"`
	// SecondsLeft of the trial. Zero while going back has not worked yet.
	SecondsLeft int `json:"secondsLeft"`
	// CanKeep is false for an interface without a hardware address of its own.
	CanKeep bool `json:"canKeep"`
	// Removed says that Seed's address went because the system's own
	// configuration changed.
	Removed bool `json:"removed"`
	// NoStatic and NoDHCP are why Set and DHCP would be refused, as far as that is
	// known before. Only the answer to Status has them.
	NoStatic CodeError `json:"noStatic,omitempty"`
	NoDHCP   CodeError `json:"noDhcp,omitempty"`
}

// Reply is the helper's one line. What went wrong in detail is in the system's
// journal alone.
type Reply struct {
	// Code is empty when the request was carried out.
	Code  CodeError `json:"code,omitempty"`
	State State     `json:"state"`
}
