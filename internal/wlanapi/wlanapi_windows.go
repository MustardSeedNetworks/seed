// SPDX-License-Identifier: BUSL-1.1

package wlanapi

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	// ErrLocationDenied means Windows did not name a network, because its location
	// permission does not cover this process.
	ErrLocationDenied = errors.New("wlanapi: Windows' location permission does not cover this program")

	// ErrNoAnswer means that Windows did not answer in time. While nobody has decided
	// about the location permission, a call that names a network waits, and a service's
	// question is seen by nobody. The Client is closed after it, and until Windows
	// ends that call every other one that names a network fails with this at once.
	ErrNoAnswer = errors.New("no answer from Windows in time")

	// ErrClosed means that the Client was closed, or lost its connection to a call
	// that Windows had not answered when its time, or the caller's, was up.
	ErrClosed = errors.New("wlanapi: the client is closed")

	// ErrServiceOff means that the WLAN AutoConfig service is not running, or that
	// this Windows does not have it.
	ErrServiceOff = errors.New("wlanapi: the WLAN AutoConfig service is not running")

	// ErrNoInterface means the computer has no Wi-Fi adapter with that GUID.
	ErrNoInterface = errors.New("wlanapi: no such Wi-Fi interface")

	// ErrNotConnected means the interface is in no network.
	ErrNotConnected = errors.New("wlanapi: not connected")

	// ErrScanFailed means the radio gave the scan up. What was heard before is
	// still in [Client.ScanResults].
	ErrScanFailed = errors.New("wlanapi: the scan failed")

	// ErrNoProfile means the interface has no saved network of that name.
	ErrNoProfile = errors.New("wlanapi: no such saved network")
)

// reasonUnknown is WLAN_REASON_CODE_UNKNOWN.
const reasonUnknown = 0x10001

// ReasonError is a refusal that Windows gives a reason for, such as a wrong
// password.
type ReasonError struct {
	// Code is the WLAN_REASON_CODE.
	Code uint32
}

// Error is Windows' own text for the reason, in its display language.
func (e *ReasonError) Error() string {
	var text [512]uint16
	if procReasonCodeToString.Find() == nil {
		_, _, _ = procReasonCodeToString.Call(
			uintptr(e.Code), uintptr(len(text)), uintptr(unsafe.Pointer(&text[0])), 0)
	}
	if reason := windows.UTF16ToString(text[:]); reason != "" {
		return reason
	}
	return fmt.Sprintf("WLAN reason code %#x", e.Code)
}

// Interface is one Wi-Fi adapter.
type Interface struct {
	GUID windows.GUID
	// Description is what the driver calls the adapter. Two adapters of one kind
	// can share it.
	Description string
	Connected   bool

	state uint32
}

// idle: the interface is in no network, and is not joining one either.
func (i Interface) idle() bool { return i.state == stateNotReady || i.state == stateDisconnected }

// BSS is one access point's network in Windows' scan table.
type BSS struct {
	SSID    []byte
	BSSID   net.HardwareAddr
	RSSI    int // dBm
	FreqMHz int
	// Capability and IEs are for dot11.ParseBSS.
	Capability uint16
	IEs        []byte

	// SeenAgo is how long before the read the radio last heard this BSS, valid
	// when HasSeenAgo. Windows keeps entries for a while after the scan that found
	// them, so an entry alone does not say the BSS is there now. Without HasSeenAgo
	// the age is unknown, not zero.
	SeenAgo    time.Duration
	HasSeenAgo bool
}

// Auth is a DOT11_AUTH_ALGORITHM.
type Auth uint32

// The ways to sign in to a network that Windows tells apart.
const (
	AuthOpen              Auth = 1
	AuthSharedKey         Auth = 2
	AuthWPA               Auth = 3
	AuthWPAPSK            Auth = 4
	AuthWPANone           Auth = 5
	AuthRSNA              Auth = 6 // WPA2 with 802.1X
	AuthRSNAPSK           Auth = 7
	AuthWPA3Enterprise192 Auth = 8
	AuthWPA3SAE           Auth = 9
	AuthOWE               Auth = 10
	AuthWPA3Enterprise    Auth = 11
)

// Cipher is a DOT11_CIPHER_ALGORITHM.
type Cipher uint32

// CipherNone means that the connection is not encrypted.
const CipherNone Cipher = 0

