package enumerate

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/capture"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

const portMAC = "02:00:00:00:00:D1"

// Anybody on the link can send a frame with any address in it.
func TestAnAddressOutsideTheSweptRangesIsNotAsked(t *testing.T) {
	s := newSite(t)
	d := s.deviceDiscovery
	_, own, err := net.ParseCIDR("192.0.2.0/24")
	require.NoError(t, err)
	d.arpScanner.ownSubnet = func() (*net.IPNet, net.IP, error) { return own, net.IP{192, 0, 2, 7}, nil }
	outside := func() bool { return s.Enrich([]*DiscoveredDevice{d.GetDevice(portMAC)})[0].OutsideScan }
	neighbor := &LLDPNeighbor{SourceMAC: portMAC, ManagementAddress: routedDevice, TTL: 3600, LastSeen: time.Now()}
	d.protoManager = NewManagerWithNeighbors([]*LLDPNeighbor{neighbor}, nil, nil)
	s.sweep(t, nil)
	require.Equal(t, routedDevice, d.GetDevice(portMAC).IP, "it is shown")
	require.Zero(t, s.asked.times.Load())
	require.Nil(t, s.profiles()[portMAC])
	require.True(t, outside())

	require.NoError(t, d.SetTargetNetworks([]string{"198.51.100.0/24"}))
	s.sweep(t, nil)
	require.NotZero(t, s.asked.times.Load())
	require.NotNil(t, s.profiles()[portMAC])
	require.False(t, outside())

	require.NoError(t, d.SetTargetNetworks(nil))
	s.sweep(t, nil)
	require.True(t, outside())
	require.False(t, d.Ask(t.Context(), routedDevice, func(context.Context) {}), "the range was removed")

	require.NoError(t, d.SetTargetNetworks([]string{"198.51.100.0/24"}))
	d.StartOver()
	s.sweep(t, nil)
	require.False(t, d.Ask(t.Context(), routedDevice, func(context.Context) {}), "no frame since the link came up")
}

func TestWhichAnnouncedAddressesMayBeAsked(t *testing.T) {
	swept := []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("10.1.0.0/16")}
	for address, want := range map[string]bool{
		"192.0.2.9":          true,
		"::ffff:192.0.2.9":   true,
		"10.1.2.3":           true,
		"10.9.0.1":           false, // private, but no range of ours
		"172.16.0.1":         false,
		"192.168.1.1":        false,
		"169.254.0.9":        false,
		"fd00::1":            false,
		"fe80::1":            true,
		"198.51.100.9":       false,
		"2001:db8::1":        false,
		"192.0.2.0":          false,
		"192.0.2.255":        false, // every device in the range
		"10.1.255.255":       false,
		"255.255.255.255":    false,
		"224.0.0.251":        false,
		"ff02::1":            false,
		"127.0.0.1":          false,
		"::1":                false,
		"0.0.0.0":            false,
		"::":                 false,
		"":                   false,
		"switch.example.com": false,
	} {
		require.Equal(t, want, mayBeHere(address, swept), address)
	}
	require.True(t, mayBeHere("198.51.100.1", []netip.Prefix{netip.MustParsePrefix("198.51.100.0/31")}))
	require.True(t, mayBeHere("169.254.0.9", []netip.Prefix{netip.MustParsePrefix("169.254.0.0/16")}), "without DHCP")
}

func TestNobodyIsAskedBeforeTheFirstSweep(t *testing.T) {
	s := newSite(t)
	never := func(context.Context) { t.Error("asked") }
	require.Error(t, s.profiler.QueueProfile(siteDevice))
	require.False(t, s.deviceDiscovery.Ask(t.Context(), siteDevice, never))
	alone := NewDeviceDiscovery("test0") // without a profiler
	require.False(t, alone.Ask(t.Context(), siteDevice, never))
}

func TestNothingIsSentWithoutALink(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		svc := m.service()
		defer svc.endRetry()
		require.NoError(t, svc.Scan(t.Context()))
		<-m.started
		there := func() bool { return m.Ask(t.Context(), "192.0.2.2", func(context.Context) {}) }
		require.True(t, there())
		svc.LinkDown("test1", 1)
		require.True(t, there(), "another interface")

		done := m.scanInBackground(t.Context())
		<-m.started
		svc.LinkDown("test0", 2)
		require.False(t, there())
		require.ErrorIs(t, <-done, errLinkDown)
		require.ErrorIs(t, svc.Scan(t.Context()), errLinkDown, "by hand or by the timer")
		require.False(t, there())
		require.Empty(t, m.started)

		require.NoError(t, svc.LinkUp(t.Context(), "test0", 3))
		require.True(t, there())
	})
}

