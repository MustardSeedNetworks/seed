// SPDX-License-Identifier: BUSL-1.1

package addresshelper

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
)

const (
	// notesDir is the helper's own directory, gone after a restart. It has the
	// lock, and a note while an interface is on its way back.
	notesDir   = "/run/seed-interface"
	noteBack   = ".back"
	noteSystem = ".system" // the system's configuration changed

	settleTimeout = 15 * time.Second
	settlePoll    = 200 * time.Millisecond
	// endPoll is short: a timer of the program stops while the computer sleeps.
	endPoll = time.Second

	checkTimer = "seed-interface-check.timer"
	checkPath  = "seed-interface-check.path"
)

func revertService(iface string) string { return "seed-interface-revert@" + iface + ".service" }

// Helper changes addresses. [New] has everything from the computer; tests give
// it a directory and answers of their own.
type Helper struct {
	// Run starts one of the system's programs and returns its output.
	Run func(ctx context.Context, name string, args ...string) (string, error)
	// Index is the interface's, false without one of that name.
	Index func(iface string) (int, bool)
	// Hardware is the interface's permanent address, empty without one.
	Hardware func(iface string) (string, error)
	// HasAddress reports whether the kernel has the address on the interface, or
	// any IPv4 address if it is not valid.
	HasAddress func(iface string, address netip.Addr) bool
	// Metric is for a new default route, so that it stays behind those of other
	// interfaces. It is nil without any.
	Metric func(iface string) (*int, error)
	// Place is one that keeps the interface's default route before or behind
	// the others, for NetworkManager. Nil leaves it to that.
	Place func(iface string) (*int, error)
	// OwnMetric is the interface's present default route's, nil without one.
	OwnMetric func(iface string) (*int, error)
	// Approved reads the administrator's approvals.
	Approved func(iface string) (bool, error)
	// Wait is the time until the second look at the system's configuration.
	Wait func(ctx context.Context)
	// Uptime is the time since the computer started, sleep included. A trial ends by
	// it: no reload of systemd moves it, and nobody can set it.
	Uptime func() (time.Duration, error)

	prefix string // before every path, for tests
	owner  int    // of the managers' directories
}

// places are where a manager reads the helper's file.
type places struct {
	trial, kept string
	// aside has the kept file during a trial, where the manager would prefer it.
	aside string
	mode  os.FileMode
}

type manager interface {
	unit() string
	places() places
	// render is the text of the helper's file for a request.
	render(ctx context.Context, r ifaddress.Request, marks map[string]string) (string, error)
	// reload has the manager read its files again, for an interface that is gone.
	reload(ctx context.Context) error
	// load applies the helper's file at path.
	load(ctx context.Context, path string) error
	// restore applies what is there without the file that was removed.
	restore(ctx context.Context, was file) error
	renew(ctx context.Context) error
	// onDHCP reports whether the system's own configuration uses DHCP.
	onDHCP(ctx context.Context) (bool, error)
	// kept is told that the helper's file is in its other place now. It must not
	// touch the connection.
	kept(ctx context.Context)
	// changed answers why the helper's file has to go, empty if it stays.
	changed(ctx context.Context, own file) (string, error)
}

func (h Helper) path(path string) string { return filepath.Join(h.prefix, path) }

func (h Helper) inside(path string) string { return strings.TrimPrefix(path, h.prefix) }

// readSystem reads a file that belongs to the managers' directories' owner.
func (h Helper) readSystem(path string) (string, error) {
	dir, err := h.openFolder(filepath.Dir(path), false)
	if err != nil {
		return "", err
	}
	defer dir.close()
	name := filepath.Base(path)
	info, err := dir.root.Lstat(name)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || !h.owns(info) {
		return "", fmt.Errorf("%w: %s", errNotRoots, path)
	}
	text, err := dir.root.ReadFile(name)
	return string(text), err
}

func (h Helper) fields(path string) (map[string]string, error) {
	opened, err := os.Open(h.path(path))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = opened.Close() }()
	fields := map[string]string{}
	lines := bufio.NewScanner(opened)
	for lines.Scan() {
		if key, value, ok := strings.Cut(lines.Text(), "="); ok {
			fields[key] = value
		}
	}
	return fields, lines.Err()
}

