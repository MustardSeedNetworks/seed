// SPDX-License-Identifier: BUSL-1.1

package wlanapi

import (
	"context"
	"errors"
	"net"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// modeAuto is how Windows marks an attempt of its own.
const modeAuto = 4

// TestLayouts pins what the compiler for wlanapi.h makes of the structures on
// 64-bit Windows.
func TestLayouts(t *testing.T) {
	t.Parallel()
	for name, sizes := range map[string][2]uintptr{
		"WLAN_INTERFACE_INFO":                       {unsafe.Sizeof(wlanInterfaceInfo{}), 532},
		"WLAN_BSS_ENTRY":                            {unsafe.Sizeof(wlanBSSEntry{}), 360},
		"WLAN_BSS_ENTRY.lRssi":                      {unsafe.Offsetof(wlanBSSEntry{}.rssi), 56},
		"WLAN_BSS_ENTRY.ullHostTimestamp":           {unsafe.Offsetof(wlanBSSEntry{}.hostTimestamp), 80},
		"WLAN_BSS_ENTRY.usCapabilityInformation":    {unsafe.Offsetof(wlanBSSEntry{}.capability), 88},
		"WLAN_BSS_ENTRY.ulChCenterFrequency":        {unsafe.Offsetof(wlanBSSEntry{}.centerFreqKHz), 92},
		"WLAN_BSS_ENTRY.ulIeOffset":                 {unsafe.Offsetof(wlanBSSEntry{}.ieOffset), 352},
		"WLAN_CONNECTION_ATTRIBUTES":                {unsafe.Sizeof(wlanConnectionAttributes{}), 604},
		"WLAN_CONNECTION_ATTRIBUTES, the BSSID":     {unsafe.Offsetof(wlanConnectionAttributes{}.bssid), 560},
		"WLAN_CONNECTION_ATTRIBUTES, the rates":     {unsafe.Offsetof(wlanConnectionAttributes{}.rxRateKbps), 580},
		"WLAN_CONNECTION_ATTRIBUTES, the security":  {unsafe.Offsetof(wlanConnectionAttributes{}.securityEnabled), 588},
		"WLAN_PROFILE_INFO":                         {unsafe.Sizeof(wlanProfileInfo{}), 516},
		"WLAN_CONNECTION_PARAMETERS":                {unsafe.Sizeof(wlanConnectionParameters{}), 40},
		"WLAN_NOTIFICATION_DATA":                    {unsafe.Sizeof(wlanNotificationData{}), 40},
		"WLAN_CONNECTION_NOTIFICATION_DATA, reason": {unsafe.Offsetof(wlanConnectionNotificationData{}.reason), 560},
	} {
		if sizes[0] != sizes[1] {
			t.Errorf("%s = %d, want %d", name, sizes[0], sizes[1])
		}
	}
}

func utf16(t *testing.T, s string) [256]uint16 {
	t.Helper()
	text, err := windows.UTF16FromString(s)
	if err != nil {
		t.Fatal(err)
	}
	var field [256]uint16
	copy(field[:], text)
	return field
}

func ssid(name string) dot11SSID {
	var s dot11SSID
	for i := range len(name) {
		s.ssid[i] = name[i]
		s.length++
	}
	return s
}

// bssTable is a WLAN_BSS_LIST of two access points with room for their elements.
type bssTable struct {
	size, count uint32
	entries     [2]wlanBSSEntry
	elements    [8]byte
}

const entrySize = uint32(unsafe.Sizeof(wlanBSSEntry{}))

func table(now time.Time) *bssTable {
	heard := windows.NsecToFiletime(now.Add(-1500 * time.Millisecond).UnixNano())
	list := &bssTable{size: uint32(unsafe.Sizeof(bssTable{})), count: 2, elements: [8]byte{0, 3, 'l', 'a', 'b', 3, 1, 6}}
	list.entries[0] = wlanBSSEntry{
		ssid: ssid("lab"), bssid: [6]byte{2, 0, 0, 0, 0, 1}, rssi: -47, capability: 0x411,
		centerFreqKHz: 2437000, hostTimestamp: heard, ieOffset: 2 * entrySize, ieSize: 5,
	}
	list.entries[1] = wlanBSSEntry{
		ssid: ssid("lab"), bssid: [6]byte{2, 0, 0, 0, 0, 2}, rssi: -81,
		centerFreqKHz: 6135000, ieOffset: entrySize + 5, ieSize: 3,
	}
	return list
}

func TestBSSFrom(t *testing.T) {
	t.Parallel()
	now := time.Now()
	first := BSS{
		SSID: []byte("lab"), BSSID: net.HardwareAddr{2, 0, 0, 0, 0, 1}, RSSI: -47, FreqMHz: 2437,
		Capability: 0x411, IEs: []byte{0, 3, 'l', 'a', 'b'}, SeenAgo: 1500 * time.Millisecond, HasSeenAgo: true,
	}
	second := BSS{
		SSID: []byte("lab"), BSSID: net.HardwareAddr{2, 0, 0, 0, 0, 2}, RSSI: -81, FreqMHz: 6135,
		IEs: []byte{3, 1, 6},
	}
	without := func(b BSS) BSS { b.IEs = nil; return b }
	for name, tc := range map[string]struct {
		change func(*bssTable)
		want   []BSS
	}{
		"two access points of one network": {func(*bssTable) {}, []BSS{first, second}},
		"none":                             {func(l *bssTable) { l.count = 0 }, []BSS{}},
		"a size of nothing":                {func(l *bssTable) { l.size = 0 }, []BSS{}},
		"more entries than fit":            {func(l *bssTable) { l.count = 1 << 31 }, []BSS{first, second}},
		"cut off in the second entry": {
			func(l *bssTable) { l.size = listHeader + entrySize + 100 }, []BSS{without(first)},
		},
		"cut off in the elements": {
			func(l *bssTable) { l.size -= 4 }, []BSS{without(first), without(second)},
		},
		"elements that end far outside": {
			func(l *bssTable) { l.entries[0].ieSize = 1<<32 - 1 }, []BSS{without(first), second},
		},
		"elements that start far outside": {
			func(l *bssTable) { l.entries[0].ieOffset = 1<<32 - 1 }, []BSS{without(first), second},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			list := table(now)
			tc.change(list)
			got := bssFrom(unsafe.Pointer(list), now)
			for i := range got {
				got[i].SeenAgo = got[i].SeenAgo.Round(time.Millisecond) // Windows counts in 100 ns
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got  %+v\nwant %+v", got, tc.want)
			}
		})
	}
}

