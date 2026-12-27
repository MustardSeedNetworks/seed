package radio

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/nl80211"

	"github.com/MustardSeedNetworks/seed/internal/logging"
	wificapture "github.com/MustardSeedNetworks/seed/internal/wifi/capture"
)

const (
	// aliasMark opens the alias of an interface Seed made.
	aliasMark = "seed-wifi-capture"

	// stepLimit bounds the wait for each answer while giving a radio back, so a
	// lost one does not keep the next step from running. A driver that hangs in
	// the kernel can still hold a step for longer.
	stepLimit = 10 * time.Second
	// A radio that does not go back is tried again, but not once retryWithin has
	// passed: the service units allow 90 s, and one try takes up to a minute.
	giveBackTries = 3
	retryPause    = time.Second
	retryWithin   = 10 * time.Second
)

// ErrInUse means another Seed on this host is capturing.
var ErrInUse = errors.New("another Seed on this host is capturing on a Wi-Fi card; stop that capture first")

// Restore gives back a radio that Seed took, also one another Seed is
// capturing on. It does nothing when there is none, and leaves alone an
// interface Seed did not make.
func (r Radio) Restore(ctx context.Context) error { return r.giveBack(ctx, true) }

// RestoreAbandoned gives back a radio that a killed Seed took. ErrInUse means
// the Seed that took it still runs.
func (r Radio) RestoreAbandoned(ctx context.Context) error { return r.giveBack(ctx, false) }

// PutBack gives back a radio Seed took and brings card's link up, for a capture
// that ran on it and left it down.
func (r Radio) PutBack(ctx context.Context, card string) error {
	if err := r.giveBack(ctx, false); err != nil {
		return err
	}
	err := r.step(ctx, func(ctx context.Context, h host) error {
		all, err := h.Interfaces(ctx)
		if err != nil {
			return err
		}
		ifi, ok := find(all, card)
		if !ok {
			return nil
		}
		if off, linkErr := down(h, ifi); linkErr != nil || !off {
			return linkErr
		}
		defer r.GivenBack(card)
		return unlessSwitchedOff(h.SetUp(ifi.Index, true))
	})
	if err != nil {
		return fmt.Errorf("%w: %w; run `%s`", wificapture.ErrNotGivenBack, err, UpCommand(card))
	}
	return nil
}

// Owed is the command that gives card back after a capture on it, or "" when
// the card is back. Its caller knows that a capture ran: a card that is down
// for another reason looks the same.
func (r Radio) Owed(card string) string {
	mine := r.owed.get()
	command := ""
	err := r.step(context.Background(), func(ctx context.Context, h host) error {
		var err error
		command, err = owing(ctx, h, mine, card)
		return err
	})
	switch {
	case err != nil && mine != nil:
		return RestoreCommand
	case err == nil && command == "":
		if r.owed.clear(card) { // by hand, if it was not
			r.GivenBack(card)
		}
	case command != "":
		r.owed.missing(card)
	}
	return command
}

// owing is Owed on h, where mine is what this process took, if anything.
func owing(ctx context.Context, h host, mine *loan, card string) (string, error) {
	all, err := h.Interfaces(ctx)
	if err != nil {
		return "", err
	}
	left, present := find(all, MonitorName)
	ifi, there := find(all, card)
	if mine != nil {
		present = present && left.Index == mine.monitor
		ifi, there = mine.cardIn(all)
	}
	if present {
		mark, linkErr := h.Link(left.Index)
		if linkErr != nil {
			return "", linkErr
		}
		switch record, marked := parseLoan(mark.alias); {
		case marked && otherRuns(h, record.owner):
			return "", nil // it is capturing
		case marked:
			return RestoreCommand, nil
		case mine != nil:
			return UpCommand(cmp.Or(ifi.Name, mine.managed)), nil
		}
	}
	if !there {
		return "", nil
	}
	off, err := down(h, ifi)
	if !off {
		return "", err
	}
	return UpCommand(ifi.Name), nil
}

// down reports whether card's link is down though its radio is on.
func down(h host, card nl80211.Interface) (bool, error) {
	now, err := h.Link(card.Index)
	return err == nil && !now.up && !now.switchedOff, err
}

// UpCommand brings card's link up by hand. The kernel lets a name hold
// characters a shell acts on, so one with any but the usual is quoted.
func UpCommand(card string) string {
	if strings.Trim(card, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_.-") != "" {
		card = "'" + strings.ReplaceAll(card, "'", `'\''`) + "'"
	}
	return "sudo ip link set dev " + card + " up"
}

