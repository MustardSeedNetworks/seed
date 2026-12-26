// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package addresshelper

import (
	"context"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
)

func (c *computer) hasRun(part string) bool {
	return slices.ContainsFunc(c.ran, func(command string) bool { return strings.Contains(command, part) })
}

// Otherwise the manager has the address again once the adapter is back.
func TestTheManagerHearsOfAnInterfaceThatIsGone(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(ctx context.Context, h Helper) error{
		"the end of a trial": func(ctx context.Context, h Helper) error {
			h.Uptime = func() (time.Duration, error) { return 24 * time.Hour, nil }
			_, err := h.Back(ctx, "eth0")
			return err
		},
		"reset": func(ctx context.Context, h Helper) error { return h.Reset(ctx, "eth0") },
		"going back": func(ctx context.Context, h Helper) error {
			_, err := h.Do(ctx, ask(ifaddress.End))
			return err
		},
	} {
		managers(t, func(t *testing.T, c *computer, h Helper) {
			must(t, h, set("10.0.0.5/24"), done)
			c.missing, c.ran, c.broken = true, nil, "nmcli"
			if c.networkd() {
				c.broken = "networkctl"
			}
			if err := end(t.Context(), h); err == nil || c.text(notesDir+"/eth0.back") == "" {
				t.Errorf("%s: %v, and nothing tries it again", name, err)
			}
			c.broken, c.ran = "", nil
			if err := end(t.Context(), h); err != nil || !c.hasRun(" reload") || c.text(notesDir+"/eth0.back") != "" {
				t.Errorf("%s: %v, ran %q", name, err, c.ran)
			}
		})
	}
}

// systemctl soft-reboot keeps /run and stops the service.
func TestATrialWithoutItsService(t *testing.T) {
	t.Parallel()
	managers(t, func(t *testing.T, c *computer, h Helper) {
		must(t, h, set("10.0.0.5/24"), done)
		c.ran = nil
		if _, _, err := h.Check(t.Context()); err != nil || !c.hasRun("restart "+revertService("eth0")) {
			t.Errorf("nothing ends the trial: %v, ran %q", err, c.ran)
		}
	})
}

// The service runs for the whole trial. What happens after a minute must not
// change when the trial ends.
func TestTheServiceWaitsForTheEnd(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		after func(t *testing.T, c *computer, h Helper)
		want  time.Duration
		went  bool
	}{
		"nothing happens": {want: ifaddress.Trial, went: true},
		// The program's timers stand still meanwhile.
		"the computer sleeps for two minutes": {
			after: func(_ *testing.T, c *computer, _ Helper) { c.uptime += 2 * time.Minute },
			want:  3 * time.Minute, went: true,
		},
		"the computer sleeps past the end": {
			after: func(_ *testing.T, c *computer, _ Helper) { c.uptime += time.Hour },
			want:  time.Minute, went: true,
		},
		"somebody keeps the address": {
			after: func(t *testing.T, _ *computer, h Helper) { must(t, h, keep("10.0.0.5/24"), done) },
			want:  time.Minute,
		},
		"somebody ends the trial": {
			after: func(t *testing.T, _ *computer, h Helper) { must(t, h, ask(ifaddress.End), done) },
			want:  time.Minute,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, h := newComputer(t, "NetworkManager")
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				h.Uptime = func() (time.Duration, error) { return c.uptime + time.Since(start), nil }
				must(t, h, set("10.0.0.5/24"), done)

				// systemd ends the service, and starts it again.
				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
				defer cancel()
				if went, err := h.Back(ctx, "eth0"); went || !errors.Is(err, context.DeadlineExceeded) {
					t.Fatalf("after a minute: %v, %v", went, err)
				}
				if test.after != nil {
					test.after(t, c, h)
				}
				went, err := h.Back(t.Context(), "eth0")
				if took := time.Since(start); went != test.went || err != nil || took != test.want {
					t.Errorf("%v, %v after %s; want %v after %s", went, err, took, test.went, test.want)
				}
			})
		})
	}
}

func TestAKeptAddressHasNoEnd(t *testing.T) {
	t.Parallel()
	managers(t, func(t *testing.T, c *computer, h Helper) {
		must(t, h, set("10.0.0.5/24"), done)
		if at := c.places(h); !strings.Contains(c.text(at.trial), markPrefix+markEnds+"=1h5m0s\n") {
			t.Errorf("the trial's file does not say when it ends:\n%s", c.text(at.trial))
		}
		must(t, h, keep("10.0.0.5/24"), done)
		if at := c.places(h); strings.Contains(c.text(at.kept), markEnds) {
			t.Errorf("the kept file has the end of the trial:\n%s", c.text(at.kept))
		}
	})
}