func TestSSIDLongerThanItsField(t *testing.T) {
	t.Parallel()
	s := dot11SSID{length: 1 << 31}
	if got := s.bytes(); len(got) != 32 {
		t.Errorf("%d bytes", len(got))
	}
}

// TestAge: what cannot be a time leaves the age unknown, never zero.
func TestAge(t *testing.T) {
	t.Parallel()
	now := time.Now()
	at := func(ago time.Duration) windows.Filetime { return windows.NsecToFiletime(now.Add(-ago).UnixNano()) }
	for name, tc := range map[string]struct {
		heard windows.Filetime
		known bool
	}{
		"a minute ago":            {at(time.Minute), true},
		"two days ago":            {at(48 * time.Hour), false},
		"in the future":           {at(-time.Minute), false},
		"none":                    {windows.Filetime{}, false},
		"counted since the start": {windows.Filetime{HighDateTime: 20}, false},
		"the largest number":      {windows.Filetime{LowDateTime: 1<<32 - 1, HighDateTime: 1<<32 - 1}, false},
	} {
		if ago, known := age(tc.heard, now); known != tc.known || !known && ago != 0 {
			t.Errorf("%s: %v, %v", name, ago, known)
		}
	}
}

func TestInterfacesAndProfiles(t *testing.T) {
	t.Parallel()
	guid := windows.GUID{Data1: 7}
	interfaces := struct {
		count, index uint32
		infos        [2]wlanInterfaceInfo
	}{count: 2, infos: [2]wlanInterfaceInfo{
		{guid: guid, description: utf16(t, "Intel(R) Wi-Fi 7"), state: stateConnected},
		{description: utf16(t, "USB WLAN-Adapter für 5 GHz"), state: 4},
	}}
	want := []Interface{
		{GUID: guid, Description: "Intel(R) Wi-Fi 7", Connected: true, state: stateConnected},
		{Description: "USB WLAN-Adapter für 5 GHz", state: stateDisconnected},
	}
	if got := interfacesFrom(unsafe.Pointer(&interfaces)); !reflect.DeepEqual(got, want) {
		t.Errorf("interfaces = %+v", got)
	}
	interfaces.count = 0
	if got := interfacesFrom(unsafe.Pointer(&interfaces)); len(got) != 0 {
		t.Errorf("interfaces of an empty list = %+v", got)
	}

	profiles := struct {
		count, index uint32
		infos        [2]wlanProfileInfo
	}{count: 2, infos: [2]wlanProfileInfo{{name: utf16(t, "Büro & Lager")}, {name: utf16(t, "倉庫")}}}
	if got := profilesFrom(unsafe.Pointer(&profiles)); !reflect.DeepEqual(got, []string{"Büro & Lager", "倉庫"}) {
		t.Errorf("profiles = %q", got)
	}
	profiles.count = 0
	if got := profilesFrom(unsafe.Pointer(&profiles)); len(got) != 0 {
		t.Errorf("profiles of an empty list = %q", got)
	}
}

