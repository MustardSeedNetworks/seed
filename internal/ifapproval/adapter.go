package ifapproval

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/MustardSeedNetworks/roots/pkg/ifpolicy"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// adapter is a network adapter of this computer, with the GUID Windows gave it
// when it was installed. Its name is only what it is called now.
type adapter struct{ name, guid string }

var (
	// ErrAdaptersUnreadable means Windows did not list the adapters, so nobody
	// can say which one a name means.
	ErrAdaptersUnreadable = errors.New("cannot list this computer's network adapters")

	// ErrNoAdapter is a name no adapter of this computer has.
	ErrNoAdapter = errors.New("no such network adapter")

	// ErrSameName means several adapters have the name, so it says none of them.
	ErrSameName = errors.New("several adapters have this name; rename one")

	// ErrNoGUID is an adapter Windows gave no GUID the file can hold.
	ErrNoGUID = errors.New("this adapter has no GUID to approve it by")

	// ErrSeveral means a name fits several approvals and only a GUID tells them
	// apart.
	ErrSeveral = errors.New("several approvals have this name")
)

// State says what an approval is worth now.
type State string

const (
	// Approved lets Seed use the interface.
	Approved State = "approved"
	// NotPresent is the approval of an adapter this computer does not have now.
	NotPresent State = "not present"
	// SameName is the approval of an adapter that shares its name with another.
	// It approves nothing while it does.
	SameName State = "same name"
	// NameOnly is a line without a GUID on Windows. It approves nothing.
	NameOnly State = "name only"
)

// Approval is one line of the approvals file.
type Approval struct {
	// Name is the interface's present name, or for one that is not present the
	// name it was approved under.
	Name string
	// GUID is the adapter's on Windows, and empty elsewhere.
	GUID  string
	State State
	line  string
}

// guidLine is a line of the approvals file on Windows: the adapter's GUID, and
// its name at the time for a person who reads the file.
var guidLine = regexp.MustCompile(`^(\{[0-9A-F]{8}(?:-[0-9A-F]{4}){3}-[0-9A-F]{12}\})(?: # (.*))?$`)

// parseGUIDLine is the GUID and the name of line, or no GUID for a line that
// holds a name only.
func parseGUIDLine(line string) (string, string) {
	if m := guidLine.FindStringSubmatch(line); m != nil {
		return m[1], m[2]
	}
	return "", line
}

func (a adapter) line() string {
	name := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, a.name))
	if name == "" {
		return a.guid
	}
	return a.guid + " # " + name
}

// guidCodec is the file's grammar on Windows. A line that holds only a name is
// read, so that one left from before does not spoil the file.
type guidCodec struct{ ifpolicy.Names }

func (c guidCodec) Parse(text string) (string, error) {
	if guid, _ := parseGUIDLine(text); guid == "" {
		return c.Names.Parse(text)
	}
	if strings.ContainsFunc(text, unicode.IsControl) {
		return "", fmt.Errorf("entry %q has a control character", text)
	}
	return text, nil
}

func (guidCodec) Interface(entry string) string {
	guid, name := parseGUIDLine(entry)
	if guid == "" {
		return name
	}
	return guid
}

func (c guidCodec) Validate(entries []string) error {
	seen := make([]string, 0, len(entries))
	for _, entry := range entries {
		seen = append(seen, c.Interface(entry))
	}
	return c.Names.Validate(seen)
}

// Transition keeps the line an adapter has, under whatever name.
func (c guidCodec) Transition(existing []string, entry string) ifpolicy.Approval[string] {
	for _, old := range existing {
		if c.Interface(old) == c.Interface(entry) {
			return ifpolicy.Approval[string]{Result: old}
		}
	}
	return ifpolicy.Approval[string]{Result: entry}
}

// Approvals is every approval in the file, with the names the interfaces have
// now.
func (s Store) Approvals() ([]Approval, error) {
	lines, err := s.Load()
	if err != nil || len(lines) == 0 {
		return nil, err
	}
	approvals := make([]Approval, 0, len(lines))
	if s.adapters == nil {
		for _, name := range lines {
			approvals = append(approvals, Approval{Name: name, State: Approved, line: name})
		}
		return approvals, nil
	}
	present, err := s.adapters()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrAdaptersUnreadable, err)
	}
	for _, line := range lines {
		guid, name := parseGUIDLine(line)
		found := Approval{Name: name, GUID: guid, State: NotPresent, line: line}
		if guid == "" {
			found.State = NameOnly
		}
		for _, a := range present {
			if guid != "" && a.guid == guid {
				found.Name, found.State = a.name, Approved
				if named(present, a.name) > 1 {
					found.State = SameName
				}
			}
		}
		approvals = append(approvals, found)
	}
	return approvals, nil
}

func named(adapters []adapter, name string) int {
	n := 0
	for _, a := range adapters {
		if a.name == name {
			n++
		}
	}
	return n
}