// Each callback runs on its own, so that of an older event can come later.
func TestAnOlderEventDoesNotUndoANewerOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		svc := m.service()
		defer svc.endRetry()
		require.NoError(t, svc.LinkUp(t.Context(), "test0", 2))
		svc.LinkDown("test0", 1)
		require.NoError(t, svc.Scan(t.Context()))
		require.True(t, m.Ask(t.Context(), "192.0.2.2", func(context.Context) {}))

		svc.LinkDown("test0", 4)
		require.NoError(t, svc.LinkUp(t.Context(), "test0", 3))
		require.ErrorIs(t, svc.Scan(t.Context()), errLinkDown)

		require.NoError(t, svc.LinkUp(t.Context(), "test1", 5))
		require.NoError(t, svc.Scan(t.Context()), "nobody watches the link of this one any more")
	})
}

func TestAPauseEndsWithTheInterface(t *testing.T) {
	begins := errors.New("the scan begins")
	d := NewDeviceDiscovery("")
	d.SetScanGate(func(string) error { return begins })
	d.setLink("", false, 1)
	require.ErrorIs(t, d.Scan(t.Context()), begins, "none was chosen yet")
	d = NewDeviceDiscovery("nonexistent999")
	d.SetScanGate(func(string) error { return begins })
	d.setLink("nonexistent999", false, 1)
	require.ErrorIs(t, d.Scan(t.Context()), errLinkDown)
	require.NoError(t, d.SetInterface(realInterface(t)))
	require.ErrorIs(t, d.Scan(t.Context()), begins, "another one was chosen")
}

// The link monitor moves to the new interface first, and reports its link only once.
func TestALinkThatIsDownBeforeTheInterfaceIsChosen(t *testing.T) {
	begins := errors.New("the scan begins")
	d, chosen := NewDeviceDiscovery("nonexistent999"), realInterface(t)
	d.SetScanGate(func(string) error { return begins })
	d.setLink(chosen, false, 1)
	require.ErrorIs(t, d.Scan(t.Context()), begins, "it is not the one in use")
	require.NoError(t, d.SetInterface(chosen))
	require.ErrorIs(t, d.Scan(t.Context()), errLinkDown)
	d.setLink(chosen, true, 2)
	require.ErrorIs(t, d.Scan(t.Context()), begins)
}

// It stays refused until somebody does something, which can take days.
func TestARefusedScanIsNoErrorOfTheNetwork(t *testing.T) {
	s := newSite(t)
	s.LinkDown("test0", 1)
	err := s.Scan(t.Context())
	require.ErrorIs(t, err, errLinkDown)
	require.Equal(t, slog.LevelDebug, ScanFailureLevel(err))
	s.deviceDiscovery.setLink("test0", true, 2)
	notApproved := errors.New("not approved")
	s.deviceDiscovery.SetScanGate(func(string) error { return notApproved })
	err = s.Scan(t.Context())
	require.ErrorIs(t, err, notApproved)
	require.Equal(t, slog.LevelDebug, ScanFailureLevel(err))
	require.Zero(t, s.metrics.GetSnapshot().ARPErrors)
	require.Equal(t, slog.LevelWarn, ScanFailureLevel(errors.New("permission denied")))
}

// busyHandle always has a frame. Its Close waits for the reader, as that of libpcap does.
type busyHandle struct {
	capture.Handle

	mu     sync.RWMutex
	closed bool
	frame  []byte
}

func (h *busyHandle) ReadPacketData() ([]byte, gopacket.CaptureInfo, error) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.closed {
		return nil, gopacket.CaptureInfo{}, io.EOF
	}
	time.Sleep(10 * time.Microsecond)
	return h.frame, gopacket.CaptureInfo{}, nil
}
func (h *busyHandle) SetBPFFilter(string) error { return nil }
func (h *busyHandle) LinkType() layers.LinkType { return layers.LinkTypeEthernet }
func (h *busyHandle) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
}

type busyOpener struct{ frame []byte }

func (o busyOpener) OpenLive(string, int32, bool, time.Duration) (capture.Handle, error) {
	return &busyHandle{frame: o.frame}, nil
}