// managerOf is the manager that runs the interface now.
func (h Helper) managerOf(ctx context.Context, iface string) (manager, error) {
	index, ok := h.Index(iface)
	if !ok {
		return nil, ifaddress.ErrNotFound
	}
	if found, runs, err := h.nmOf(ctx, iface); err != nil || runs {
		return found, err
	}
	found, runs, err := h.networkdOf(iface, index)
	if err != nil {
		return nil, err
	}
	if !runs {
		return nil, ifaddress.ErrNoManager
	}
	return found, nil
}

// writerOf is the manager that a file of the helper was written for.
func (h Helper) writerOf(own file) manager {
	iface := own.marks[markInterface]
	if strings.HasSuffix(own.path, nmSuffix) {
		return nm{h: h, iface: iface, uuid: ownUUID(iface)}
	}
	return networkd{h: h, iface: iface, base: own.marks[markSource]}
}

// Do carries out one request, one at a time on the computer. The error is for
// the journal; the reply has only its code.
func (h Helper) Do(ctx context.Context, r ifaddress.Request) (ifaddress.Reply, error) {
	gone, refused := h.before(ctx, r)
	unlock, err := h.lock()
	if err != nil {
		return ifaddress.Reply{Code: codeOf(err)}, err
	}
	defer unlock()
	switch {
	case refused != nil:
		err = refused
	case gone && r.Op == ifaddress.Keep:
		err = ifaddress.ErrSystemChanged
	default:
		err = h.do(ctx, r)
	}
	state, stateErr := h.state(r.Interface)
	if r.Op == ifaddress.Status && !state.OnTrial {
		state.NoStatic = h.refusal(ctx, r.Interface, ifaddress.Set)
		state.NoDHCP = h.refusal(ctx, r.Interface, ifaddress.DHCP)
	}
	err = errors.Join(err, stateErr)
	return ifaddress.Reply{Code: codeOf(err), State: state}, err
}

// refusal is what would stop a change, found out without making it.
func (h Helper) refusal(ctx context.Context, iface string, op ifaddress.Op) ifaddress.CodeError {
	m, err := h.managerOf(ctx, iface)
	if err != nil {
		return codeOf(err)
	}
	if op == ifaddress.DHCP {
		if dhcp, dhcpErr := m.onDHCP(ctx); dhcp || dhcpErr != nil {
			return codeOf(dhcpErr)
		}
	}
	_, err = m.render(ctx, ifaddress.Request{Op: op, Interface: iface}, map[string]string{})
	return codeOf(err)
}

// before refuses an interface that is not approved, and takes away first what
// the system's configuration rules out by now.
func (h Helper) before(ctx context.Context, r ifaddress.Request) (bool, error) {
	if r.Op == ifaddress.Status {
		return false, nil
	}
	if approved, err := h.Approved(r.Interface); err != nil {
		return false, err
	} else if !approved {
		return false, ifaddress.ErrNotApproved
	}
	if r.Op == ifaddress.End || r.Op == ifaddress.Reset {
		return false, nil
	}
	removed, err := h.check(ctx, []string{r.Interface})
	if errors.Is(err, ifaddress.ErrNoAddress) {
		err = nil // a new address is what helps
	}
	return len(removed) > 0, err
}

func codeOf(err error) ifaddress.CodeError {
	if err == nil {
		return ""
	}
	code := ifaddress.ErrFailed
	_ = errors.As(err, &code)
	return code
}

func (h Helper) do(ctx context.Context, r ifaddress.Request) error {
	switch r.Op {
	case ifaddress.Set:
		return h.change(ctx, r)
	case ifaddress.DHCP:
		return h.useDHCP(ctx, r)
	case ifaddress.Keep:
		return h.keep(ctx, r)
	case ifaddress.End:
		return h.end(ctx, r.Interface)
	case ifaddress.Reset:
		return h.reset(ctx, r.Interface)
	case ifaddress.Renew:
		m, err := h.managerOf(ctx, r.Interface)
		if err != nil {
			return err
		}
		return m.renew(ctx)
	case ifaddress.Status:
	}
	return nil
}

// useDHCP goes back to the system's configuration where that uses DHCP.
func (h Helper) useDHCP(ctx context.Context, r ifaddress.Request) error {
	if err := h.free(ctx, r.Interface); err != nil {
		return err
	}
	m, err := h.managerOf(ctx, r.Interface)
	if err != nil {
		return err
	}
	dhcp, err := m.onDHCP(ctx)
	if err != nil {
		return err
	}
	if !dhcp {
		return h.change(ctx, r)
	}
	return h.reset(ctx, r.Interface)
}