// Of is the state of the interface called name, or "" when nobody approved it.
func (s Store) Of(name string) (State, error) {
	approvals, err := s.Approvals()
	if err != nil {
		return "", err
	}
	state := State("")
	for _, a := range approvals {
		if a.Name == name && a.State != NotPresent && state != Approved {
			state = a.State
		}
	}
	return state, nil
}

// IsApproved reports whether name is approved now. A file that does not exist
// approves nothing.
func (s Store) IsApproved(name string) (bool, error) {
	state, err := s.Of(name)
	return state == Approved, err
}

// adapterCalled is the one adapter of this computer with that name now.
func (s Store) adapterCalled(name string) (adapter, error) {
	present, err := s.adapters()
	if err != nil {
		return adapter{}, fmt.Errorf("%w: %w", ErrAdaptersUnreadable, err)
	}
	i := slices.IndexFunc(present, func(a adapter) bool { return a.name == name })
	if i < 0 {
		return adapter{}, fmt.Errorf("%w: %s", ErrNoAdapter, name)
	}
	if named(present, name) > 1 {
		return adapter{}, fmt.Errorf("%w: %s", ErrSameName, name)
	}
	if guid, _ := parseGUIDLine(present[i].line()); guid == "" || guid != present[i].guid {
		return adapter{}, fmt.Errorf("%w: %s", ErrNoGUID, name)
	}
	return present[i], nil
}

// Identify is what tells the interface called name from any other later: on
// Windows its adapter's GUID, and empty elsewhere, where the name does.
func (s Store) Identify(name string) (string, error) {
	if s.adapters == nil {
		return "", nil
	}
	found, err := s.adapterCalled(name)
	return found.guid, err
}

// NameNow is the present name of the interface that Identify answered guid for
// when it was called name. Without a GUID that is name, whether or not this
// computer has it. It wraps ErrNoAdapter for an adapter that is not present, and
// ErrSameName for one that shares its name.
func (s Store) NameNow(name, guid string) (string, error) {
	if s.adapters == nil || guid == "" {
		return name, nil
	}
	present, err := s.adapters()
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrAdaptersUnreadable, err)
	}
	i := slices.IndexFunc(present, func(a adapter) bool { return strings.EqualFold(a.guid, guid) })
	if i < 0 {
		return "", fmt.Errorf("%w: %s", ErrNoAdapter, guid)
	}
	if named(present, present[i].name) > 1 {
		return "", fmt.Errorf("%w: %s", ErrSameName, present[i].name)
	}
	return present[i].name, nil
}

// Approve records the interface called name.
func (s Store) Approve(ctx context.Context, name string) (ifpolicy.Outcome, error) {
	if s.adapters == nil {
		return s.Store.Approve(ctx, name)
	}
	found, err := s.adapterCalled(name)
	if err != nil {
		return "", err
	}
	if !s.Writable() {
		return "", ifpolicy.ErrNeedsOperator
	}
	outcome, _, err := s.File.Replace(found.line())
	if err != nil {
		return "", err
	}
	if outcome == ifpolicy.Changed {
		outcome = ifpolicy.Added
	}
	// The approval takes the place of a line that holds only this name. It counts
	// even when that line stays, which approves nothing.
	if guid, _ := parseGUIDLine(name); guid == "" {
		if _, err = s.removeLine(name); err != nil && !errors.Is(err, ifpolicy.ErrAbsent) {
			logging.FromContext(ctx).
				WarnContext(ctx, "The line with only the adapter's name stays in the approvals file",
					"event", "interface.old_approval_kept", "interface", name, "error", err)
		}
	}
	return outcome, nil
}

// Remove withdraws the approval listed as name, which may be a GUID. It wraps
// ifpolicy.ErrAbsent when there is none, and ErrSeveral when name fits several.
func (s Store) Remove(name string) (ifpolicy.Outcome, error) {
	if s.adapters == nil {
		return s.Store.Remove(name)
	}
	approvals, err := s.Approvals()
	if err != nil {
		return "", err
	}
	for _, a := range approvals {
		if a.GUID != "" && strings.EqualFold(a.GUID, name) {
			return s.Store.Remove(a.line)
		}
	}
	found := slices.DeleteFunc(approvals, func(a Approval) bool { return a.Name != name })
	switch len(found) {
	case 0:
		return "", fmt.Errorf("%w: %s", ifpolicy.ErrAbsent, name)
	case 1:
		return s.Store.Remove(found[0].line)
	}
	// Lines that hold only the name approve nothing, so they go first.
	i := slices.IndexFunc(found, func(a Approval) bool { return a.State == NameOnly })
	if i >= 0 {
		if _, err = s.Store.Remove(found[i].line); err != nil {
			return "", err
		}
		return s.Remove(name)
	}
	guids := make([]string, len(found))
	for i, a := range found {
		guids[i] = a.GUID + " (present)"
		if a.State == NotPresent {
			guids[i] = a.GUID + " (not present)"
		}
	}
	return "", fmt.Errorf("%w: %s", ErrSeveral, strings.Join(guids, ", "))
}