// NetworkManager 1.36 and 1.56 wrote this one after a change with nmcli: with keys in
// their own order and sections of their own.
func TestTheEndInAFileThatNetworkManagerWrote(t *testing.T) {
	t.Parallel()
	const before = `[connection]
id=seed-eth0
uuid=501d13e9-6005-5a33-a112-203eab49f3c3
type=ethernet
autoconnect-priority=998
interface-name=eth0
timestamp=1798287991

[ethernet]

[ipv4]
address1=10.0.0.5/24
gateway=10.0.0.1
method=manual

[proxy]

[user]
seed.address=10.0.0.5/24
`
	const after = `seed.hardware=02:00:00:00:00:01
seed.interface=eth0
seed.source=/etc/NetworkManager/system-connections/office.nmconnection
`
	text := before + "seed.ends=1h5m0.123456789s\n" + after
	trial := file{text: text, marks: marksOf(text)}
	h := Helper{Uptime: func() (time.Duration, error) { return time.Hour, nil }}
	if left := h.left(trial).Round(time.Second); left != ifaddress.Trial {
		t.Errorf("%s left, want %s", left, ifaddress.Trial)
	}
	if kept := withoutEnd(text); kept != before+after {
		t.Errorf("the kept file:\n%s", kept)
	}
}

// netplan and cloud-init remove their files before they write them again.
func TestTheSystemsFileIsAwayForAMoment(t *testing.T) {
	t.Parallel()
	managers(t, func(t *testing.T, c *computer, h Helper) {
		must(t, h, set("10.0.0.5/24"), done)
		must(t, h, keep("10.0.0.5/24"), done)
		path := systemProfile
		if c.networkd() {
			path = systemFile
		}
		text := c.text(path)
		if err := os.Remove(filepath.Join(c.dir, path)); err != nil {
			t.Fatal(err)
		}
		c.meanwhile = func() {
			unlock, err := h.lock() // would hang if the check still had it
			if err != nil {
				t.Error(err)
				return
			}
			c.put(path, text)
			unlock()
		}
		if removed, _, err := h.Check(t.Context()); err != nil || len(removed) > 0 || c.text(c.places(h).kept) == "" {
			t.Errorf("the kept address went: %v, %v", removed, err)
		}
	})
}

func TestAResetThatWasCutOff(t *testing.T) {
	t.Parallel()
	c, h := newComputer(t, "NetworkManager")
	must(t, h, set("10.0.0.5/24"), done)
	must(t, h, keep("10.0.0.5/24"), done)
	must(t, h, set("10.0.0.6/24"), done)
	at := c.places(h)
	kept, err := h.read(at.kept)
	if err != nil {
		t.Fatal(err)
	}
	note := maps.Clone(kept.marks)
	note[markReset] = "yes"
	if err = errors.Join(h.note("eth0", noteBack, note, kept.path), h.remove(at.trial)); err != nil {
		t.Fatal(err)
	}
	if err = c.over(h); err != nil {
		t.Fatal(err)
	}
	state := must(t, h, ask(ifaddress.Status), done)
	if c.text(at.kept) != "" || state.Kept || state.OnTrial || c.address != "10.0.0.100" {
		t.Errorf("address %s, %+v", c.address, state)
	}
}

// With /run full there is no note, and the reset is cut off after one file.
func TestAResetWithoutANoteThatWasCutOff(t *testing.T) {
	t.Parallel()
	managers(t, func(t *testing.T, c *computer, h Helper) {
		must(t, h, set("10.0.0.5/24"), done)
		must(t, h, keep("10.0.0.5/24"), done)
		must(t, h, set("10.0.0.6/24"), done)
		at := c.places(h)
		modes := func(mode os.FileMode) {
			for _, dir := range []string{notesDir, filepath.Dir(at.trial)} {
				if err := os.Chmod(filepath.Join(c.dir, dir), mode); err != nil {
					t.Fatal(err)
				}
			}
		}
		plain := h.Run
		h.Run = func(ctx context.Context, name string, args ...string) (string, error) {
			if name == "systemctl" && slices.Contains(args, "restart") {
				modes(0o777) // nothing can be written or removed there
			}
			return plain(ctx, name, args...)
		}
		if err := h.Reset(t.Context(), "eth0"); err == nil {
			t.Fatal("the reset was not cut off")
		}
		h.Run = plain
		modes(0o755)
		if err := c.over(h); err != nil {
			t.Fatal(err)
		}
		state := must(t, h, ask(ifaddress.Status), done)
		if state.Kept || state.OnTrial || c.address != "10.0.0.100" {
			t.Errorf("address %s, %+v", c.address, state)
		}
	})
}