// free refuses a change during a trial, and first ends one that is still on its
// way back.
func (h Helper) free(ctx context.Context, iface string) error {
	trial, _ := h.trial(iface)
	if trial != nil {
		return ifaddress.ErrTrialRunning
	}
	err := h.finish(ctx, iface)
	if errors.Is(err, ifaddress.ErrNoAddress) {
		return nil // a new address is what helps
	}
	return err
}

// trial is the interface's file on trial, nil without one.
func (h Helper) trial(iface string) (*file, error) {
	found, err := h.ours(iface)
	if i := slices.IndexFunc(found, file.onTrial); i >= 0 {
		return &found[i], err
	}
	return nil, err
}

// change puts the request on trial. The service that goes back starts first and
// waits for the lock, so that nothing stays if the helper is cut off.
func (h Helper) change(ctx context.Context, r ifaddress.Request) error {
	if err := h.free(ctx, r.Interface); err != nil {
		return err
	}
	m, err := h.managerOf(ctx, r.Interface)
	if err != nil {
		return err
	}
	// A trial that cannot be read may be running, and must not get more time.
	if _, err = h.read(m.places().trial); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	hardware, err := h.Hardware(r.Interface)
	if err != nil {
		return err
	}
	marks := map[string]string{markInterface: r.Interface, markHardware: hardware, markAddress: onDHCP}
	if r.Op == ifaddress.Set {
		marks[markAddress] = r.Address.String()
	}
	now, err := h.Uptime()
	if err != nil {
		return err
	}
	marks[markEnds] = (now + ifaddress.Trial).String()
	text, err := m.render(ctx, r, marks)
	if err != nil {
		return err
	}
	if err = h.removeNote(r.Interface, noteSystem); err != nil {
		return err
	}
	if _, err = h.Run(ctx, "systemctl", "restart", revertService(r.Interface)); err != nil {
		return err
	}
	if err = h.apply(ctx, m, r, text); err != nil {
		return h.undone(ctx, r.Interface, err)
	}
	h.watch(ctx, true)
	return nil
}

func (h Helper) apply(ctx context.Context, m manager, r ifaddress.Request, text string) error {
	at := m.places()
	if err := h.write(at.trial, text, at.mode); err != nil {
		return err
	}
	if at.aside != "" {
		if err := h.rename(at.kept, at.aside); err != nil {
			return err
		}
	}
	if err := m.load(ctx, at.trial); err != nil {
		return err
	}
	if r.Op != ifaddress.Set {
		return nil
	}
	return h.settle(ctx, r.Interface, r.Address.Addr())
}

func (h Helper) settle(ctx context.Context, iface string, address netip.Addr) error {
	what := "no address"
	if address.IsValid() {
		what = "not " + address.String()
	}
	return waitFor(ctx, iface+" has "+what, func() bool { return h.HasAddress(iface, address) })
}

// waitFor fails with otherwise if it takes too long.
func waitFor(ctx context.Context, otherwise string, there func() bool) error {
	ctx, cancel := context.WithTimeout(ctx, settleTimeout)
	defer cancel()
	for !there() {
		select {
		case <-ctx.Done():
			return fmt.Errorf("%s after %s", otherwise, settleTimeout)
		case <-time.After(settlePoll):
		}
	}
	return nil
}

func (h Helper) undone(ctx context.Context, iface string, cause error) error {
	err := h.back(ctx, iface)
	if err != nil && !errors.Is(err, ifaddress.ErrNoAddress) {
		return errors.Join(fmt.Errorf("%w: %w; going back: %w", ifaddress.ErrFailed, cause, err), h.again(ctx, iface))
	}
	return errors.Join(ifaddress.ErrUndone, cause, err)
}

