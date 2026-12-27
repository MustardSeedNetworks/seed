// Package radio lends a Wi-Fi card's radio to a monitor-mode capture and gives
// it back.
//
// The capture gets a monitor interface of its own beside the managed one,
// whose link goes down meanwhile, with the radio's P2P device paused:
// converting the managed interface, or leaving the P2P device running, leaves
// some cards (Intel 8260) hearing one channel or none. NetworkManager keeps
// the card throughout and reconnects when the link comes back. Sometimes it
// brings the link up by itself meanwhile; TakeAgain is for that.
//
// What to give back is written on the monitor interface itself, as its alias.
// The kernel keeps it exactly as long as the interface, so another process can
// undo what a killed one left, and a restart of the host clears both. The Seed
// that took the radio remembers it too, for when the interface or its alias is
// gone.
//
// Taking the link down loses the card's addresses and routes. Whatever manages
// the card puts them back, so a card nothing manages is refused.
package radio

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"syscall"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/nl80211"

	wificapture "github.com/MustardSeedNetworks/seed/internal/wifi/capture"
)

// MonitorName is the monitor interface Seed adds.
const MonitorName = "seedmon0"

// RestoreCommand gives a radio back by hand. The Linux service also runs it
// whenever it ends, however it ends.
const RestoreCommand = "sudo seed interface restore-wifi"

// takeLimit bounds taking a radio, which needs about a second. A capture that
// comes back by itself has nobody waiting who would give up.
const takeLimit = 30 * time.Second

// ErrNotOurs means MonitorName exists without Seed's mark. A Seed killed before
// it marked the interface leaves one like that, and nothing tells the two apart.
var ErrNotOurs = errors.New("another program's Wi-Fi interface is called " + MonitorName +
	", or a capture that was cut short left it; if it is not needed, remove it with `sudo iw dev " +
	MonitorName + " del`")

// ErrOnlyWayOut means a capture would cut the host off.
var ErrOnlyWayOut = errors.New("the Wi-Fi card is this host's only way to its network over IPv4 or IPv6; " +
	"connect the host by cable, then start the capture again")

// ErrInGroup means a capture would take the card out of a bond or a bridge.
var ErrInGroup = errors.New("the Wi-Fi card is part of a bond or a bridge; " +
	"use another card, or take this one out first")

// ErrDown means the card's link is down, and a capture would hide whether
// somebody wanted that. [UpCommand] brings it up.
var ErrDown = errors.New("the Wi-Fi card's link is down")

// ErrSwitchedOff means the radio is off, by a switch or in airplane mode.
var ErrSwitchedOff = errors.New("Wi-Fi is switched off; switch it on, then start the capture again")

// ErrUnmanaged means nothing would put the card's addresses and routes back.
var ErrUnmanaged = errors.New("neither NetworkManager nor systemd-networkd manages the Wi-Fi card, " +
	"so nothing would restore its addresses and routes afterwards; " +
	"let one of them manage it, then start the capture again")

// ErrNoAnswer means it is not known whether the card is managed.
var ErrNoAnswer = errors.New("the network service did not say in time whether it manages the Wi-Fi card; " +
	"start the capture again in a moment")

// host is what the radio's owner can do; hostRadio is the real one.
type host interface {
	Interfaces(ctx context.Context) ([]nl80211.Interface, error)
	AddMonitor(ctx context.Context, wiphy uint32, name string) (nl80211.Interface, error)
	DeleteMonitor(ctx context.Context, ifi nl80211.Interface) error
	p2pDevices
	channels
	links
	owners
	defaults
	keeper
	Close() error
}

// keeper is what the network manager says of a card.
type keeper interface {
	// Managed returns ErrUnmanaged unless a network manager looks after ifi,
	// and ErrNoAnswer when that cannot be told.
	Managed(ctx context.Context, ifi nl80211.Interface) error
	// Joining reports whether NetworkManager has ifi on a network, or on its way to
	// or from one. It returns ErrNoAnswer when that cannot be told.
	Joining(ctx context.Context, ifi nl80211.Interface) (bool, error)
}