func TestOnlyANoteIsLeft(t *testing.T) {
	t.Parallel()
	managers(t, func(t *testing.T, c *computer, h Helper) {
		must(t, h, set("10.0.0.5/24"), done)
		c.broken = "nmcli connection reload"
		if c.networkd() {
			c.broken = "networkctl reload"
		}
		if err := c.over(h); err == nil {
			t.Fatal("going back worked without the manager")
		}
		c.broken = ""
		names, err := h.Interfaces()
		if err != nil || !slices.Equal(names, []string{"eth0"}) {
			t.Fatalf("interfaces %v, %v", names, err)
		}
		if err = h.Reset(t.Context(), "eth0"); err != nil || c.address != "10.0.0.100" {
			t.Errorf("%v, address %s", err, c.address)
		}
	})
}

// As with /run full.
func TestGoingBackWithoutANote(t *testing.T) {
	t.Parallel()
	managers(t, func(t *testing.T, c *computer, h Helper) {
		must(t, h, set("10.0.0.5/24"), done)
		c.put(notesDir+"/eth0.back/x", "")
		_ = c.over(h)
		if c.address != "10.0.0.100" || c.text(c.places(h).trial) != "" {
			t.Errorf("address %s, file %q", c.address, c.text(c.places(h).trial))
		}
	})
}

func TestAKeptFileAsideWithoutATrial(t *testing.T) {
	t.Parallel()
	c, h := newComputer(t, "systemd-networkd")
	must(t, h, set("10.0.0.5/24"), done)
	must(t, h, keep("10.0.0.5/24"), done)
	at := c.places(h)
	if err := h.rename(at.kept, at.aside); err != nil {
		t.Fatal(err)
	}
	c.address, c.ran = "10.0.0.100", nil
	if _, _, err := h.Check(t.Context()); err != nil || c.address != "10.0.0.5" || c.text(at.kept) == "" {
		t.Errorf("%v, address %s, ran %q", err, c.address, c.ran)
	}
}

// NetworkManager gives up after some minutes without a DHCP server. That is
// where somebody wants to set an address.
func TestAfterNetworkManagerGaveUp(t *testing.T) {
	t.Parallel()
	c, h := newComputer(t, "NetworkManager")
	const other = "[connection]\nuuid=%\ntype=ethernet\n+\n[ipv4]\nmethod=auto\ndns=%;\n"
	for uuid, line := range map[string]string{
		"a": "timestamp=99\nautoconnect-priority=-5", "b": "timestamp=16", "c": "timestamp=98\nautoconnect=no",
	} {
		c.put(nmEtc+"/"+uuid+nmSuffix, strings.NewReplacer("%", uuid, "+", line).Replace(other))
	}
	c.active, c.address, c.noDHCP = "", "", true
	c.fit = []string{"a", "b", officeUUID, "c"}
	must(t, h, set("10.0.0.5/24"), done)
	if text := c.text(c.places(h).trial); !strings.Contains(text, systemProfile) {
		t.Errorf("not from the profile that NetworkManager would start:\n%s", text)
	}
	if err := c.over(h); !errors.Is(err, ifaddress.ErrNoAddress) || c.text(c.places(h).trial) != "" {
		t.Errorf("going back: %v", err)
	}
	if err := c.over(h); err != nil {
		t.Errorf("it is tried for ever: %v", err)
	}
	must(t, h, set("10.0.0.5/24"), done)
	must(t, h, keep("10.0.0.5/24"), done)
	must(t, h, ask(ifaddress.Reset), ifaddress.ErrNoAddress)

	c.deaf = true
	synctest.Test(t, func(t *testing.T) { must(t, h, set("10.0.0.5/24"), ifaddress.ErrUndone) })

	c.fit = nil
	must(t, h, set("10.0.0.5/24"), ifaddress.ErrNoProfile)
}

func TestWhetherItStartsByItselfStays(t *testing.T) {
	t.Parallel()
	c, h := newComputer(t, "NetworkManager")
	c.put(systemProfile, strings.Replace(dhcpProfile, "timestamp=17", "autoconnect=false", 1))
	must(t, h, set("10.0.0.5/24"), done)
	if own := parseKeyfile(c.text(c.places(h).trial)); own.get("connection", "autoconnect") != "false" {
		t.Errorf("the profile on trial is\n%s", own)
	}
}