// keep moves the trial from /run to /etc. The connection stays up.
func (h Helper) keep(ctx context.Context, r ifaddress.Request) error {
	trial, _ := h.trial(r.Interface)
	switch {
	case trial == nil || addressOf(*trial) != r.Address:
		return ifaddress.ErrNoTrial
	case trial.marks[markHardware] == "":
		return ifaddress.ErrNoHardware
	case r.Address.IsValid() && !h.HasAddress(r.Interface, r.Address.Addr()):
		return fmt.Errorf("%s does not have %s", r.Interface, r.Address)
	}
	m := h.writerOf(*trial)
	at := m.places()
	if err := h.write(at.kept, withoutEnd(trial.text), at.mode); err != nil {
		return err
	}
	if at.aside != "" {
		if err := h.remove(at.aside); err != nil {
			return err
		}
	}
	if err := h.remove(at.trial); err != nil {
		return err
	}
	m.kept(ctx)
	h.watch(ctx, true)
	return nil
}

// Back waits for the end of a trial and goes back, unless it was kept or ended
// before; then it reports false. seed-interface-revert@.service calls it again
// until there is no error.
func (h Helper) Back(ctx context.Context, iface string) (bool, error) {
	for {
		left, went, err := h.backWhenOver(ctx, iface)
		if left == 0 {
			return went, err
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(min(left, endPoll)):
		}
	}
}

// backWhenOver answers how long the trial still runs, or goes back. One that is on
// its way back already does not wait.
func (h Helper) backWhenOver(ctx context.Context, iface string) (time.Duration, bool, error) {
	unlock, err := h.lock()
	if err != nil {
		return 0, false, err
	}
	defer unlock()
	trial, _ := h.trial(iface)
	_, notedErr := h.readNote(iface, noteBack)
	noted := !errors.Is(notedErr, fs.ErrNotExist)
	if trial != nil && !noted {
		if left := h.left(*trial); left > 0 {
			return left, false, nil
		}
	}
	return 0, trial != nil || noted, h.back(ctx, iface)
}

// back takes the trial away and applies what was there before. A note says what
// is still to be applied, should the manager not answer.
func (h Helper) back(ctx context.Context, iface string) error {
	if noted, err := h.readNote(iface, noteBack); err == nil && noted.marks[markReset] != "" {
		return h.finish(ctx, iface)
	}
	trial, unread := h.trial(iface)
	if trial == nil {
		return errors.Join(h.finish(ctx, iface), unread)
	}
	return h.takeAway(ctx, *trial, []file{*trial}, trial.marks)
}

// end is back for someone who does not wait for the end. With nothing on trial any
// more it refuses, so a kept address stays. Only a reset that was cut off it finishes.
func (h Helper) end(ctx context.Context, iface string) error {
	trial, unread := h.trial(iface)
	if trial == nil {
		if _, err := h.readNote(iface, noteBack); errors.Is(err, fs.ErrNotExist) {
			return cmp.Or(unread, error(ifaddress.ErrNoTrial))
		}
	}
	err := h.back(ctx, iface)
	if err != nil && !errors.Is(err, ifaddress.ErrNoAddress) {
		return errors.Join(err, h.again(ctx, iface))
	}
	return err
}

// takeAway removes files of the helper and applies the rest. was is the one
// that the manager is told about. With /run full the note fits only once the
// files are gone.
func (h Helper) takeAway(ctx context.Context, was file, files []file, note map[string]string) error {
	iface := was.marks[markInterface]
	noted := h.note(iface, noteBack, note, was.path)
	if was.onTrial() {
		if _, err := h.unaside(h.writerOf(was).places()); err != nil {
			return err
		}
	}
	for _, own := range files {
		if err := h.remove(own.path); err != nil {
			return err
		}
	}
	if noted != nil {
		noted = h.note(iface, noteBack, note, was.path)
	}
	if err := h.restore(ctx, was); err != nil {
		return errors.Join(err, noted)
	}
	return nil
}

// finish applies the interface's configuration if a note asks for it.
func (h Helper) finish(ctx context.Context, iface string) error {
	was, err := h.readNote(iface, noteBack)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if was.marks[markReset] != "" {
		left, _ := h.ours(iface)
		for _, own := range left {
			if err = h.remove(own.path); err != nil {
				return err
			}
		}
	}
	return h.restore(ctx, was)
}

// restore has the manager apply what is there without the file that is gone.
func (h Helper) restore(ctx context.Context, was file) error {
	iface := was.marks[markInterface]
	m := h.writerOf(was)
	runs, err := h.runs(ctx, m)
	if err != nil {
		return err
	}
	if runs {
		if _, there := h.Index(iface); there {
			err = m.restore(ctx, was)
		} else {
			err = m.reload(ctx)
		}
		if err != nil && !errors.Is(err, ifaddress.ErrNoAddress) {
			return err
		}
	}
	return errors.Join(err, h.removeNote(iface, noteBack))
}