// p2pDevices are the Wi-Fi Direct devices a capture pauses.
type p2pDevices interface {
	P2PDevices(ctx context.Context) ([]nl80211.P2PDevice, error)
	StopP2PDevice(ctx context.Context, dev nl80211.P2PDevice) error
	StartP2PDevice(ctx context.Context, dev nl80211.P2PDevice) error
}

// channels is what hopping needs of the host.
type channels interface {
	Frequencies(ctx context.Context, wiphy uint32) ([]uint32, error)
	TuneMonitor(ctx context.Context, ifi nl80211.Interface, mhz uint32) error
}

// links is what taking a radio changes of the host's network interfaces. It
// does without nl80211, though bringing a link up calls the Wi-Fi driver.
type links interface {
	Link(index uint32) (link, error)
	SetUp(index uint32, up bool) error
	SetAlias(index uint32, alias string) error
}

// linkHost is links on a connection of their own.
type linkHost interface {
	links
	Close() error
}

// owners tells a Seed that runs from one that was killed.
type owners interface {
	// Self names this process.
	Self() string
	// Running reports whether the process owner names still runs.
	Running(owner string) bool
}

// link is what Seed reads of a network interface.
type link struct {
	up    bool
	alias string
	// grouped is one in a bond or a bridge.
	grouped bool
	// switchedOff is a Wi-Fi interface whose radio is blocked.
	switchedOff bool
	// joined is a Wi-Fi interface that is on a network, also while it still signs in.
	joined bool
}

// Radio takes and restores this host's Wi-Fi radios.
type Radio struct {
	open      func() (host, error)
	openLinks func() (linkHost, error)
	owed      *ledger
}

// New returns the host's radios.
func New() Radio { return Radio{open: openHost, openLinks: openLinks, owed: &ledger{}} }

// Enable takes the radio of the managed interface for a capture. A radio that
// cannot be taken is given back before Enable returns.
func (r Radio) Enable(ctx context.Context, managed string) (wificapture.Monitor, error) {
	left := r.leftover(ctx)
	if err := r.giveBack(ctx, false); err != nil {
		return nil, err
	}
	if left {
		return nil, wificapture.ErrConnected
	}
	h, err := r.open()
	if err != nil {
		return nil, err
	}
	limited, cancel := context.WithTimeout(ctx, takeLimit)
	defer cancel()
	m, err := r.take(limited, h, managed)
	if err != nil {
		// On connections and a context of its own: ctx may be what ended the
		// attempt, with the kernel's answer still unread on this one.
		return nil, errors.Join(err, h.Close(), r.giveBack(context.WithoutCancel(ctx), false))
	}
	return m, nil
}

// monitor is a radio Seed took. It moves through the channels the card and the
// country's rules allow for listening, and never transmits.
type monitor struct {
	radio Radio
	host  host
	iface nl80211.Interface
	card  uint32
	freqs []uint32
	next  int
}

// Name is the monitor interface to capture on.
func (*monitor) Name() string { return MonitorName }

// NextChannel tunes the radio to the next channel it accepts. One it refuses is
// passed over, since the rules can change while a capture runs; it is an error
// only when every channel is refused, or when the kernel does not answer.
func (m *monitor) NextChannel(ctx context.Context) error {
	var refused error
	for range m.freqs {
		mhz := m.freqs[m.next]
		m.next = (m.next + 1) % len(m.freqs)
		limited, cancel := context.WithTimeout(ctx, stepLimit)
		err := m.tune(limited, mhz)
		// The connection has the same deadline and can report it first.
		late := limited.Err() != nil || errors.Is(err, os.ErrDeadlineExceeded)
		cancel()
		if err == nil {
			return nil
		}
		if late || errors.Is(err, nl80211.ErrNoSuchDevice) || errors.Is(err, wificapture.ErrCardUp) {
			return err
		}
		refused = err
	}
	return refused
}