// Each frame asks for the locks that are held while the captures are closed.
func TestTheInterfaceChangesWhileFramesArrive(t *testing.T) {
	iface := realInterface(t)
	d := NewDeviceDiscovery(iface, WithCapture(busyOpener{lldpFrame(t, "10.0.0.9").Data()}))
	d.setProfiler(discovery.NewDeviceProfiler(discovery.DefaultProfilerConfig(), nil))
	d.setPassiveOnly(true)
	require.NoError(t, d.protoManager.Start())
	defer d.protoManager.Stop()
	done := make(chan error, 1)
	go func() {
		for i := range uint64(50) {
			if err := d.SetInterface(iface); err != nil {
				done <- err
				return
			}
			d.setLink(iface, i%2 == 0, i+1)
			d.StartOver()
			time.Sleep(time.Millisecond)
		}
		done <- nil
	}()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(30 * time.Second):
		t.Fatal("the frames and the change wait for each other")
	}
	require.Eventually(t, func() bool { return len(d.protoManager.GetNeighbors()) > 0 },
		10*time.Second, time.Millisecond, "the last change forgot the frames before it")
}

func (s *Service) endRetry() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.running = false
	s.endRetryLocked()
}

// The rescan interval is 0, so nothing else would sweep.
func TestASweepIsTriedAgainUntilOneHasEnded(t *testing.T) {
	for name, begin := range map[string]func(*Service, context.Context) error{
		"at the start": (*Service).Scan,
		"link up":      (*Service).Rescan,
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m := newMovingComputer(t)
				svc := m.service()
				tries, fails := 0, 6
				var at []time.Duration
				start := time.Now()
				m.SetScanGate(func(string) error {
					tries++
					at = append(at, time.Since(start))
					if tries <= fails {
						return errors.New("not now")
					}
					return nil
				})

				require.Error(t, begin(svc, t.Context()))
				time.Sleep(time.Hour)
				synctest.Wait()
				require.Equal(t, []time.Duration{
					0, 5 * time.Second, 15 * time.Second, 35 * time.Second,
					75 * time.Second, 135 * time.Second, 195 * time.Second,
				}, at)
				require.False(t, m.awaitsSweep())
				require.True(t, m.Ask(t.Context(), "192.0.2.2", func(context.Context) {}))
				require.Nil(t, svc.retry)
			})
		})
	}
}

// Another caller began the scan that starts over, and gets its error.
func TestARescanIsTriedAgainAlthoughAnotherBeganTheScan(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		svc := m.service()
		done := m.scanInBackground(t.Context())
		<-m.started
		m.setNoIP(true)
		require.NoError(t, svc.Rescan(t.Context()))
		require.Error(t, <-done)
		m.setNoIP(false)
		time.Sleep(time.Hour)
		synctest.Wait()
		require.Len(t, m.macsStored(t), 2)
	})
}

// The caller of the scan went away in the moment in which it was to start over.
func TestADroppedScanIsTriedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		svc := m.service()
		require.NoError(t, svc.scanWith(t.Context(), func(context.Context) error {
			m.StartOver()
			return nil
		}))
		time.Sleep(time.Hour)
		synctest.Wait()
		require.Len(t, m.macsStored(t), 2)
	})
}

// Nobody sweeps, so whose frames arrive are there.
func TestWithoutSweepsWhoIsHeardIsAsked(t *testing.T) {
	s := newSite(t)
	d := s.deviceDiscovery
	s.cfg.NetworkDiscovery.Options = config.DiscoveryOptions{}
	require.NoError(t, s.applyOptions(&s.cfg.NetworkDiscovery.Options))
	require.NoError(t, d.SetTargetNetworks([]string{"192.0.2.0/24"}))
	frame := func(address string) {
		d.protoManager.lldp.processPacket(lldpFrame(t, address), 0)
		require.Eventually(t, func() bool {
			d.heard.mu.Lock()
			defer d.heard.mu.Unlock()
			return !d.heard.due
		}, 10*time.Second, time.Millisecond)
		d.hearMu.Lock() // it has begun, and holds this until it ends
		defer d.hearMu.Unlock()
	}
	ask := func(address string) bool { return d.Ask(t.Context(), address, func(context.Context) {}) }

	require.False(t, ask(siteDevice))
	frame(siteDevice)
	require.True(t, ask(siteDevice))
	require.False(t, ask(siteGateway))
	require.NoError(t, s.profiler.QueueProfile(siteDevice))
	require.Eventually(t, func() bool { return s.profiler.IsProfiled(siteDevice) }, 10*time.Second, time.Millisecond)

	s.LinkDown("test0", 1)
	require.False(t, ask(siteDevice))
	frame(siteDevice)
	require.False(t, ask(siteDevice), "nothing is sent without a link")
	require.NoError(t, s.LinkUp(t.Context(), "test0", 2))
	require.False(t, ask(siteDevice), "it was heard before")
	require.False(t, s.profiler.IsProfiled(siteDevice), "nothing tells whether it is the same network")
	frame(siteDevice)
	require.True(t, ask(siteDevice))
	frame(routedDevice)
	require.False(t, ask(routedDevice))
	require.NoError(t, d.SetTargetNetworks([]string{"192.0.2.0/24", "198.51.100.0/24"}))
	require.True(t, ask(routedDevice))
	require.NoError(t, d.SetTargetNetworks([]string{"192.0.2.0/24"}))
	require.False(t, ask(routedDevice))
}