func TestConnectionFrom(t *testing.T) {
	t.Parallel()
	got := connectionFrom(&wlanConnectionAttributes{
		profile: utf16(t, "Büro"), ssid: ssid("office"), bssid: [6]byte{2, 0, 0, 0, 0, 1},
		rxRateKbps: 1_729_400, auth: AuthWPA3SAE, cipher: 4,
	})
	want := Connection{
		Profile: "Büro", SSID: []byte("office"), BSSID: net.HardwareAddr{2, 0, 0, 0, 0, 1},
		RxMbps: 1729.4, Auth: AuthWPA3SAE, Cipher: 4,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestErrors(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ got, want error }{
		"a scan without the permission":     {naming("scan", windows.ERROR_ACCESS_DENIED), ErrLocationDenied},
		"a network of a missing interface":  {naming("scan", windows.ERROR_NOT_FOUND), ErrNoInterface},
		"a change without the right":        {failure("save", windows.ERROR_ACCESS_DENIED), windows.ERROR_ACCESS_DENIED},
		"the service has stopped":           {failure("open", windows.ERROR_SERVICE_NOT_ACTIVE), ErrServiceOff},
		"the service stopped since":         {naming("scan", windows.ERROR_SERVICE_NOT_ACTIVE), ErrServiceOff},
		"a saved network that is not there": {usingProfile("connect", windows.ERROR_NOT_FOUND), ErrNoProfile},
		"no error":                          {naming("scan", windows.ERROR_SUCCESS), nil},
	} {
		if !errors.Is(tc.got, tc.want) {
			t.Errorf("%s: %v, want %v", name, tc.got, tc.want)
		}
	}
}

// TestNotify: a waiting call gets what happens on its own interface, with the
// reason, and nothing else.
func TestNotify(t *testing.T) {
	t.Parallel()
	mine, other := windows.GUID{Data1: 1}, windows.GUID{Data1: 2}
	const key = ^uintptr(0) - 1 // not one that listen gives out
	events := make(chan event, 4)
	listeners.Lock()
	listeners.byKey[key] = listener{guid: mine, events: events}
	listeners.Unlock()
	t.Cleanup(func() {
		listeners.Lock()
		delete(listeners.byKey, key)
		listeners.Unlock()
	})

	about := &wlanConnectionNotificationData{mode: modeAuto, profile: utf16(t, "lab"), reason: 7}
	size := uint32(unsafe.Sizeof(*about))
	for _, data := range []*wlanNotificationData{
		nil,
		{source: 0x10, code: acmScanComplete, guid: mine},
		{source: sourceACM, code: 9, guid: mine},
		{source: sourceACM, code: acmScanComplete, guid: other},
	} {
		notify(data, key)
	}
	notify(&wlanNotificationData{source: sourceACM, code: acmScanComplete, guid: mine}, key+1)
	for _, data := range []*wlanNotificationData{
		{source: sourceACM, code: acmScanFail, guid: mine},
		{source: sourceACM, code: acmConnectionComplete, guid: mine, dataSize: size, data: unsafe.Pointer(about)},
		{source: sourceACM, code: acmConnectionComplete, guid: mine, dataSize: size - 1, data: unsafe.Pointer(about)},
		{source: sourceACM, code: acmDisconnected, guid: mine},
		{source: sourceACM, code: acmDisconnected, guid: mine}, // the queue is full: dropped, not waited for
	} {
		notify(data, key)
	}
	for _, want := range []event{
		{code: acmScanFail}, {code: acmConnectionComplete, mode: modeAuto, profile: "lab", reason: 7},
		{code: acmConnectionComplete, reason: reasonUnknown}, {code: acmDisconnected},
	} {
		if got := <-events; got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	}
	if len(events) != 0 {
		t.Errorf("one more: %+v", <-events)
	}
}

func queued(events ...event) <-chan event {
	c := make(chan event, len(events))
	for _, e := range events {
		c <- e
	}
	return c
}

// TestConnected: only Windows' own word that the connection is there is a success.
func TestConnected(t *testing.T) {
	t.Parallel()
	const wrongPassword = 0x48005
	for name, tc := range map[string]struct {
		events []event
		reason uint32 // 0 is a success
		late   bool
	}{
		"connected": {events: []event{{code: acmConnectionComplete, profile: "lab"}}},
		"the second access point": {events: []event{
			{code: acmDisconnected},
			{code: acmConnectionAttemptFail, profile: "lab", reason: wrongPassword},
			{code: acmConnectionComplete, profile: "lab"},
		}},
		"refused": {
			events: []event{{code: acmConnectionComplete, profile: "lab", reason: wrongPassword}}, reason: wrongPassword,
		},
		"an attempt of Windows' own is replaced": {events: []event{
			{code: acmConnectionComplete, mode: modeAuto, profile: "lab", reason: 1},
			{code: acmConnectionComplete, profile: "lab"},
		}},
		"Windows' own attempt connects": {events: []event{{code: acmConnectionComplete, mode: modeAuto, profile: "lab"}}},
		"a network without a name":      {events: []event{{code: acmConnectionComplete}}, late: true},
		"another network connects":      {events: []event{{code: acmConnectionComplete, profile: "home"}}, late: true},
		"refused, and no end": {
			events: []event{{code: acmConnectionAttemptFail, profile: "lab", reason: wrongPassword}},
			reason: wrongPassword, late: true,
		},
		"nothing": {late: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), maxConnectWait)
				defer cancel()
				err := connected(ctx, queued(tc.events...), "lab")
				refused, _ := errors.AsType[*ReasonError](err)
				switch {
				case tc.late != errors.Is(err, context.DeadlineExceeded),
					(tc.reason != 0) != (refused != nil),
					refused != nil && refused.Code != tc.reason,
					!tc.late && tc.reason == 0 && err != nil:
					t.Errorf("connected = %v", err)
				}
			})
		})
	}
}