// tune moves the radio to mhz. The kernel calls it busy while the card is up
// beside the monitor interface.
func (m *monitor) tune(ctx context.Context, mhz uint32) error {
	err := m.host.TuneMonitor(ctx, m.iface, mhz)
	if !errors.Is(err, syscall.EBUSY) {
		return err
	}
	if card, linkErr := m.host.Link(m.card); linkErr != nil || !card.up {
		return errors.Join(err, linkErr)
	}
	return fmt.Errorf("%w: %w", wificapture.ErrCardUp, err)
}

// errGivenBack means the radio is no longer on loan.
var errGivenBack = errors.New("the Wi-Fi card was given back already")

// TakeAgain takes the card and what else came up on the radio down again. A P2P
// device that ran is the one to start afterwards: the network service may have
// made it new. It is written down before it is stopped, as in take. A card that is
// on a network by then, or joining one, stays up.
func (m *monitor) TakeAgain(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, stepLimit)
	defer cancel()
	was := m.radio.owed.get()
	if was == nil {
		return errGivenBack
	}
	if err := unconnected(ctx, m.host, nl80211.Interface{Index: was.index, Name: was.managed}); err != nil {
		return err
	}
	if err := m.host.SetUp(was.index, false); err != nil {
		return err
	}
	devices, err := m.host.P2PDevices(ctx)
	if err != nil {
		return err
	}
	for _, dev := range devices {
		if dev.Wiphy != was.wiphy {
			continue
		}
		before := was.p2p
		if !slices.Contains(before, dev.ID) {
			was.p2p = append([]uint64{dev.ID}, before...)
			if err = m.radio.record(m.host, *was); err != nil {
				return err
			}
		}
		err = m.host.StopP2PDevice(ctx, dev)
		switch {
		case err == nil:
			was.p2p = []uint64{dev.ID} // the kernel runs one at a time
		case errors.Is(err, syscall.ENETDOWN):
			was.p2p = before // it did not run
		default:
			return err
		}
		if err = m.radio.record(m.host, *was); err != nil {
			return err
		}
	}
	return nil
}

// removedPoll is how often Removed looks again at an interface that is down.
const removedPoll = 100 * time.Millisecond

// Removed reports whether someone else removed the monitor interface while the
// card is still there. Restore by hand switches the interface off a moment
// before it removes it, so one that is down is watched for as long as a step
// may take.
func (m *monitor) Removed(ctx context.Context) bool {
	was := m.radio.owed.get()
	if was == nil {
		return false
	}
	gone := false
	err := m.radio.step(ctx, func(ctx context.Context, h host) error {
		for {
			all, err := h.Interfaces(ctx)
			if err != nil {
				return err
			}
			i := slices.IndexFunc(all, func(ifi nl80211.Interface) bool { return ifi.Index == m.iface.Index })
			if _, there := was.cardIn(all); !there || i < 0 {
				gone = there
				return nil
			}
			if off, linkErr := down(h, all[i]); linkErr == nil && !off {
				return nil
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(removedPoll):
			}
		}
	})
	return err == nil && gone
}

// record keeps what is owed, in this process and for the next.
func (r Radio) record(h host, was loan) error {
	r.owed.set(was)
	return h.SetAlias(was.monitor, was.String())
}

// GiveBack puts the card back on its network, on connections of its own: the
// answer to a NextChannel that was cut short may still be unread on this one.
func (m *monitor) GiveBack() error {
	_ = m.host.Close()
	return m.radio.giveBack(context.Background(), false)
}

// Cards lists this host's Wi-Fi interfaces that join networks.
func (r Radio) Cards(ctx context.Context) ([]string, error) {
	h, err := r.open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = h.Close() }()
	all, err := h.Interfaces(ctx)
	if err != nil {
		return nil, err
	}
	var cards []string
	for _, ifi := range all {
		if ifi.Name != "" && ifi.Station() {
			cards = append(cards, ifi.Name)
		}
	}
	return cards, nil
}