func TestManyFramesAreLookedAtOnceASecond(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewDeviceDiscovery("test0")
		d.setProfiler(discovery.NewDeviceProfiler(discovery.DefaultProfilerConfig(), nil))
		d.setPassiveOnly(true)
		_, own, err := net.ParseCIDR("192.0.2.0/24")
		require.NoError(t, err)
		var looks atomic.Int32
		d.arpScanner.ownSubnet = func() (*net.IPNet, net.IP, error) {
			looks.Add(1)
			return own, net.IP{192, 0, 2, 7}, nil
		}
		frame := func(address string) {
			d.protoManager.lldp.processPacket(lldpFrame(t, address), 0)
			synctest.Wait()
		}
		ask := func(address string) bool { return d.Ask(t.Context(), address, func(context.Context) {}) }

		frame(siteGateway)
		require.True(t, ask(siteGateway), "the first one at once")
		for range 100 {
			frame(siteGateway)
		}
		frame(siteDevice)
		require.EqualValues(t, 1, looks.Load())
		require.False(t, ask(siteDevice))
		time.Sleep(hearInterval)
		synctest.Wait()
		require.EqualValues(t, 2, looks.Load())
		require.True(t, ask(siteDevice), "no frame is lost")
	})
}

func TestTheNetworkChangesWhileTheRangesAreRead(t *testing.T) {
	d := NewDeviceDiscovery("test0")
	d.setProfiler(discovery.NewDeviceProfiler(discovery.DefaultProfilerConfig(), nil))
	d.setPassiveOnly(true)
	d.protoManager = NewManagerWithNeighbors([]*LLDPNeighbor{
		{SourceMAC: portMAC, ManagementAddress: siteDevice, TTL: 3600, LastSeen: time.Now().Add(time.Hour)},
	}, nil, nil)
	first := true
	d.arpScanner.ownSubnet = func() (*net.IPNet, net.IP, error) {
		if !first {
			return nil, nil, errors.New("another network")
		}
		first = false
		d.StartOver()
		return &net.IPNet{IP: net.IP{192, 0, 2, 0}, Mask: net.CIDRMask(24, 32)}, net.IP{192, 0, 2, 7}, nil
	}
	d.hearNeighbors()
	require.False(t, d.Ask(t.Context(), siteDevice, func(context.Context) {}), "these are the ranges of the one before")
}

func TestWithSweepsAFrameAloneIsNotEnough(t *testing.T) {
	s := newSite(t)
	s.deviceDiscovery.StartOver()
	s.deviceDiscovery.protoManager.lldp.processPacket(lldpFrame(t, siteDevice), 0)
	require.Error(t, s.profiler.QueueProfile(siteDevice), "the network may be another")
}

