package wificapture

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"
)

const (
	// maxFailures starts or captures that failed within failureWindow end the
	// capture for good: each one cuts the card off its network.
	maxFailures   = 3
	failureWindow = 10 * time.Minute
	// maxInterrupted is how many captures in a row something else may cut short.
	maxInterrupted = 3
	// longRun is how long a capture runs before an interruption begins a new count.
	longRun = 24 * time.Hour
	// retryPause is the wait between a capture that failed and the next try.
	retryPause = 5 * time.Second
	// uplinkWait is how long a resumed capture waits for the host to have
	// another way to its network: after a boot the cable's address comes later.
	uplinkWait = 2 * time.Minute
	uplinkPoll = 2 * time.Second
	// startWait bounds taking a card, which needs about a second.
	startWait = 30 * time.Second
	// checkEvery is how often a capture asks whether it may go on, and an idle
	// controller sees to what is left to do.
	checkEvery = 5 * time.Second
	// storeLimit bounds each read and write of what is wanted.
	storeLimit = 10 * time.Second
)

// ErrAlreadyOn means another card is capturing.
var ErrAlreadyOn = errors.New("a Wi-Fi capture is already running on another card")

// ErrTooSlow means a start was given up after startWait. The card is back,
// unless the error is ErrNotGivenBack as well.
var ErrTooSlow = errors.New("taking the Wi-Fi card took too long")

// ErrNotSaved means the capture is off, and would come back if Seed restarted
// now. The controller keeps trying to save it.
var ErrNotSaved = errors.New("the end of the Wi-Fi capture was not saved")

// State is what the capture is doing.
type State string

// The states.
const (
	StateOff     State = "off"
	StateWaiting State = "waiting"
	StateOn      State = "on"
)

// Problem is why a capture that should be on is off, or what is left to do.
type Problem string

// The problems.
const (
	ProblemNone Problem = ""
	// ProblemUplink means the card is the host's own way to its network.
	ProblemUplink Problem = "uplink"
	// ProblemNoRoute means the host has no other way to a network that Seed can see.
	ProblemNoRoute Problem = "no_route"
	// ProblemNotApproved means the card is no longer approved for Seed.
	ProblemNotApproved Problem = "not_approved"
	// ProblemUnlicensed means the license does not include a capture.
	ProblemUnlicensed Problem = "unlicensed"
	// ProblemGaveUp means the capture failed maxFailures times in a short while.
	ProblemGaveUp Problem = "gave_up"
	// ProblemSwitchedOn means something else, as NetworkManager or a person, switched
	// the card on during maxInterrupted captures in a row, and ProblemRadioBusy that
	// it used the radio in another way in the last of them.
	ProblemSwitchedOn Problem = "switched_on"
	ProblemRadioBusy  Problem = "radio_busy"
	// ProblemConnected means the card is on a network, or joining one.
	ProblemConnected Problem = "connected"
	// ProblemRemoved means someone took the radio back, with `seed interface
	// restore-wifi` or by hand.
	ProblemRemoved Problem = "removed"
	// ProblemNotGivenBack means the card is still off its network.
	ProblemNotGivenBack Problem = "not_given_back"
)

// Status is the capture as the Wi-Fi page shows it. Card is the one capturing,
// or the one the Problem is about. Command gives back a card with
// ProblemNotGivenBack.
type Status struct {
	State   State
	Card    string
	Problem Problem
	Command string
}

// Wanted is what outlives a restart: the card the operator started a capture
// on, or none, how many captures something else has cut short since, and when it
// last failed. A start counts as failed until it has
// lasted, so one that takes the daemon or the host down with it does too. Ended
// is why there is none, until the next start.
type Wanted struct {
	Card        string      `json:"card"`
	Interrupted int         `json:"interrupted,omitempty"`
	Failures    []time.Time `json:"failures,omitempty"`
	Ended       Ended       `json:"ended,omitzero"`
}

// Ended is a capture that Seed ended for good.
type Ended struct {
	Card    string  `json:"card"`
	Problem Problem `json:"problem"`
}

func (e Ended) status() Status { return Status{State: StateOff, Card: e.Card, Problem: e.Problem} }

func (w Wanted) gaveUp() bool {
	n := len(w.Failures)
	return n >= maxFailures && w.Failures[n-1].Sub(w.Failures[n-maxFailures]) < failureWindow
}