func (r Radio) take(ctx context.Context, h host, managed string) (*monitor, error) {
	all, err := h.Interfaces(ctx)
	if err != nil {
		return nil, err
	}
	if _, taken := find(all, MonitorName); taken {
		return nil, ErrNotOurs
	}
	card, ok := find(all, managed)
	if !ok || !card.Station() {
		return nil, fmt.Errorf("%s is not a Wi-Fi interface that joins networks", managed)
	}
	if err = refusal(ctx, h, card); err != nil {
		return nil, err
	}
	was := loan{managed: managed, index: card.Index, wiphy: card.Wiphy, owner: h.Self()}
	devices, err := h.P2PDevices(ctx)
	if err != nil {
		return nil, err
	}
	devices = slices.DeleteFunc(devices, func(dev nl80211.P2PDevice) bool { return dev.Wiphy != card.Wiphy })
	for _, dev := range devices {
		was.p2p = append(was.p2p, dev.ID)
	}

	freqs, err := h.Frequencies(ctx, card.Wiphy)
	if err != nil {
		return nil, err
	}
	if len(freqs) == 0 {
		return nil, fmt.Errorf("the radio of %s lists no channel it may listen on", managed)
	}

	// The mark goes on before anything of the user's changes, so there is no
	// moment at which a kill leaves Wi-Fi off with nothing to say so. A kill
	// before the mark leaves the interface to be removed by hand.
	added, err := h.AddMonitor(ctx, card.Wiphy, MonitorName)
	if err != nil {
		return nil, err
	}
	was.monitor = added.Index
	if err = r.record(h, was); err != nil {
		return nil, err
	}
	if err = h.SetUp(card.Index, false); err != nil {
		if errors.Is(err, syscall.EAGAIN) { // the answer was lost, so it may be down
			err = fmt.Errorf("%w (%w)", err, wificapture.ErrCutOff)
		}
		return nil, err
	}
	if err = r.pause(ctx, h, devices, &was); err == nil {
		err = h.SetUp(added.Index, true)
	}
	if err != nil {
		return nil, fmt.Errorf("%w (%w)", err, wificapture.ErrCutOff)
	}
	return &monitor{radio: r, host: h, iface: added, card: card.Index, freqs: freqs}, nil
}

// pause stops the P2P devices. One that was stopped already, as a network
// service that crashed leaves behind, is not owed: the kernel does not tell
// before.
func (r Radio) pause(ctx context.Context, h host, devices []nl80211.P2PDevice, was *loan) error {
	for _, dev := range devices {
		err := h.StopP2PDevice(ctx, dev)
		if errors.Is(err, syscall.ENETDOWN) {
			was.p2p = slices.DeleteFunc(was.p2p, func(id uint64) bool { return id == dev.ID })
			err = r.record(h, *was)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// refusal is why card may not be taken: the host, or the operator who asked,
// would not get the network back.
func refusal(ctx context.Context, h host, card nl80211.Interface) error {
	now, err := h.Link(card.Index)
	switch {
	case err != nil:
		return err
	case now.grouped:
		return ErrInGroup
	case !now.up && now.switchedOff:
		return ErrSwitchedOff
	case !now.up:
		return fmt.Errorf("%w; run `%s`, then start the capture again", ErrDown, UpCommand(card.Name))
	}
	only, err := onlyWayOut(h, card.Name)
	if err != nil {
		return err
	}
	if only {
		return ErrOnlyWayOut
	}
	if err = unconnected(ctx, h, card); err != nil {
		return err
	}
	return h.Managed(ctx, card)
}

func find(all []nl80211.Interface, name string) (nl80211.Interface, bool) {
	i := slices.IndexFunc(all, func(ifi nl80211.Interface) bool { return ifi.Name == name })
	if i < 0 {
		return nl80211.Interface{}, false
	}
	return all[i], true
}
