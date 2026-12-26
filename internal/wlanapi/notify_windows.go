// SPDX-License-Identifier: BUSL-1.1

package wlanapi

import (
	"fmt"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The notifications of the auto configuration module that a caller waits for.
const (
	sourceNone = 0
	sourceACM  = 0x08

	acmScanComplete          = 7
	acmScanFail              = 8
	acmConnectionComplete    = 10
	acmConnectionAttemptFail = 11
	acmDisconnected          = 21
)

// event is one notification about the interface a listener asked for.
type event struct {
	code uint32
	// mode, profile and reason belong to the events of a connection.
	mode    uint32
	profile string
	reason  uint32
}

type listener struct {
	guid   windows.GUID
	events chan event
}

// listeners has the waiting calls by the number that Windows hands back to the
// callback, which cannot be given a Go pointer.
var listeners = struct {
	sync.Mutex
	last  uintptr
	byKey map[uintptr]listener
}{byKey: map[uintptr]listener{}}

// callback runs on a thread of Windows. One is made for the life of the program,
// because Go never frees the ones it makes.
var callback = sync.OnceValue(func() uintptr {
	return syscall.NewCallback(func(data *wlanNotificationData, key uintptr) uintptr {
		notify(data, key)
		return 0
	})
})

// notify hands a notification to the listener with key. It never waits: Windows
// would wait too.
func notify(data *wlanNotificationData, key uintptr) {
	if data == nil || data.source != sourceACM {
		return
	}
	switch data.code {
	case acmScanComplete, acmScanFail, acmConnectionComplete, acmConnectionAttemptFail, acmDisconnected:
	default:
		return
	}
	listeners.Lock()
	l, ok := listeners.byKey[key]
	listeners.Unlock()
	if !ok || l.guid != data.guid {
		return
	}
	select {
	case l.events <- eventFrom(data):
	default:
	}
}

func eventFrom(data *wlanNotificationData) event {
	e := event{code: data.code}
	switch data.code {
	case acmConnectionComplete, acmConnectionAttemptFail:
		if uintptr(data.dataSize) < unsafe.Sizeof(wlanConnectionNotificationData{}) {
			// Without the reason this cannot count as a success.
			e.reason = reasonUnknown
			return e
		}
		about := (*wlanConnectionNotificationData)(data.data)
		e.mode, e.profile, e.reason = about.mode, windows.UTF16ToString(about.profile[:]), about.reason
	}
	return e
}

// listen reports what happens on the interface until stop is called. It comes
// before the call that causes the events, which can come before that call returns.
func (c *Client) listen(guid windows.GUID) (<-chan event, func(), error) {
	const room = 64 // far more than one scan or one attempt to connect reports
	events := make(chan event, room)
	listeners.Lock()
	listeners.last++
	key := listeners.last
	listeners.byKey[key] = listener{guid: guid, events: events}
	listeners.Unlock()
	forget := func() {
		listeners.Lock()
		delete(listeners.byKey, key)
		listeners.Unlock()
	}
	if err := c.register(sourceACM, callback(), key); err != nil {
		forget()
		return nil, nil, err
	}
	return events, func() {
		forget()
		_ = c.register(sourceNone, 0, 0)
	}, nil
}

func (c *Client) register(source uint32, call, key uintptr) error {
	if c.handle == 0 {
		return ErrClosed
	}
	ret, _, _ := procRegisterNotification.Call(uintptr(c.handle), uintptr(source), 0, call, key, 0, 0)
	if ret != 0 {
		return fmt.Errorf("wlanapi: ask for notifications: %w", windows.Errno(ret))
	}
	return nil
}