// Store keeps Wanted.
type Store interface {
	Load(ctx context.Context) (Wanted, error)
	Save(ctx context.Context, w Wanted) error
}

// Host is what a Controller asks the rest of Seed.
type Host struct {
	Store Store
	// Allowed reports why Seed may not capture on card now, if it may not.
	Allowed func(card string) Problem
	Uplink  func(card string) (Uplink, error)
	WaysOut func(card string) (WaysOut, error)
	// Owed is the command that gives card back after a capture on it, or "" when
	// it is back.
	Owed func(card string) string
	// GivenBack records that card went back just now, and Rest is how much longer it
	// is then not to be taken.
	GivenBack func(card string)
	Rest      func(card string) time.Duration
	// PutBack tries again to give card back.
	PutBack func(ctx context.Context, card string) error
	// Ended records that a wanted capture on card went off, or stays off, with
	// nobody asking.
	Ended func(ctx context.Context, card string, why Problem)
}

// endedError ends a capture that may not go on.
type endedError Problem

func (e endedError) Error() string { return "the Wi-Fi capture may not go on: " + string(e) }

// Controller turns a capture on and off. Run is its worker; Start and Stop
// answer once the card has been taken or given back.
type Controller struct {
	capture *Capture
	host    Host
	log     *slog.Logger
	starts  chan start

	change sync.Mutex // one Start or Stop at a time

	keep    sync.Mutex // held while the store is written
	wanted  Wanted
	unsaved bool // the store still has a capture that was stopped

	mu     sync.Mutex // never held while something else is asked
	status Status
	cancel context.CancelFunc // ends the work in progress; nil when idle
	idle   chan struct{}      // closed when that work has ended
}

type start struct {
	card  string
	reply chan error
}

// NewController returns a Controller that is off.
func NewController(c *Capture, host Host) *Controller {
	return &Controller{
		capture: c, host: host, log: c.log,
		starts: make(chan start), status: Status{State: StateOff},
	}
}

// Status is what the capture is doing now.
func (c *Controller) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.status
}

// Start captures on card until Stop, across restarts of Seed. It returns once
// the card is taken, or could not be and is back on its network. The caller has
// checked that the operator can still reach Seed without it.
func (c *Controller) Start(ctx context.Context, card string) error {
	c.change.Lock()
	defer c.change.Unlock()
	if now := c.Status(); now.State == StateOn {
		if now.Card == card {
			return nil
		}
		return ErrAlreadyOn
	}
	if err := c.halt(ctx); err != nil {
		return err
	}
	late := time.NewTimer(startWait)
	defer late.Stop()
	req := start{card: card, reply: make(chan error, 1)}
	select {
	case c.starts <- req:
	case <-late.C:
		return ErrTooSlow
	case <-ctx.Done():
		return fmt.Errorf("start the Wi-Fi capture: %w", ctx.Err())
	}
	select {
	case err := <-req.reply:
		return err
	case <-late.C:
	}
	<-c.end() // whatever became of ctx: the start may not outlive this answer
	err := <-req.reply
	if err == nil {
		// It began just as the time ran out, and was ended again.
		err = errors.Join(ErrCutOff, c.forget(ctx, Ended{}))
		if c.Status().Problem == ProblemNotGivenBack {
			err = errors.Join(ErrNotGivenBack, err)
		}
	}
	return errors.Join(ErrTooSlow, err)
}

// Stop ends the capture and returns once the card is back on its network. A
// card that was not given back before is tried again.
func (c *Controller) Stop(ctx context.Context) error {
	c.change.Lock()
	defer c.change.Unlock()
	if err := c.halt(ctx); err != nil {
		return err
	}
	saved := c.forget(ctx, Ended{})
	if now := c.Status(); now.Problem == ProblemNotGivenBack {
		if err := c.host.PutBack(ctx, now.Card); err != nil {
			c.notGivenBack(now.Card)
			return errors.Join(ErrNotGivenBack, err, saved)
		}
	}
	c.set(Status{State: StateOff})
	return saved
}

// Run captures whenever a capture is wanted, until ctx ends. A capture that
// was on when Seed stopped comes back only if the host has another way to its
// network.
func (c *Controller) Run(ctx context.Context) error {
	c.set(Status{State: StateOff})
	tick := time.NewTicker(checkEvery)
	defer tick.Stop()
	loaded := c.load(ctx)
	if loaded == nil {
		c.work(ctx, nil)
	} else {
		c.log.ErrorContext(ctx, "the stored Wi-Fi capture cannot be read; Seed keeps trying", "error", loaded)
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case req := <-c.starts:
			loaded = nil
			c.work(ctx, &req)
		case <-tick.C:
			if loaded == nil {
				c.tidy(ctx)
			} else if loaded = c.load(ctx); loaded == nil {
				c.work(ctx, nil)
			}
		}
	}
}