// TestDisconnected: leaving a network ends with Windows' word, and stopping an
// attempt to join one also with the attempt's failure.
func TestDisconnected(t *testing.T) {
	t.Parallel()
	failed := event{code: acmConnectionComplete, mode: modeAuto, profile: "lab", reason: 1}
	for name, tc := range map[string]struct {
		events  []event
		joining bool
		want    error
	}{
		"left":                      {events: []event{{code: acmScanComplete}, {code: acmDisconnected}}},
		"stopped joining":           {events: []event{failed}, joining: true},
		"joined just before":        {events: []event{{code: acmConnectionComplete}, {code: acmDisconnected}}, joining: true},
		"joined, and no end":        {events: []event{{code: acmConnectionComplete}}, joining: true, want: context.DeadlineExceeded},
		"another attempt's failure": {events: []event{failed}, want: context.DeadlineExceeded},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), maxDisconnectWait)
				defer cancel()
				if err := disconnected(ctx, queued(tc.events...), tc.joining); !errors.Is(err, tc.want) {
					t.Errorf("disconnected = %v, want %v", err, tc.want)
				}
			})
		})
	}
	for state, idle := range map[uint32]bool{0: true, 1: false, 3: false, 4: true, 5: false, 6: false, 7: false} {
		if (Interface{state: state}).idle() != idle {
			t.Errorf("state %d: idle is not %v", state, idle)
		}
	}
}

