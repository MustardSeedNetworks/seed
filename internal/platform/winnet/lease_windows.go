// SPDX-License-Identifier: BUSL-1.1

//go:build windows

package winnet

import (
	"context"
	"errors"
	"fmt"
	"math"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// adapterNameLength is MAX_ADAPTER_NAME.
const adapterNameLength = 128

// endlessLease is what 32 bits of seconds count before they start again.
const endlessLease = (math.MaxUint32 + 1) * time.Second

// indexMap is IP_ADAPTER_INDEX_MAP, how the DHCP client names an adapter.
type indexMap struct {
	index uint32
	name  [adapterNameLength]uint16
}

// ErrNotDHCP is an adapter the DHCP client does not list.
var ErrNotDHCP = errors.New("the adapter has no address from DHCP")

// Lease is when the present lease was given and when it ends, both zero without
// one.
func (a Adapter) Lease() (time.Time, time.Time, error) {
	size := uint32(adapterBufferSize)
	for range readAttempts {
		buffer := make([]uint64, size/wordSize+1)
		first := (*syscall.IpAdapterInfo)(unsafe.Pointer(&buffer[0]))
		err := syscall.GetAdaptersInfo(first, &size)
		switch {
		case err == nil:
			obtained, expires := leaseOf(first, a.Index)
			runtime.KeepAlive(buffer)
			return obtained, expires, nil
		case errors.Is(err, windows.ERROR_NO_DATA):
			return time.Time{}, time.Time{}, nil
		case !errors.Is(err, windows.ERROR_BUFFER_OVERFLOW):
			return time.Time{}, time.Time{}, fmt.Errorf("read the DHCP lease of %s: %w", a.Name, err)
		}
	}
	return time.Time{}, time.Time{}, fmt.Errorf("read the DHCP lease of %s: %w", a.Name, windows.ERROR_BUFFER_OVERFLOW)
}

func leaseOf(first *syscall.IpAdapterInfo, index uint32) (time.Time, time.Time) {
	for info := first; info != nil; info = info.Next {
		if info.Index == index && info.DhcpEnabled != 0 && info.LeaseObtained > 0 {
			// The length is a number of 32 bits, so a lease without an end is
			// over before it starts.
			length := time.Duration(info.LeaseExpires-info.LeaseObtained) * time.Second
			if length < 0 {
				length += endlessLease
			}
			obtained := time.Unix(info.LeaseObtained, 0)
			return obtained, obtained.Add(length)
		}
	}
	return time.Time{}, time.Time{}
}

// Renew asks the DHCP server for the adapter's lease again. The call cannot be
// interrupted, so when ctx ends first it goes on behind.
func (a Adapter) Renew(ctx context.Context) error {
	library := windows.NewLazySystemDLL("iphlpapi.dll")
	adapter, err := a.indexMap(library)
	if err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() {
		status, _, _ := library.NewProc("IpRenewAddress").Call(uintptr(unsafe.Pointer(adapter)))
		if status != 0 {
			done <- fmt.Errorf("renew the DHCP lease of %s: %w", a.Name, windows.Errno(status))
			return
		}
		done <- nil
	}()
	select {
	case err = <-done:
		return err
	case <-ctx.Done():
		return fmt.Errorf("renew the DHCP lease of %s: %w", a.Name, ctx.Err())
	}
}

// indexMap is the DHCP client's name for the adapter.
func (a Adapter) indexMap(library *windows.LazyDLL) (*indexMap, error) {
	size := uint32(adapterBufferSize)
	for range readAttempts {
		buffer := make([]uint64, size/wordSize+1)
		status, _, _ := library.NewProc("GetInterfaceInfo").Call(
			uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&size)))
		err := windows.Errno(status)
		if errors.Is(err, windows.ERROR_INSUFFICIENT_BUFFER) {
			continue
		}
		if errors.Is(err, windows.ERROR_NO_DATA) {
			return nil, fmt.Errorf("%w: %s", ErrNotDHCP, a.Name)
		}
		if status != 0 {
			return nil, fmt.Errorf("list the DHCP adapters: %w", err)
		}
		// IP_INTERFACE_INFO is the number of adapters and then the adapters.
		count := *(*int32)(unsafe.Pointer(&buffer[0]))
		first := (*indexMap)(unsafe.Add(unsafe.Pointer(&buffer[0]), unsafe.Sizeof(count)))
		for _, adapter := range unsafe.Slice(first, count) {
			if a.Index != 0 && adapter.index == a.Index {
				return &adapter, nil
			}
		}
		return nil, fmt.Errorf("%w: %s", ErrNotDHCP, a.Name)
	}
	return nil, fmt.Errorf("list the DHCP adapters: %w", windows.ERROR_INSUFFICIENT_BUFFER)
}