// load reads what was on when Seed stopped, unless a Stop since made that off.
func (c *Controller) load(ctx context.Context) error {
	c.keep.Lock()
	defer c.keep.Unlock()
	if c.unsaved {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, storeLimit)
	defer cancel()
	w, err := c.host.Store.Load(ctx)
	if err != nil {
		return err
	}
	c.wanted = w
	if w.Card == "" {
		c.set(w.Ended.status())
	} else {
		// By now: the Seed that had it gave it back as it ended, or it is owed.
		c.host.GivenBack(w.Card)
	}
	return nil
}

// tidy saves a Stop that was not saved, and sees whether the operator gave back
// a card that Seed could not. Doing so ends the capture for good.
func (c *Controller) tidy(ctx context.Context) {
	c.keep.Lock()
	if c.unsaved {
		_ = c.store(ctx, c.wanted) // tried again at the next tick
	}
	c.keep.Unlock()

	now := c.Status()
	if now.Problem != ProblemNotGivenBack {
		return
	}
	if c.host.Owed(now.Card) != "" {
		return
	}
	ended := c.want().Ended
	if err := c.forget(ctx, ended); err != nil {
		c.log.WarnContext(ctx, "wifi monitor capture", "error", err)
	}
	c.set(ended.status())
}

// begin makes work that halt can end.
func (c *Controller) begin(ctx context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	idle := make(chan struct{})
	c.mu.Lock()
	c.cancel, c.idle = cancel, idle
	c.mu.Unlock()
	return ctx, func() {
		if ctx.Err() != nil {
			// Ended on purpose, so not a failure.
			c.lasted(ctx)
		}
		cancel()
		c.mu.Lock()
		c.cancel = nil
		c.mu.Unlock()
		close(idle)
	}
}

// work captures on the card in req, or on the wanted one, until it is stopped
// or there is no use going on.
func (c *Controller) work(ctx context.Context, req *start) {
	ctx, done := c.begin(ctx)
	defer done()
	if req != nil {
		before := c.Status()
		session, err := c.open(ctx, Wanted{Card: req.card})
		if err != nil {
			c.fail(ctx, req.card, err)
			if before.Problem == ProblemNotGivenBack && !errors.Is(err, ErrNotGivenBack) {
				c.set(before) // still true, whatever this start failed on
			}
			err = errors.Join(err, c.forget(ctx, Ended{}))
		}
		req.reply <- err
		if err != nil || !c.hold(ctx, session) {
			return
		}
	}
	for c.ready(ctx) {
		session, again := c.resume(ctx)
		if session != nil {
			again = c.hold(ctx, session)
		}
		if !again {
			return
		}
	}
}

// resume opens the wanted capture with no operator there. Without a session, it
// reports whether to try again, and has waited for that.
func (c *Controller) resume(ctx context.Context) (*Session, bool) {
	w := c.want()
	session, err := c.open(ctx, w)
	switch {
	case err == nil:
		return session, true
	case errors.Is(err, ErrReleased):
		// Not a failure: ready waits until the card may be taken.
		if err = c.save(ctx, w); err != nil {
			c.log.WarnContext(ctx, "wifi monitor capture: its state was not saved", "error", err)
		}
		return nil, sleep(ctx, uplinkPoll)
	}
	return nil, c.failAlone(ctx, w.Card, 0, err) && sleep(ctx, retryPause)
}

// open takes w's card. It counts a start as failed before it is tried, and
// records one that worked before anyone is told.
func (c *Controller) open(ctx context.Context, w Wanted) (*Session, error) {
	w.Failures = append(slices.Clone(w.Failures[max(0, len(w.Failures)-maxFailures+1):]), time.Now())
	if err := c.save(ctx, w); err != nil {
		return nil, fmt.Errorf("save the Wi-Fi capture: %w", err)
	}
	session, err := c.capture.Open(ctx, w.Card)
	if err != nil {
		return nil, err
	}
	c.set(Status{State: StateOn, Card: w.Card})
	c.log.InfoContext(ctx, "wifi monitor capture started", "iface", w.Card)
	return session, nil
}