// Names from a file become parts of paths and commands.
func TestMarksThatTheHelperDoesNotWrite(t *testing.T) {
	t.Parallel()
	c, h := newComputer(t, "systemd-networkd")
	must(t, h, set("10.0.0.5/24"), done)
	at := c.places(h)
	good := c.text(at.trial)
	for _, bad := range []string{
		strings.Replace(good, "interface=eth0", "interface=../eth0", 1),
		strings.Replace(good, "interface=eth0", "interface=-x", 1),
		strings.Replace(good, "source=10-", "source=../10-", 1),
		strings.Replace(good, "source=10-", "source=11-", 1),
	} {
		c.put(at.trial, bad)
		if _, err := h.read(at.trial); !errors.Is(err, errNotOurs) {
			t.Errorf("%v for\n%s", err, bad)
		}
	}
	c.put(at.trial, good)
	if own, err := h.read(at.trial); err != nil {
		t.Error(err)
	} else if err = h.note("eth0", noteBack, own.marks, "/etc/passwd"); err != nil {
		t.Error(err)
	}
	if _, err := h.readNote("eth0", noteBack); !errors.Is(err, errNotOurs) {
		t.Errorf("a note about a file that is not the helper's: %v", err)
	}

	c, h = newComputer(t, "NetworkManager")
	must(t, h, set("10.0.0.5/24"), done)
	at = c.places(h)
	for _, text := range []string{
		strings.Replace(c.text(at.trial), "interface=eth0", "interface=eth1", 1),
		strings.Replace(c.text(at.trial), "source="+nmEtc, "source=/tmp", 1),
	} {
		c.put(at.trial, text)
		if _, err := h.read(at.trial); !errors.Is(err, errNotOurs) {
			t.Errorf("%v for\n%s", err, text)
		}
	}
}

// One folder that others can write to does not stop the rest, and nothing says
// that all went well.
func TestAFolderOfSomebodyElse(t *testing.T) {
	t.Parallel()
	c, h := newComputer(t, "systemd-networkd")
	must(t, h, set("10.0.0.5/24"), done)
	must(t, h, keep("10.0.0.5/24"), done)
	const foreign = "/etc/systemd/network/99-other.network.d"
	c.put(foreign+"/"+networkdName, "# seed.interface=eth0\n")
	if err := os.Chmod(filepath.Join(c.dir, foreign), 0o777); err != nil {
		t.Fatal(err)
	}
	if removed, unread, err := h.Check(t.Context()); err != nil || !errors.Is(unread, errUnread) || len(removed) > 0 {
		t.Errorf("the check: %v, %v, %v", removed, unread, err)
	}
	if err := h.Reset(t.Context(), "eth0"); !errors.Is(err, errUnread) {
		t.Errorf("reset does not say what it left: %v", err)
	}
	if c.text(c.places(h).kept) != "" || c.address != "10.0.0.100" {
		t.Errorf("the good folder was not reset: address %s", c.address)
	}
}

func TestATrialThatCannotBeRead(t *testing.T) {
	t.Parallel()
	managers(t, func(t *testing.T, c *computer, h Helper) {
		must(t, h, set("10.0.0.5/24"), done)
		trial := c.places(h).trial
		text := c.text(trial)
		if err := os.Chmod(filepath.Join(c.dir, filepath.Dir(trial)), 0o777); err != nil {
			t.Fatal(err)
		}
		c.ran = nil
		must(t, h, set("10.0.0.6/24"), ifaddress.ErrFailed)
		if find(c.ran, "systemctl restart") >= 0 || c.text(trial) != text || c.address != "10.0.0.5" {
			t.Errorf("the running trial was touched: address %s, ran %q", c.address, c.ran)
		}
	})
}

func TestTheOutputOfAProgramStaysOutOfTheError(t *testing.T) {
	t.Parallel()
	_, err := run(t.Context(), "sh", "-c", "echo password=SENTINEL; echo password=SENTINEL >&2; exit 4")
	if ended, ok := errors.AsType[*exec.ExitError](err); !ok || len(ended.Stderr) > 0 {
		t.Errorf("the error carries the output: %v", ok)
	}
	if err == nil || strings.Contains(err.Error(), "SENTINEL") || err.Error() != "sh: exit status 4" {
		t.Errorf("the error is %v", err)
	}
}