// The system goes on calling a device reachable that was heard on the network before.
func TestAnEntryOfTheNetworkBeforeDoesNotCount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		s := m.arpScanner
		require.NoError(t, m.Scan(t.Context()))
		s.leftOvers.doubt()
		s.noteLeftOvers("192.0.2.1")
		require.Empty(t, s.neighboursHeardDuring(func() { time.Sleep(2 * neighbourPoll) }))
		s.swept = map[string]bool{"192.0.2.2": false}
		entry := func(mac string) *ARPEntry {
			return &ARPEntry{IP: "192.0.2.2", MAC: mac, State: neighReachable}
		}
		left, other := entry(oldDevice), entry(newDevice)
		s.markHeard([]*ARPEntry{left, other}, time.Now())
		require.Zero(t, left.LastSeen)
		require.NotZero(t, other.LastSeen, "it was not there before")
		require.Equal(t, []string{"192.0.2.2"}, s.addressesNotAsked(), "so it is not taken for gone")

		s.swept["192.0.2.2"] = true
		s.markHeard([]*ARPEntry{left}, time.Now())
		require.NotZero(t, left.LastSeen, "it answered")

		s.swept["192.0.2.2"] = false
		time.Sleep(leftOverTime)
		left = entry(oldDevice)
		s.markHeard([]*ARPEntry{left}, time.Now())
		require.NotZero(t, left.LastSeen, "it was heard since")
	})
}

// While the table is read, and if it cannot be read, each entry may be one of them.
func TestAllAreInDoubtUntilTheTableIsRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		s := m.arpScanner
		require.NoError(t, m.Scan(t.Context()))
		entry := &ARPEntry{IP: "192.0.2.9", MAC: newDevice}
		require.False(t, s.leftOver(entry))
		read := s.readNeighbours
		s.readNeighbours = func() ([]*ARPEntry, error) {
			require.True(t, s.leftOver(entry))
			return nil, errors.New("not now")
		}
		m.StartOver()
		require.True(t, s.leftOver(entry))

		s.readNeighbours = func() ([]*ARPEntry, error) {
			s.leftOvers.doubt() // the network changes again
			return nil, nil
		}
		s.noteLeftOvers("")
		require.True(t, s.leftOver(entry))
		s.readNeighbours = read
		s.noteLeftOvers("")
		require.False(t, s.leftOver(entry), "it was not there")

		s.readNeighbours = func() ([]*ARPEntry, error) { return nil, errors.New("not now") }
		require.NoError(t, m.SetInterface(realInterface(t)))
		require.True(t, s.leftOver(entry), "another interface was chosen")
	})
}

// Nothing else would sweep: the rescan interval is 0.
func TestWhoIsInDoubtIsLookedForOnceItCanBeTold(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		svc := m.service()
		sweeps := 0
		m.SetScanGate(func(string) error { sweeps++; return nil })
		require.NoError(t, svc.Scan(t.Context()))
		time.Sleep(time.Hour)
		require.Equal(t, 1, sweeps, "nobody is in doubt")

		m.mu.Lock()
		m.silent = true
		m.mu.Unlock()
		require.NoError(t, svc.Rescan(t.Context()))
		require.False(t, m.Ask(t.Context(), "192.0.2.2", func(context.Context) {}))
		time.Sleep(leftOverTime)
		synctest.Wait()
		time.Sleep(time.Minute)
		synctest.Wait()
		require.True(t, m.Ask(t.Context(), "192.0.2.2", func(context.Context) {}))
		require.Equal(t, 3, sweeps)
		time.Sleep(time.Hour)
		require.Equal(t, 3, sweeps)
	})
}

// The system may have asked for the new gateway before Seed notices the change.
func TestANewGatewayTellsTheNetworkAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		require.NoError(t, m.Scan(t.Context()))
		m.moveTo(newGateway, newDevice)
		m.StartOver()
		require.False(t, m.arpScanner.leftOver(&ARPEntry{IP: "192.0.2.1", MAC: newGateway}))
		m.moveTo(oldGateway, oldDevice)
		m.StartOver()
		require.True(t, m.arpScanner.leftOver(&ARPEntry{IP: "192.0.2.1", MAC: oldGateway}))
	})
}

// lldpFrame is what a switch with the management address sends.
func lldpFrame(t *testing.T, address string) gopacket.Packet {
	t.Helper()
	ip := netip.MustParseAddr(address).As4()
	frame := []byte{
		0x01, 0x80, 0xc2, 0, 0, 0x0e, 0x02, 0, 0, 0, 0, 0xd1, 0x88, 0xcc,
		0x02, 7, 4, 0x02, 0, 0, 0, 0, 0xd1, // chassis
		0x04, 2, 7, '1', // port
		0x06, 2, 0, 120, // for how long
		0x10, 12, 5, 1, ip[0], ip[1], ip[2], ip[3], 1, 0, 0, 0, 0, 0,
		0, 0,
	}
	return gopacket.NewPacket(frame, layers.LayerTypeEthernet, gopacket.Default)
}