// Connection is the network an interface is in.
type Connection struct {
	// Profile is the saved network that was used.
	Profile string
	SSID    []byte
	BSSID   net.HardwareAddr
	// RxMbps and TxMbps are 0 when Windows does not know them.
	RxMbps, TxMbps float64
	Auth           Auth
	Cipher         Cipher
}

var (
	wlanapi                  = windows.NewLazySystemDLL("wlanapi.dll")
	procOpenHandle           = wlanapi.NewProc("WlanOpenHandle")
	procCloseHandle          = wlanapi.NewProc("WlanCloseHandle")
	procFreeMemory           = wlanapi.NewProc("WlanFreeMemory")
	procRegisterNotification = wlanapi.NewProc("WlanRegisterNotification")
	procReasonCodeToString   = wlanapi.NewProc("WlanReasonCodeToString")
	procEnumInterfaces       = wlanapi.NewProc("WlanEnumInterfaces")
	procQueryInterface       = wlanapi.NewProc("WlanQueryInterface")
	procScan                 = wlanapi.NewProc("WlanScan")
	procGetNetworkBssList    = wlanapi.NewProc("WlanGetNetworkBssList")
	procGetProfileList       = wlanapi.NewProc("WlanGetProfileList")
	procSetProfile           = wlanapi.NewProc("WlanSetProfile")
	procDeleteProfile        = wlanapi.NewProc("WlanDeleteProfile")
	procConnect              = wlanapi.NewProc("WlanConnect")
	procDisconnect           = wlanapi.NewProc("WlanDisconnect")
)

const (
	clientVersion = 2 // Windows Vista and later

	bssTypeInfrastructure = 1
	bssTypeAny            = 3
	modeProfile           = 0

	opcodeCurrentConnection = 7
	opcodeRSSI              = 0x10000102

	maxAnswerWait = 10 * time.Second

	// How long an operation may take when the caller's context allows more. A scan
	// is meant to end within 4 seconds, and Windows gives a connection up by itself.
	maxScanWait       = 30 * time.Second
	maxConnectWait    = time.Minute
	maxDisconnectWait = 10 * time.Second
)

// Client is an open connection to the WLAN AutoConfig service. It must not be
// used by several goroutines at once.
type Client struct {
	handle windows.Handle // 0 once it is closed, or left to a call without an answer
	gate   *gate
}

// Open connects to the service. The caller closes the Client.
func Open() (*Client, error) {
	// A Windows Server without the Wi-Fi feature has no wlanapi.dll.
	if err := wlanapi.Load(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrServiceOff, err)
	}
	var negotiated uint32
	var handle windows.Handle
	ret, _, _ := procOpenHandle.Call(
		clientVersion, 0, uintptr(unsafe.Pointer(&negotiated)), uintptr(unsafe.Pointer(&handle)))
	if err := failure("open", windows.Errno(ret)); err != nil {
		return nil, err
	}
	return &Client{handle: handle, gate: everyClient}, nil
}

// Close ends the connection. Every later call fails with [ErrClosed].
func (c *Client) Close() {
	if handle := c.giveUpHandle(); handle != 0 {
		c.gate.closeHandle(handle)
	}
}

func (c *Client) giveUpHandle() windows.Handle {
	handle := c.handle
	c.handle = 0
	return handle
}

func closeHandle(handle windows.Handle) { _, _, _ = procCloseHandle.Call(uintptr(handle), 0) }

// answer is what a call that names a network gave.
type answer struct {
	data unsafe.Pointer
	size uint32
	code windows.Errno
}

// gate lets one call at a time name a network. A call that Windows holds up keeps a
// thread of the program until it ends, so no other one may join it: the program's
// repeated scans would pile up threads for as long as nobody answers.
type gate struct {
	turn chan struct{}
	held atomic.Bool
	// What gives back Windows' memory and the handle of a call that ended too late.
	free        func(unsafe.Pointer)
	closeHandle func(windows.Handle)
}

func newGate(free func(unsafe.Pointer), closeHandle func(windows.Handle)) *gate {
	return &gate{turn: make(chan struct{}, 1), free: free, closeHandle: closeHandle}
}

// everyClient's calls share a gate: Windows' question is about the program.
var everyClient = newGate(free, closeHandle)

