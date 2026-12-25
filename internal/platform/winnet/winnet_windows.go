// SPDX-License-Identifier: BUSL-1.1

//go:build windows

package winnet

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ErrNoAdapter is an adapter name that Windows does not know.
var ErrNoAdapter = errors.New("no such network adapter")

const (
	// adapterBufferSize is what Microsoft recommends to start with.
	adapterBufferSize = 15 * 1024
	// readAttempts covers adapters that appear between the two calls that ask
	// for the size and for the data.
	readAttempts = 4
	wordSize     = 8
)

// Adapter is one network adapter.
type Adapter struct {
	// Name is the name net.Interface has, such as "Ethernet 2".
	Name string
	// GUID, in braces and capitals, stays when the adapter gets another name.
	GUID string
	// Description is what the driver calls it.
	Description string
	// LinkSpeed is in bits per second, the largest number when unknown.
	LinkSpeed uint64
}

// Adapters reads every adapter.
func Adapters() ([]Adapter, error) {
	const flags = windows.GAA_FLAG_SKIP_ANYCAST | windows.GAA_FLAG_SKIP_MULTICAST
	size := uint32(adapterBufferSize)
	for range readAttempts {
		// In words, for the alignment of the structures.
		buffer := make([]uint64, size/wordSize+1)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buffer[0]))
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, flags, 0, first, &size)
		switch {
		case err == nil:
			adapters := adaptersFrom(first)
			runtime.KeepAlive(buffer)
			return adapters, nil
		case errors.Is(err, windows.ERROR_NO_DATA):
			return nil, nil
		case !errors.Is(err, windows.ERROR_BUFFER_OVERFLOW):
			return nil, fmt.Errorf("read the network adapters: %w", err)
		}
	}
	return nil, fmt.Errorf("read the network adapters: %w", windows.ERROR_BUFFER_OVERFLOW)
}

// AdapterByName reads the adapter called name.
func AdapterByName(name string) (Adapter, error) {
	adapters, err := Adapters()
	if err != nil {
		return Adapter{}, err
	}
	for _, a := range adapters {
		if a.Name == name {
			return a, nil
		}
	}
	return Adapter{}, fmt.Errorf("%w: %s", ErrNoAdapter, name)
}

func adaptersFrom(first *windows.IpAdapterAddresses) []Adapter {
	var adapters []Adapter
	for from := first; from != nil; from = from.Next {
		adapters = append(adapters, Adapter{
			Name:        windows.UTF16PtrToString(from.FriendlyName),
			GUID:        strings.ToUpper(windows.BytePtrToString(from.AdapterName)),
			Description: windows.UTF16PtrToString(from.Description),
			LinkSpeed:   from.TransmitLinkSpeed,
		})
	}
	return adapters
}