// runs reports whether the manager's service is up, or on its way. One that is
// not, as at the start of the computer, reads the files once it starts.
func (h Helper) runs(ctx context.Context, m manager) (bool, error) {
	out, err := h.Run(ctx, "systemctl", "show", "--value", "-p", "ActiveState", m.unit())
	state := strings.TrimSpace(out)
	return state != "inactive" && state != "failed", err
}

// Reset takes away what Seed set on the interface, on trial or kept. It needs
// neither the interface nor an approval.
func (h Helper) Reset(ctx context.Context, iface string) error {
	unlock, err := h.lock()
	if err != nil {
		return err
	}
	defer unlock()
	return h.reset(ctx, iface)
}

func (h Helper) reset(ctx context.Context, iface string) error {
	found, unread := h.ours(iface)
	if len(found) == 0 {
		return errors.Join(h.finish(ctx, iface), unread)
	}
	// Should the helper be stopped on the way, the service finishes this.
	if err := h.again(ctx, iface); err != nil {
		return err
	}
	// The kept file, if there is one, sorts before the trial's. It goes first, so
	// that the service can finish without a note, and the note is about it: then none
	// is left for the manager to go back to. The address is the one that goes.
	slices.SortFunc(found, func(a, b file) int { return strings.Compare(a.path, b.path) })
	last := found[0]
	last.marks[markAddress] = found[len(found)-1].marks[markAddress]
	note := maps.Clone(last.marks)
	note[markReset] = "yes"
	err := h.takeAway(ctx, last, found, note)
	if err != nil && !errors.Is(err, ifaddress.ErrNoAddress) {
		return errors.Join(err, h.again(ctx, iface))
	}
	return errors.Join(err, h.removeNote(iface, noteSystem), unread)
}

// again has systemd go back until it works. At the start of the computer systemd
// does that later, so nothing here waits for it.
func (h Helper) again(ctx context.Context, iface string) error {
	_, err := h.Run(ctx, "systemctl", "--no-block", "restart", revertService(iface))
	return err
}