// giveBack restores the radio, again if it has to. Unless force is set, one that
// a running Seed holds is left alone.
func (r Radio) giveBack(ctx context.Context, force bool) error {
	begun := time.Now()
	for try := 1; ; try++ {
		err := r.restore(ctx, force)
		if err == nil || errors.Is(err, ErrInUse) {
			return err
		}
		if try < giveBackTries && time.Since(begun) <= retryWithin && ctx.Err() == nil {
			select {
			case <-ctx.Done():
			case <-time.After(retryPause):
				continue
			}
		}
		if errors.Is(err, wificapture.ErrNotGivenBack) {
			return fmt.Errorf("%w; run `%s`", err, cmp.Or(r.Owed(""), RestoreCommand))
		}
		return err
	}
}

// step runs do on a connection of its own, for no longer than stepLimit: the
// answer to a step that was cut short would confuse the next.
func (r Radio) step(ctx context.Context, do func(context.Context, host) error) error {
	ctx, cancel := context.WithTimeout(ctx, stepLimit)
	defer cancel()
	h, err := r.open()
	if err != nil {
		return err
	}
	return errors.Join(do(ctx, h), h.Close())
}

// linkStep is step for what does without nl80211, so it works when that does not
// answer. Its connection has a time limit of its own.
func (r Radio) linkStep(do func(links) error) error {
	h, err := r.openLinks()
	if err != nil {
		return err
	}
	return errors.Join(do(h), h.Close())
}

// restore undoes take in reverse. The monitor interface goes last, and stays
// when a step failed, because its alias is the record of what is owed.
func (r Radio) restore(ctx context.Context, force bool) error {
	mine := r.owed.get()
	var all []nl80211.Interface
	var alias string
	err := r.step(ctx, func(ctx context.Context, h host) error {
		var err error
		if all, err = h.Interfaces(ctx); err != nil {
			return err
		}
		if left, ok := find(all, MonitorName); ok {
			var mark link
			mark, err = h.Link(left.Index)
			alias = mark.alias
		}
		return err
	})
	left, present := find(all, MonitorName)
	owed, marked := parseLoan(alias)
	switch {
	case mine != nil:
		// What this process remembers counts, whatever became of the record.
		owed = *mine
		present = present && left.Index == mine.monitor
		if present {
			err = nil // only the alias could not be read
		}
	case errors.Is(err, nl80211.ErrUnsupported) || errors.Is(err, nl80211.ErrNotAvailable):
		return nil
	case err != nil:
		return fmt.Errorf("look for a Wi-Fi card to give back: %w", err)
	case !present || !marked:
		return nil
	case !force && r.running(owed.owner):
		return ErrInUse
	}
	if err = errors.Join(err, r.undo(ctx, owed, all, left, present)); err != nil {
		return fmt.Errorf("%w: %w", wificapture.ErrNotGivenBack, err)
	}
	card, _ := owed.cardIn(all)
	r.owed.clear(owed.managed)
	r.GivenBack(cmp.Or(card.Name, owed.managed))
	return nil
}

// undo gives back what owed says. A step that fails does not keep the next from
// running: the card's link comes up in any case.
func (r Radio) undo(
	ctx context.Context, owed loan, all []nl80211.Interface, left nl80211.Interface, present bool,
) error {
	var errs []error
	try := func(do func(context.Context, host) error) { errs = append(errs, r.step(ctx, do)) }

	if present {
		errs = append(errs, r.linkStep(func(h links) error { return h.SetUp(left.Index, false) }))
	}
	var devices []nl80211.P2PDevice
	if len(owed.p2p) > 0 {
		try(func(ctx context.Context, h host) error {
			var err error
			devices, err = h.P2PDevices(ctx)
			devices = slices.DeleteFunc(devices, func(dev nl80211.P2PDevice) bool { return dev.Wiphy != owed.wiphy })
			return err
		})
	}
	for _, id := range owed.p2p { // the first that starts keeps the others from it
		// A device made anew since has another ID and is running already.
		i := slices.IndexFunc(devices, func(dev nl80211.P2PDevice) bool { return dev.ID == id })
		if i < 0 {
			continue
		}
		dev := devices[i]
		try(func(ctx context.Context, h host) error {
			err := h.StartP2PDevice(ctx, dev)
			if errors.Is(err, syscall.EBUSY) && len(devices) > 1 {
				return nil // another of them runs in its place
			}
			return unlessSwitchedOff(err)
		})
	}
	if _, there := owed.cardIn(all); there || all == nil {
		errs = append(errs, r.linkStep(func(h links) error { return unlessSwitchedOff(h.SetUp(owed.index, true)) }))
	} else {
		logging.GetLogger().WarnContext(ctx, "the Wi-Fi card a capture used is gone", "iface", owed.managed)
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("give the Wi-Fi card %s back: %w", owed.managed, err)
	}
	if !present {
		return nil
	}
	return r.step(ctx, func(ctx context.Context, h host) error { return h.DeleteMonitor(ctx, left) })
}