// hold runs session to its end. It reports whether to try again: not once it
// was stopped, may not go on, or the card could not be given back.
func (c *Controller) hold(ctx context.Context, session *Session) bool {
	begun := time.Now()
	err := session.Run(ctx, c.check(ctx, session.card))
	if err == nil {
		c.set(Status{State: StateOff})
		c.log.InfoContext(ctx, "wifi monitor capture stopped", "iface", session.card)
		return false
	}
	return c.failAlone(ctx, session.card, time.Since(begun), err) && sleep(ctx, retryPause)
}

// check is what a capture on card asks every checkEvery: whether it is still
// allowed, and whether the host still has the ways to its network that it had
// without the card. A cable that was pulled is seen twice before it counts.
func (c *Controller) check(ctx context.Context, card string) func() error {
	begun := time.Now()
	var had WaysOut
	missed := 0
	return func() error {
		if time.Since(begun) >= failureWindow {
			c.lasted(ctx)
		}
		if problem := c.host.Allowed(card); problem != ProblemNone {
			return endedError(problem)
		}
		if now, err := c.host.WaysOut(card); err == nil && !had.lost(now) {
			had, missed = now, 0
		} else if err == nil {
			missed++
		}
		if missed > 1 {
			return endedError(ProblemUplink)
		}
		return nil
	}
}

// failAlone is fail with no operator there to be told, for a capture that ran so long.
func (c *Controller) failAlone(ctx context.Context, card string, ran time.Duration, err error) bool {
	switch {
	case errors.Is(err, ErrConnected):
		err = errors.Join(endedError(ProblemConnected), err)
	case errors.Is(err, ErrCardUp) && c.interrupted(ctx, ran):
		err = errors.Join(endedError(ProblemSwitchedOn), err)
	case errors.Is(err, ErrRadioBusy) && c.interrupted(ctx, ran):
		err = errors.Join(endedError(ProblemRadioBusy), err)
	}
	again := c.fail(ctx, card, err)
	if errors.Is(err, ErrNotGivenBack) && ctx.Err() == nil {
		c.host.Ended(ctx, card, ProblemNotGivenBack)
	}
	return again
}

// interrupted counts a capture that something else cut short, and reports whether
// that was the last one. Only a start by the operator or a long run begins the count
// anew, or Seed and a network service could take the card from each other without end.
func (c *Controller) interrupted(ctx context.Context, ran time.Duration) bool {
	w := c.want()
	if ran >= longRun {
		w.Interrupted = 0
	}
	w.Interrupted++
	if err := c.save(ctx, w); err != nil {
		c.log.WarnContext(ctx, "wifi monitor capture: its state was not saved", "error", err)
		c.keep.Lock()
		c.wanted = w
		c.keep.Unlock()
	}
	return w.Interrupted >= maxInterrupted
}

// fail records a start or a capture that failed, and reports whether another
// try makes sense.
func (c *Controller) fail(ctx context.Context, card string, err error) bool {
	c.log.WarnContext(ctx, "wifi monitor capture failed", "iface", card, "error", err)
	if ended, ok := errors.AsType[endedError](err); ok {
		c.drop(ctx, card, Problem(ended))
	}
	if errors.Is(err, ErrNotGivenBack) {
		c.notGivenBack(card)
		return false
	}
	if _, ended := errors.AsType[endedError](err); ended {
		return false
	}
	c.keep.Lock()
	if n := len(c.wanted.Failures); n > 0 {
		c.wanted.Failures = append(slices.Clone(c.wanted.Failures[:n-1]), time.Now())
	}
	c.keep.Unlock()
	c.set(Status{State: StateOff})
	return ctx.Err() == nil
}

func (c *Controller) notGivenBack(card string) {
	c.set(Status{State: StateOff, Card: card, Problem: ProblemNotGivenBack, Command: c.host.Owed(card)})
}

// ready reports whether the wanted capture may start without the operator
// there: that it still may at all, that the card is not still off from the last
// one and has rested since, and that the host reaches its network by another
// interface. It waits a while for all but the first.
func (c *Controller) ready(ctx context.Context) bool {
	for c.clear(ctx) {
		card := c.want().Card
		rest := c.host.Rest(card)
		if rest == 0 {
			return true
		}
		c.set(Status{State: StateWaiting, Card: card})
		if !sleep(ctx, rest) {
			return false
		}
	}
	return false
}