// enter waits for the turn to make a call.
func (g *gate) enter(ctx context.Context) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	if g.held.Load() {
		return ErrNoAnswer
	}
	ctx, cancel := context.WithTimeoutCause(ctx, maxAnswerWait, ErrNoAnswer)
	defer cancel()
	select {
	case g.turn <- struct{}{}:
		return nil
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

// ask makes a call that names a network. Windows can hold it up for as long as its
// question about the location permission is unanswered, and nothing ends it earlier.
// So the call has a goroutine of its own, which is left behind then, with the handle.
// When the call ends after all, that goroutine drops the result and opens the gate.
func (c *Client) ask(ctx context.Context, what string, call func(handle uintptr) answer) (answer, error) {
	if c.handle == 0 {
		return answer{}, ErrClosed
	}
	if err := c.gate.enter(ctx); err != nil {
		return answer{}, fmt.Errorf("wlanapi: %s: %w", what, err)
	}
	ctx, cancel := context.WithTimeoutCause(ctx, maxAnswerWait, ErrNoAnswer)
	defer cancel()
	handle, given, gaveUp := c.handle, make(chan answer), make(chan struct{})
	go func() {
		a := call(uintptr(handle))
		select {
		case given <- a:
		case <-gaveUp:
			c.gate.free(a.data)
			c.gate.closeHandle(handle)
			c.gate.held.Store(false)
		}
		<-c.gate.turn
	}()
	select {
	case a := <-given:
		return a, naming(what, a.code)
	case <-ctx.Done():
		c.giveUpHandle()
		cause := context.Cause(ctx)
		// A caller that has gone says nothing about Windows.
		c.gate.held.Store(errors.Is(cause, ErrNoAnswer))
		close(gaveUp)
		return answer{}, fmt.Errorf("wlanapi: %s: %w", what, cause)
	}
}

// Interfaces lists the computer's Wi-Fi adapters.
func (c *Client) Interfaces() ([]Interface, error) {
	if c.handle == 0 {
		return nil, ErrClosed
	}
	var list unsafe.Pointer
	ret, _, _ := procEnumInterfaces.Call(uintptr(c.handle), 0, uintptr(unsafe.Pointer(&list)))
	if err := failure("list the interfaces", windows.Errno(ret)); err != nil {
		return nil, err
	}
	defer free(list)
	return interfacesFrom(list), nil
}

// Interface is the Wi-Fi adapter with that GUID, or [ErrNoInterface].
func (c *Client) Interface(guid windows.GUID) (Interface, error) {
	interfaces, err := c.Interfaces()
	if err != nil {
		return Interface{}, err
	}
	for _, i := range interfaces {
		if i.GUID == guid {
			return i, nil
		}
	}
	return Interface{}, ErrNoInterface
}

// Scan makes the interface look for networks and waits until Windows says that it
// is done. [Client.ScanResults] then has the result. A scan that Windows began by
// itself can end it early; the age of the results tells. The Client can be closed
// when ctx ends first, see [ErrClosed].
func (c *Client) Scan(ctx context.Context, guid windows.GUID) error {
	ctx, cancel := context.WithTimeout(ctx, maxScanWait)
	defer cancel()
	events, stop, err := c.listen(guid)
	if err != nil {
		return err
	}
	defer stop()
	if _, err = c.ask(ctx, "scan", func(handle uintptr) answer {
		ret, _, _ := procScan.Call(handle, uintptr(unsafe.Pointer(&guid)), 0, 0, 0)
		return answer{code: windows.Errno(ret)}
	}); err != nil {
		return err
	}
	return scanned(ctx, events)
}

func scanned(ctx context.Context, events <-chan event) error {
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("wlanapi: scan: %w", ctx.Err())
		case e := <-events:
			switch e.code {
			case acmScanComplete:
				return nil
			case acmScanFail:
				return ErrScanFailed
			}
		}
	}
}

// ScanResults is Windows' scan table for the interface, with what earlier scans found
// and how old it is.
func (c *Client) ScanResults(guid windows.GUID) ([]BSS, error) {
	table, err := c.ask(context.Background(), "read the scan results", func(handle uintptr) answer {
		var list unsafe.Pointer
		ret, _, _ := procGetNetworkBssList.Call(
			handle, uintptr(unsafe.Pointer(&guid)), 0, bssTypeAny, 0, 0, uintptr(unsafe.Pointer(&list)))
		return answer{data: list, code: windows.Errno(ret)}
	})
	if err != nil {
		return nil, err
	}
	defer free(table.data)
	return bssFrom(table.data, time.Now()), nil
}