// Interfaces are those with an address from Seed, or on their way back from one.
// With an error there may be more.
func (h Helper) Interfaces() ([]string, error) {
	found, err := h.ours("")
	names := make([]string, 0, len(found))
	for _, own := range found {
		names = append(names, own.marks[markInterface])
	}
	notes, globErr := filepath.Glob(h.path(notesDir + "/*" + noteBack))
	for _, note := range notes {
		if name := strings.TrimSuffix(filepath.Base(note), noteBack); ifapproval.CheckLinuxName(name) == nil {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names), errors.Join(err, globErr)
}

// Removed is an address that Check took away, and why.
type Removed struct{ Interface, Reason string }

// Check takes away what the system's own configuration rules out by now, and
// finishes what was cut off. The first error is about files that could be the
// helper's and that it leaves alone.
func (h Helper) Check(ctx context.Context) ([]Removed, error, error) {
	names, unread := h.Interfaces()
	removed, err := h.check(ctx, names)
	left, _ := h.Interfaces()
	h.watch(ctx, len(left) > 0 || unread != nil)
	return removed, unread, err
}

// check looks twice, some seconds apart: while somebody writes the system's
// configuration, it is incomplete. Nothing waits for the lock meanwhile.
func (h Helper) check(ctx context.Context, names []string) ([]Removed, error) {
	ruledOut, failed := h.look(ctx, names)
	if len(ruledOut) == 0 {
		return nil, failed
	}
	h.Wait(ctx)
	unlock, err := h.lock()
	if err != nil {
		return nil, errors.Join(failed, err)
	}
	defer unlock()
	var removed []Removed
	for _, name := range ruledOut {
		own, reason, reasonErr := h.ruledOut(ctx, name)
		failed = errors.Join(failed, reasonErr)
		if reason == "" {
			continue
		}
		failed = errors.Join(failed, h.reset(ctx, name), h.note(name, noteSystem, own.marks, own.path))
		removed = append(removed, Removed{name, reason})
	}
	return removed, failed
}

// look is the first look. It also finishes what was cut off.
func (h Helper) look(ctx context.Context, names []string) ([]string, error) {
	unlock, err := h.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	var ruledOut []string
	var failed error
	for _, name := range names {
		failed = errors.Join(failed, h.tidy(ctx, name))
		_, reason, reasonErr := h.ruledOut(ctx, name)
		failed = errors.Join(failed, reasonErr)
		if reason != "" {
			ruledOut = append(ruledOut, name)
		}
	}
	return ruledOut, failed
}

// tidy finishes what a helper that was stopped left behind, and sees to it that
// the service waits for the end of a trial.
func (h Helper) tidy(ctx context.Context, iface string) error {
	if err := h.finish(ctx, iface); err != nil {
		return err
	}
	found, _ := h.ours(iface)
	if len(found) == 0 {
		return nil
	}
	if slices.ContainsFunc(found, file.onTrial) {
		return h.again(ctx, iface)
	}
	m := h.writerOf(found[0])
	moved, err := h.unaside(m.places())
	if err != nil || !moved {
		return err
	}
	if runs, runsErr := h.runs(ctx, m); runsErr != nil || !runs {
		return runsErr
	}
	return m.reload(ctx)
}

// ruledOut answers which file of the interface has to go, and why. The reason is
// empty if none has to.
func (h Helper) ruledOut(ctx context.Context, iface string) (file, string, error) {
	if _, there := h.Index(iface); !there {
		return file{}, "", nil
	}
	found, _ := h.ours(iface)
	for _, own := range found {
		if reason, err := h.changed(ctx, own); reason != "" || err != nil {
			return own, reason, err
		}
	}
	return file{}, "", nil
}

// unaside puts a kept file back in its place when a trial is over, and reports
// whether it did. With a file in that place, keep was cut off right after it
// wrote the new one, so that one is the good one.
func (h Helper) unaside(at places) (bool, error) {
	if at.aside == "" {
		return false, nil
	}
	if _, err := h.read(at.aside); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if _, err := h.read(at.kept); err == nil {
		return false, h.remove(at.aside)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	return true, h.rename(at.aside, at.kept)
}

func (h Helper) changed(ctx context.Context, own file) (string, error) {
	iface := own.marks[markInterface]
	m, err := h.managerOf(ctx, iface)
	if errors.Is(err, ifaddress.ErrNoManager) {
		// None runs yet at the start of the computer: the files alone decide. The
		// name may still be another card's, until udev has given all of them out.
		return h.writerOf(own).changed(ctx, own)
	}
	if err != nil {
		return "", err
	}
	if noted := own.marks[markHardware]; noted != "" {
		hardware, hardwareErr := h.Hardware(iface)
		if hardwareErr != nil {
			return "", hardwareErr
		}
		if hardware != noted {
			return "another network card has the name now", nil
		}
	}
	if strings.HasSuffix(own.path, nmSuffix) != strings.HasSuffix(m.places().kept, nmSuffix) {
		return "another network manager runs the interface now", nil
	}
	return m.changed(ctx, own)
}

// watch turns the regular check on or off. Without it a change is noticed at
// the next request or start, so a failure is no reason to undo anything.
func (h Helper) watch(ctx context.Context, on bool) {
	verb := "stop"
	if on {
		verb = "start"
	}
	_, _ = h.Run(ctx, "systemctl", "--no-block", verb, checkTimer, checkPath)
}

func (h Helper) state(iface string) (ifaddress.State, error) {
	var state ifaddress.State
	// What cannot be read is reported by the check and by reset.
	found, _ := h.ours(iface)
	if _, there := h.Index(iface); there {
		hardware, hardwareErr := h.Hardware(iface)
		if hardwareErr != nil {
			return state, hardwareErr
		}
		state.CanKeep = hardware != ""
	}
	for _, own := range found {
		if own.onTrial() {
			state.OnTrial, state.Kept, state.Address = true, false, addressOf(own)
			state.SecondsLeft = int(h.left(own) / time.Second)
			return state, nil
		}
		state.Kept, state.Address = true, addressOf(own)
	}
	if _, err := h.readNote(iface, noteBack); err == nil {
		state.OnTrial = true
	}
	if _, err := h.readNote(iface, noteSystem); err == nil {
		state.Removed = true
	}
	return state, nil
}

// addressOf is the fixed address of the helper's file, not valid for DHCP.
func addressOf(own file) netip.Prefix {
	address, _ := netip.ParsePrefix(own.marks[markAddress])
	return address
}