func TestScanned(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		events []event
		want   error
	}{
		"done":    {[]event{{code: acmDisconnected}, {code: acmScanComplete}}, nil},
		"gave up": {[]event{{code: acmScanFail}}, ErrScanFailed},
		"nothing": {nil, context.DeadlineExceeded},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), maxScanWait)
				defer cancel()
				if err := scanned(ctx, queued(tc.events...)); !errors.Is(err, tc.want) {
					t.Errorf("scanned = %v, want %v", err, tc.want)
				}
			})
		})
	}
}

// TestThisComputer goes through the real library as far as the computer lets it:
// CI's Windows has no Wi-Fi adapter, and may not have the service either.
func TestThisComputer(t *testing.T) {
	client, err := Open()
	if errors.Is(err, ErrServiceOff) {
		t.Logf("no Wi-Fi service here: %v", err)
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	interfaces, err := client.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d Wi-Fi interfaces", len(interfaces))

	for name, call := range everyCall(t, windows.GUID{Data1: 0xdeadbeef}) {
		one, openErr := Open() // one without an answer is closed
		if openErr != nil {
			t.Fatal(openErr)
		}
		begun := time.Now()
		err = call(one)
		one.Close()
		names := name == "Scan" || name == "ScanResults" || name == "Connection" || name == "RSSI"
		if names && (errors.Is(err, ErrLocationDenied) || errors.Is(err, ErrNoAnswer)) {
			err = ErrNoInterface // Windows asks for the location permission first
		}
		if !errors.Is(err, ErrNoInterface) {
			t.Errorf("%s of a missing interface = %v", name, err)
		}
		t.Logf("%s after %v", name, time.Since(begun).Round(time.Millisecond))
	}
}

// TestNoAnswer: a call that Windows holds up ends for the caller. Scans after it and
// beside it start no second call, and once Windows ends the call they work again.
func TestNoAnswer(t *testing.T) {
	for _, together := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			var calls, refused, freed, closed atomic.Int32
			result := unsafe.Pointer(new(int64))
			shared := newGate(func(p unsafe.Pointer) {
				if p == result {
					freed.Add(1)
				}
			}, func(windows.Handle) { closed.Add(1) })
			ended := make(chan struct{})
			scan := func() error {
				client := &Client{handle: 1, gate: shared}
				defer client.Close()
				_, err := client.ask(t.Context(), "scan", func(uintptr) answer {
					calls.Add(1)
					<-ended
					return answer{data: result}
				})
				if errors.Is(err, ErrNoAnswer) {
					refused.Add(1)
				}
				return err
			}
			begun := time.Now()
			var scans sync.WaitGroup
			for range 50 {
				if together {
					scans.Go(func() { _ = scan() })
				} else {
					_ = scan()
				}
			}
			scans.Wait()
			if calls.Load() != 1 || refused.Load() != 50 || time.Since(begun) != maxAnswerWait {
				t.Errorf("together %v: %d calls, %d of 50 scans without an answer, after %v",
					together, calls.Load(), refused.Load(), time.Since(begun))
			}
			if closed.Load() != 49 {
				t.Errorf("together %v: %d handles closed, want all but the busy one", together, closed.Load())
			}
			close(ended)
			synctest.Wait()
			if freed.Load() != 1 || closed.Load() != 50 {
				t.Errorf("together %v: the late result was freed %d times, %d handles closed",
					together, freed.Load(), closed.Load())
			}
			if err := scan(); err != nil || calls.Load() != 2 {
				t.Errorf("together %v: after Windows ended the call: %v, %d calls", together, err, calls.Load())
			}
		})
	}
}