// unlessSwitchedOff drops the refusal of a radio that is switched off, by hand
// or in airplane mode. That took the card's link down as well, so the network
// manager brings it up when the radio is on again.
func unlessSwitchedOff(err error) error {
	if switchedOff(err) {
		return nil
	}
	return err
}

func (r Radio) running(owner string) bool {
	h, err := r.open()
	if err != nil {
		return false
	}
	defer func() { _ = h.Close() }()
	return otherRuns(h, owner)
}

// otherRuns reports whether owner is another Seed that still runs.
func otherRuns(h host, owner string) bool { return owner != h.Self() && h.Running(owner) }

// ledger is the loan of this process, if it has one.
type ledger struct {
	mu   sync.Mutex
	loan *loan
	// off is the card that was last seen to be owed.
	off string
	// back is when each card went back.
	back map[string]time.Time
}

func (l *ledger) set(what loan) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loan = &what
}

func (l *ledger) get() *loan {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.loan == nil {
		return nil
	}
	return new(*l.loan)
}

func (l *ledger) missing(card string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.off = card
}

// clear forgets what is owed, and reports whether card was.
func (l *ledger) clear(card string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	was := card != "" && l.off == card || l.loan != nil && l.loan.managed == card
	l.loan, l.off = nil, ""
	return was
}

// loan is what Seed took and owes back.
type loan struct {
	managed string
	// index and wiphy find the card again if it was renamed since.
	index uint32
	wiphy uint32
	p2p   []uint64
	owner string

	// monitor is the interface that carries the record, kept in this process
	// only.
	monitor uint32
}

// cardIn finds the card the loan is about.
func (l loan) cardIn(all []nl80211.Interface) (nl80211.Interface, bool) {
	i := slices.IndexFunc(all, func(ifi nl80211.Interface) bool {
		return ifi.Index == l.index && ifi.Wiphy == l.wiphy
	})
	if i < 0 {
		return nl80211.Interface{}, false
	}
	return all[i], true
}

// String is the alias: the mark, then a key=value for each field, with one p2p
// for each paused device.
func (l loan) String() string {
	fields := []string{
		aliasMark, "managed=" + l.managed,
		"index=" + strconv.FormatUint(uint64(l.index), 10),
		"wiphy=" + strconv.FormatUint(uint64(l.wiphy), 10),
		"owner=" + l.owner,
	}
	for _, id := range l.p2p {
		fields = append(fields, "p2p="+strconv.FormatUint(id, 10))
	}
	return strings.Join(fields, " ")
}

// parseLoan reads an alias. ok is false for one Seed did not write.
func parseLoan(alias string) (loan, bool) {
	fields := strings.Fields(alias)
	if len(fields) == 0 || fields[0] != aliasMark {
		return loan{}, false
	}
	var l loan
	for _, field := range fields[1:] {
		key, value, _ := strings.Cut(field, "=")
		var err error
		switch key {
		case "managed":
			l.managed = value
		case "index":
			l.index, err = parseIndex(value)
		case "wiphy":
			l.wiphy, err = parseIndex(value)
		case "owner":
			l.owner = value
		case "p2p":
			var id uint64
			id, err = strconv.ParseUint(value, 10, 64)
			l.p2p = append(l.p2p, id)
		}
		if err != nil {
			return loan{}, false
		}
	}
	return l, l.managed != "" && l.index != 0
}

// parseIndex refuses a number above what the kernel gives an interface or radio:
// as an int it could name something else.
func parseIndex(value string) (uint32, error) {
	n, err := strconv.ParseUint(value, 10, 32)
	if err != nil {
		return 0, err
	}
	if n > math.MaxInt32 {
		return 0, strconv.ErrRange
	}
	return uint32(n), nil
}
