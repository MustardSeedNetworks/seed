package ifapproval

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/ifpolicy"
)

const (
	guid1 = "{11111111-AAAA-4000-8000-000000000001}"
	guid2 = "{22222222-AAAA-4000-8000-000000000002}"
	guid3 = "{33333333-AAAA-4000-8000-000000000003}"
)

// computer is a Windows computer whose adapters a test can rename and remove.
type computer struct {
	adapters []adapter
	err      error
}

func (c *computer) store(t *testing.T, content string) Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), FileName)
	if content != "" {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	store := newStore(ifpolicy.Product[string]{Codec: guidCodec{}}.Own(path))
	store.adapters = func() ([]adapter, error) { return c.adapters, c.err }
	if _, err := store.Load(); errors.Is(err, ifpolicy.ErrUntrusted) {
		t.Skip("this computer's temporary folder is open to others")
	}
	return store
}

func wantApproved(t *testing.T, store Store, want map[string]bool) {
	t.Helper()
	for name, approved := range want {
		if got, err := store.IsApproved(name); err != nil || got != approved {
			t.Errorf("IsApproved(%q) = %v, %v; want %v", name, got, err, approved)
		}
	}
}

func content(t *testing.T, store Store) string {
	t.Helper()
	data, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestApprovalsFollowTheGUID(t *testing.T) {
	pc := &computer{adapters: []adapter{{"A", guid1}, {"C", guid2}}}
	store := pc.store(t, "")
	if outcome, err := store.Approve(t.Context(), "A"); err != nil || outcome != ifpolicy.Added {
		t.Fatalf("Approve = %s, %v", outcome, err)
	}
	wantApproved(t, store, map[string]bool{"A": true, "C": false})

	pc.adapters = []adapter{{"B", guid1}, {"A", guid2}}
	wantApproved(t, store, map[string]bool{"A": false, "B": true, "C": false})

	// Approving it again under the new name changes nothing.
	before := content(t, store)
	if outcome, err := store.Approve(t.Context(), "B"); err != nil || outcome != ifpolicy.Present {
		t.Errorf("Approve again = %s, %v", outcome, err)
	}
	if content(t, store) != before {
		t.Error("the file changed")
	}

	// The name in the file is never what is shown for an adapter that is here.
	approvals, err := store.Approvals()
	if err != nil || len(approvals) != 1 || approvals[0].Name != "B" || approvals[0].State != Approved {
		t.Errorf("Approvals = %+v, %v", approvals, err)
	}
	if _, err = store.Remove("A"); !errors.Is(err, ifpolicy.ErrAbsent) {
		t.Errorf("Remove by the old name: %v", err)
	}
	if _, err = store.Remove("B"); err != nil {
		t.Error(err)
	}
	wantApproved(t, store, map[string]bool{"B": false})
}

func TestALineWithOnlyANameApprovesNothing(t *testing.T) {
	pc := &computer{adapters: []adapter{{"LAN", guid1}, {"Wi-Fi", guid2}}}
	const old = "# mine\nLAN\nWi-Fi\n"
	store := pc.store(t, old)
	wantApproved(t, store, map[string]bool{"LAN": false, "Wi-Fi": false})
	if state, err := store.Of("LAN"); err != nil || state != NameOnly {
		t.Errorf("Of(LAN) = %q, %v", state, err)
	}
	if content(t, store) != old {
		t.Error("reading changed the file")
	}
	if _, err := store.Approve(t.Context(), "LAN"); err != nil {
		t.Fatal(err)
	}
	wantApproved(t, store, map[string]bool{"LAN": true, "Wi-Fi": false})
	if got := content(t, store); got != "# mine\nWi-Fi\n"+guid1+" # LAN\n" {
		t.Errorf("after Approve:\n%s", got)
	}
	if _, err := store.Remove("LAN"); err != nil {
		t.Fatal(err)
	}
	if got := content(t, store); got != "# mine\nWi-Fi\n" {
		t.Errorf("after Remove:\n%s", got)
	}
}

func TestAnApprovalCountsWhenTheOldLineStays(t *testing.T) {
	pc := &computer{adapters: []adapter{{"LAN", guid1}}}
	store := pc.store(t, "LAN\n")
	store.removeLine = func(string) (ifpolicy.Outcome, error) { return "", ifpolicy.ErrBusy }
	if outcome, err := store.Approve(t.Context(), "LAN"); err != nil || outcome != ifpolicy.Added {
		t.Errorf("Approve = %s, %v; want added", outcome, err)
	}
	wantApproved(t, store, map[string]bool{"LAN": true})
}

func TestAnAdapterNamedLikeALineTakesNothingAway(t *testing.T) {
	pc := &computer{adapters: []adapter{{"LAN", guid1}, {guid1 + " # LAN", guid2}}}
	store := pc.store(t, guid1+" # LAN\n")
	if _, err := store.Approve(t.Context(), pc.adapters[1].name); err != nil {
		t.Fatal(err)
	}
	wantApproved(t, store, map[string]bool{"LAN": true, pc.adapters[1].name: true})
}

func TestRemoveAnAdapterThatIsGone(t *testing.T) {
	pc := &computer{adapters: []adapter{{"Wi-Fi", guid3}}}
	store := pc.store(t, guid1+" # USB\n"+guid2+" # USB\n"+guid3+" # Wi-Fi\n")
	approvals, err := store.Approvals()
	if err != nil || len(approvals) != 3 || approvals[0].State != NotPresent || approvals[0].Name != "USB" {
		t.Fatalf("Approvals = %+v, %v", approvals, err)
	}
	wantApproved(t, store, map[string]bool{"USB": false})
	if _, err = store.Remove("USB"); !errors.Is(err, ErrSeveral) ||
		!strings.Contains(err.Error(), guid1) || !strings.Contains(err.Error(), guid2) {
		t.Fatalf("Remove with two of the name: %v", err)
	}
	if _, err = store.Remove(strings.ToLower(guid1)); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Remove("USB"); err != nil {
		t.Fatal(err)
	}
	if got := content(t, store); got != guid3+" # Wi-Fi\n" {
		t.Errorf("left:\n%s", got)
	}
}

func TestTheNameInTheFileIsOneLine(t *testing.T) {
	pc := &computer{
		adapters: []adapter{
			{"LAN\n" + guid2 + " # x\r\u202e", guid1},
			{"other", guid2},
			{strings.Repeat("ö", 256), guid3},
		},
	}
	store := pc.store(t, "")
	for _, i := range []int{0, 2} {
		if _, err := store.Approve(t.Context(), pc.adapters[i].name); err != nil {
			t.Fatal(err)
		}
	}
	wantApproved(t, store, map[string]bool{pc.adapters[0].name: true, "other": false, pc.adapters[2].name: true})
	if lines := strings.Count(content(t, store), "\n"); lines != 2 {
		t.Errorf("%d lines:\n%q", lines, content(t, store))
	}
}

func TestANameOfTwoAdaptersApprovesNeither(t *testing.T) {
	pc := &computer{adapters: []adapter{{"LAN", guid1}, {"LAN", guid2}}}
	store := pc.store(t, guid2+" # LAN\n")
	wantApproved(t, store, map[string]bool{"LAN": false})
	if _, err := store.Approve(t.Context(), "LAN"); !errors.Is(err, ErrSameName) {
		t.Errorf("Approve: %v", err)
	}
	pc.adapters[0].name = "WAN"
	wantApproved(t, store, map[string]bool{"LAN": true, "WAN": false})
}

func TestAnAdapterWithoutAGUIDIsRefused(t *testing.T) {
	pc := &computer{adapters: []adapter{{"PPP", "NOTAGUID"}, {guid1 + " # x", ""}}}
	store := pc.store(t, "")
	for _, a := range pc.adapters {
		if _, err := store.Approve(t.Context(), a.name); !errors.Is(err, ErrNoGUID) {
			t.Errorf("Approve(%q): %v", a.name, err)
		}
	}
}

func TestAdaptersThatCannotBeListed(t *testing.T) {
	pc := &computer{err: errors.New("no")}
	store := pc.store(t, guid1+" # LAN\n")
	if ok, err := store.IsApproved("LAN"); ok || !errors.Is(err, ErrAdaptersUnreadable) {
		t.Errorf("IsApproved = %v, %v", ok, err)
	}
	if _, err := store.Approve(t.Context(), "LAN"); !errors.Is(err, ErrAdaptersUnreadable) {
		t.Errorf("Approve: %v", err)
	}
	pc.err = nil
	if _, err := store.Approve(t.Context(), "LAN"); !errors.Is(err, ErrNoAdapter) {
		t.Errorf("Approve one that is gone: %v", err)
	}
}

func TestAnAdapterListedTwiceSpoilsTheFile(t *testing.T) {
	pc := &computer{}
	store := pc.store(t, guid1+" # LAN\n"+guid1+" # WAN\n")
	if _, err := store.Load(); !errors.Is(err, ifpolicy.ErrMalformed) {
		t.Errorf("Load: %v, want ErrMalformed", err)
	}
}

// Every adapter this computer has gives a line that is read back as its own.
func TestEveryAdapterHasALine(t *testing.T) {
	list := hostAdapters()
	if list == nil {
		t.Skip("approvals hold names here")
	}
	adapters, err := list()
	if err != nil || len(adapters) == 0 {
		t.Fatalf("adapters = %v, %v", adapters, err)
	}
	var seen []string
	for _, a := range adapters {
		guid, _ := parseGUIDLine(a.line())
		if guid == "" || guid != a.guid || slices.Contains(seen, guid) {
			t.Errorf("%+v gives %q", a, a.line())
		}
		seen = append(seen, guid)
	}
}

func TestAnAdapterIsFoundAgainByItsGUID(t *testing.T) {
	pc := &computer{adapters: []adapter{{"A", guid1}, {"C", guid2}}}
	store := pc.store(t, "")
	guid, err := store.Identify("A")
	if err != nil || guid != guid1 {
		t.Fatalf("Identify = %q, %v", guid, err)
	}
	if _, err = store.Identify("B"); !errors.Is(err, ErrNoAdapter) {
		t.Errorf("Identify of a missing one: %v", err)
	}

	pc.adapters = []adapter{{"B", guid1}, {"A", guid2}}
	if name, nameErr := store.NameNow("A", guid1); nameErr != nil || name != "B" {
		t.Errorf("NameNow after renaming = %q, %v", name, nameErr)
	}
	pc.adapters = []adapter{{"A", guid2}}
	if _, err = store.NameNow("A", guid1); !errors.Is(err, ErrNoAdapter) {
		t.Errorf("NameNow of a removed one: %v", err)
	}
	pc.adapters = []adapter{{"A", guid1}, {"A", guid2}}
	if _, err = store.NameNow("A", guid1); !errors.Is(err, ErrSameName) {
		t.Errorf("NameNow of a shared name: %v", err)
	}
	if _, err = store.Identify("A"); !errors.Is(err, ErrSameName) {
		t.Errorf("Identify of a shared name: %v", err)
	}

	byName := Store{}
	if name, nameErr := byName.NameNow("eth1", ""); nameErr != nil || name != "eth1" {
		t.Errorf("NameNow where names stay = %q, %v", name, nameErr)
	}
}