// Connection is the network the interface is in, or [ErrNotConnected].
func (c *Client) Connection(guid windows.GUID) (Connection, error) {
	found, err := c.query(guid, opcodeCurrentConnection)
	if err != nil {
		return Connection{}, err
	}
	defer free(found.data)
	if uintptr(found.size) < unsafe.Sizeof(wlanConnectionAttributes{}) {
		return Connection{}, fmt.Errorf("wlanapi: read the connection: %d bytes are too few", found.size)
	}
	attrs := (*wlanConnectionAttributes)(found.data)
	if attrs.state != stateConnected {
		return Connection{}, ErrNotConnected
	}
	return connectionFrom(attrs), nil
}

// RSSI is the connected access point's signal in dBm. Some drivers do not
// report it.
func (c *Client) RSSI(guid windows.GUID) (int, error) {
	found, err := c.query(guid, opcodeRSSI)
	if err != nil {
		return 0, err
	}
	defer free(found.data)
	if uintptr(found.size) < unsafe.Sizeof(int32(0)) {
		return 0, fmt.Errorf("wlanapi: read the signal: %d bytes are too few", found.size)
	}
	return int(*(*int32)(found.data)), nil
}

func (c *Client) query(guid windows.GUID, opcode uint32) (answer, error) {
	found, err := c.ask(context.Background(), "read the connection", func(handle uintptr) answer {
		var size uint32
		var data unsafe.Pointer
		ret, _, _ := procQueryInterface.Call(
			handle, uintptr(unsafe.Pointer(&guid)), uintptr(opcode), 0,
			uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&data)), 0)
		return answer{data: data, size: size, code: windows.Errno(ret)}
	})
	if errors.Is(err, windows.ERROR_INVALID_STATE) {
		return answer{}, ErrNotConnected
	}
	return found, err
}

// Profiles are the names of the interface's saved networks, the preferred first.
func (c *Client) Profiles(guid windows.GUID) ([]string, error) {
	if _, err := c.Interface(guid); err != nil { // Windows' own answer is less clear
		return nil, err
	}
	var list unsafe.Pointer
	ret, _, _ := procGetProfileList.Call(
		uintptr(c.handle), uintptr(unsafe.Pointer(&guid)), 0, uintptr(unsafe.Pointer(&list)))
	if err := failure("list the saved networks", windows.Errno(ret)); err != nil {
		return nil, err
	}
	defer free(list)
	return profilesFrom(list), nil
}

// SaveProfile saves a network for all users, given as Windows' WLANProfile XML. It
// replaces one of the same name. The error never holds the XML, which can have a
// password in it.
func (c *Client) SaveProfile(guid windows.GUID, xml string) error {
	const what = "save a network"
	text, err := windows.UTF16PtrFromString(xml)
	if err != nil {
		return fmt.Errorf("wlanapi: %s: %w", what, err)
	}
	if _, err = c.Interface(guid); err != nil {
		return err
	}
	const allUsers, overwrite = 0, 1
	var reason uint32
	ret, _, _ := procSetProfile.Call(
		uintptr(c.handle), uintptr(unsafe.Pointer(&guid)), allUsers, uintptr(unsafe.Pointer(text)),
		0, overwrite, 0, uintptr(unsafe.Pointer(&reason)))
	err = failure(what, windows.Errno(ret))
	if err != nil && reason != 0 {
		return fmt.Errorf("%w: %w", err, &ReasonError{Code: reason})
	}
	return err
}

// DeleteProfile removes a saved network, or returns [ErrNoProfile].
func (c *Client) DeleteProfile(guid windows.GUID, name string) error {
	const what = "remove a saved network"
	text, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return fmt.Errorf("wlanapi: %s: %w", what, err)
	}
	if _, err = c.Interface(guid); err != nil {
		return err
	}
	ret, _, _ := procDeleteProfile.Call(
		uintptr(c.handle), uintptr(unsafe.Pointer(&guid)), uintptr(unsafe.Pointer(text)), 0)
	return usingProfile(what, windows.Errno(ret))
}