// TestAClosedClient: a Client whose handle is gone, by Close or with a call that was
// not answered, never gives the old handle to Windows again.
func TestAClosedClient(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		closed := 0
		shared := newGate(func(unsafe.Pointer) {}, func(windows.Handle) { closed++ })
		lost, shut, ended := &Client{handle: 1, gate: shared}, &Client{handle: 2, gate: shared}, make(chan struct{})
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		_, err := lost.ask(ctx, "scan", func(uintptr) answer { <-ended; return answer{} })
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("the caller's time was up: %v", err)
		}
		if shared.held.Load() {
			t.Error("a caller that gave up counts as Windows not answering")
		}
		close(ended)
		synctest.Wait()
		shut.Close()
		for _, client := range []*Client{lost, shut} {
			for name, call := range everyCall(t, windows.GUID{}) {
				if err = call(client); !errors.Is(err, ErrClosed) {
					t.Errorf("%s = %v, want ErrClosed", name, err)
				}
			}
			client.Close()
		}
		if closed != 2 {
			t.Errorf("%d handles closed, want each once", closed)
		}
	})
}

// TestACallThatComesTooLate does not start, and leaves the Client its handle.
func TestACallThatComesTooLate(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for range 100 { // the turn is free as well, and select picks at random
		client := &Client{handle: 1, gate: newGate(nil, nil)}
		_, err := client.ask(ctx, "scan", func(uintptr) answer {
			t.Error("the call started")
			return answer{}
		})
		if !errors.Is(err, context.Canceled) || client.handle != 1 {
			t.Fatalf("ask = %v, handle %d", err, client.handle)
		}
	}
}

// everyCall is every method that takes an interface.
func everyCall(t *testing.T, guid windows.GUID) map[string]func(client *Client) error {
	t.Helper()
	return map[string]func(client *Client) error{
		"Interface":     func(client *Client) error { _, err := client.Interface(guid); return err },
		"Scan":          func(client *Client) error { return client.Scan(t.Context(), guid) },
		"ScanResults":   func(client *Client) error { _, err := client.ScanResults(guid); return err },
		"Connection":    func(client *Client) error { _, err := client.Connection(guid); return err },
		"RSSI":          func(client *Client) error { _, err := client.RSSI(guid); return err },
		"Profiles":      func(client *Client) error { _, err := client.Profiles(guid); return err },
		"SaveProfile":   func(client *Client) error { return client.SaveProfile(guid, "<secret/>") },
		"DeleteProfile": func(client *Client) error { return client.DeleteProfile(guid, "lab") },
		"Connect":       func(client *Client) error { return client.Connect(t.Context(), guid, "lab") },
		"Disconnect":    func(client *Client) error { return client.Disconnect(t.Context(), guid) },
	}
}

func TestReasonErrorAlwaysSaysSomething(t *testing.T) {
	t.Parallel()
	for _, code := range []uint32{reasonUnknown, 0x48005, 1<<32 - 1} {
		text := (&ReasonError{Code: code}).Error()
		if t.Logf("%#x: %s", code, text); text == "" {
			t.Errorf("%#x has no text", code)
		}
	}
}