// clear is ready but for the rest.
func (c *Controller) clear(ctx context.Context) bool {
	w := c.want()
	switch {
	case w.Card == "" || ctx.Err() != nil:
		return false
	case w.gaveUp():
		return c.leaveOff(ctx, w.Card, ProblemGaveUp)
	}
	for until := time.Now().Add(uplinkWait); ; {
		if problem := c.host.Allowed(w.Card); problem != ProblemNone {
			return c.drop(ctx, w.Card, problem)
		}
		up, err := c.host.Uplink(w.Card)
		command := c.host.Owed(w.Card)
		switch late := !time.Now().Before(until); {
		case command != "":
			if c.Status().Problem != ProblemNotGivenBack {
				c.log.ErrorContext(ctx, "the last capture was cut short and left the Wi-Fi card down; "+
					"to bring it back, run `"+command+"`", "iface", w.Card)
			}
			c.set(Status{State: StateOff, Card: w.Card, Problem: ProblemNotGivenBack, Command: command})
			if late {
				c.host.Ended(ctx, w.Card, ProblemNotGivenBack)
				return false
			}
		case err == nil && up == UplinkElsewhere:
			return true
		case late && err == nil && up == UplinkCard:
			return c.leaveOff(ctx, w.Card, ProblemUplink)
		case late:
			c.log.WarnContext(ctx, "no other way to the network was found", "error", err)
			return c.leaveOff(ctx, w.Card, ProblemNoRoute)
		default:
			c.set(Status{State: StateWaiting, Card: w.Card})
		}
		if !sleep(ctx, uplinkPoll) {
			return false
		}
	}
}

// drop is leaveOff for good: once this problem is gone, the operator starts the
// capture again, not Seed.
func (c *Controller) drop(ctx context.Context, card string, problem Problem) bool {
	if err := c.forget(ctx, Ended{Card: card, Problem: problem}); err != nil {
		c.log.WarnContext(ctx, "wifi monitor capture", "error", err)
	}
	return c.leaveOff(ctx, card, problem)
}

func (c *Controller) leaveOff(ctx context.Context, card string, problem Problem) bool {
	c.log.WarnContext(ctx, "wifi monitor capture stays off", "iface", card, "reason", string(problem))
	c.set(Status{State: StateOff, Card: card, Problem: problem})
	c.host.Ended(ctx, card, problem)
	return false
}

func (c *Controller) want() Wanted {
	c.keep.Lock()
	defer c.keep.Unlock()
	return c.wanted
}

// lasted ends the count of failures.
func (c *Controller) lasted(ctx context.Context) {
	c.keep.Lock()
	defer c.keep.Unlock()
	if len(c.wanted.Failures) == 0 {
		return
	}
	if err := c.store(ctx, Wanted{Card: c.wanted.Card, Interrupted: c.wanted.Interrupted}); err != nil {
		c.log.WarnContext(ctx, "wifi monitor capture: its state was not saved", "error", err)
	}
}

func (c *Controller) save(ctx context.Context, w Wanted) error {
	c.keep.Lock()
	defer c.keep.Unlock()
	return c.store(ctx, w)
}

// store is save for a caller that holds keep.
func (c *Controller) store(ctx context.Context, w Wanted) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), storeLimit)
	defer cancel()
	if err := c.host.Store.Save(ctx, w); err != nil {
		return err
	}
	c.wanted, c.unsaved = w, false
	return nil
}

// forget turns the capture off for good, now and, once that is saved, after a
// restart. ended is why, if Seed did it.
func (c *Controller) forget(ctx context.Context, ended Ended) error {
	off := Wanted{Ended: ended}
	err := c.save(ctx, off)
	if err == nil {
		return nil
	}
	c.keep.Lock()
	defer c.keep.Unlock()
	c.wanted, c.unsaved = off, true
	return fmt.Errorf("%w: %w", ErrNotSaved, err)
}

func (c *Controller) set(s Status) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.status = s
}

// end ends the work in progress, if any. What it returns closes once the card
// is given back.
func (c *Controller) end() <-chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cancel == nil {
		idle := make(chan struct{})
		close(idle)
		return idle
	}
	c.cancel()
	return c.idle
}

// halt ends the work in progress and waits until the card is given back.
func (c *Controller) halt(ctx context.Context) error {
	select {
	case <-c.end():
		return nil
	case <-ctx.Done():
		return fmt.Errorf("stop the Wi-Fi capture: %w", ctx.Err())
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