// Connect joins the saved network of that name. It returns nil only after Windows
// reported the connection, and a [ReasonError] when Windows reported a refusal. When
// ctx ends first, Windows still goes on trying.
func (c *Client) Connect(ctx context.Context, guid windows.GUID, profile string) error {
	const what = "connect"
	ctx, cancel := context.WithTimeout(ctx, maxConnectWait)
	defer cancel()
	name, err := windows.UTF16PtrFromString(profile)
	if err != nil {
		return fmt.Errorf("wlanapi: %s: %w", what, err)
	}
	events, stop, err := c.listen(guid)
	if err != nil {
		return err
	}
	defer stop()
	if _, err = c.Interface(guid); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return fmt.Errorf("wlanapi: %s: %w", what, ctx.Err())
	}
	params := wlanConnectionParameters{mode: modeProfile, profile: name, bssType: bssTypeInfrastructure}
	ret, _, _ := procConnect.Call(
		uintptr(c.handle), uintptr(unsafe.Pointer(&guid)), uintptr(unsafe.Pointer(&params)), 0)
	if err = usingProfile(what, windows.Errno(ret)); err != nil {
		return err
	}
	return connected(ctx, events, profile)
}

// connected waits for the end of an attempt to join profile. Windows can try
// several access points, and reports each one that fails before the end. A failure
// can also belong to an attempt of Windows' own that this one replaced.
func connected(ctx context.Context, events <-chan event, profile string) error {
	var refused error
	for {
		select {
		case <-ctx.Done():
			return errors.Join(fmt.Errorf("wlanapi: connect: %w", ctx.Err()), refused)
		case e := <-events:
			complete := e.code == acmConnectionComplete
			switch {
			case e.profile != profile || !complete && e.code != acmConnectionAttemptFail:
			case e.reason == 0:
				if complete {
					return nil
				}
			case e.mode == modeProfile:
				refused = &ReasonError{Code: e.reason}
				if complete {
					return refused
				}
			}
		}
	}
}

// Disconnect leaves the network, or stops joining one, and waits until Windows says
// that it is done. Windows does not join one by itself then until [Client.Connect], a
// user or a restart makes it. It returns [ErrNotConnected] when there was nothing to
// leave.
func (c *Client) Disconnect(ctx context.Context, guid windows.GUID) error {
	ctx, cancel := context.WithTimeout(ctx, maxDisconnectWait)
	defer cancel()
	events, stop, err := c.listen(guid)
	if err != nil {
		return err
	}
	defer stop()
	before, err := c.Interface(guid)
	if err != nil {
		return err
	}
	if before.idle() {
		return ErrNotConnected
	}
	if ctx.Err() != nil {
		return fmt.Errorf("wlanapi: disconnect: %w", ctx.Err())
	}
	ret, _, _ := procDisconnect.Call(uintptr(c.handle), uintptr(unsafe.Pointer(&guid)), 0)
	if err = failure("disconnect", windows.Errno(ret)); err != nil {
		return err
	}
	if err = disconnected(ctx, events, !before.Connected); err != nil {
		// Which notification ends an attempt to join is not documented.
		if now, nowErr := c.Interface(guid); nowErr == nil && now.idle() {
			return nil
		}
	}
	return err
}

// disconnected waits for the end of a connection, or of an attempt to join.
func disconnected(ctx context.Context, events <-chan event, joining bool) error {
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("wlanapi: disconnect: %w", ctx.Err())
		case e := <-events:
			if e.code == acmDisconnected || joining && e.code == acmConnectionComplete && e.reason != 0 {
				return nil
			}
		}
	}
}

// naming is the error of a call that names a network, which Windows refuses
// without the location permission.
func naming(what string, code windows.Errno) error {
	if code == windows.ERROR_ACCESS_DENIED {
		return ErrLocationDenied
	}
	return failure(what, code)
}

// usingProfile is the error of a call that takes the name of a saved network.
func usingProfile(what string, code windows.Errno) error {
	if code == windows.ERROR_NOT_FOUND {
		return ErrNoProfile
	}
	return failure(what, code)
}

func failure(what string, code windows.Errno) error {
	switch code {
	case windows.ERROR_SUCCESS:
		return nil
	case windows.ERROR_SERVICE_NOT_ACTIVE:
		return ErrServiceOff
	case windows.ERROR_NOT_FOUND:
		return ErrNoInterface
	default:
		return fmt.Errorf("wlanapi: %s: %w", what, code)
	}
}

func free(p unsafe.Pointer) {
	if p != nil {
		_, _, _ = procFreeMemory.Call(uintptr(p))
	}
}
