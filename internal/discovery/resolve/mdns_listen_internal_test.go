package resolve

import (
	"bytes"
	"errors"
	"net"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/net/ipv4"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// multicastInterfaces are the up interfaces with IPv4 that can carry a group.
func multicastInterfaces(t *testing.T) []net.Interface {
	t.Helper()
	all, err := net.Interfaces()
	if err != nil {
		t.Fatalf("net.Interfaces: %v", err)
	}
	var usable []net.Interface
	for _, ifi := range all {
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagMulticast == 0 {
			continue
		}
		addrs, addrErr := ifi.Addrs()
		if addrErr != nil {
			t.Fatalf("addresses of %s: %v", ifi.Name, addrErr)
		}
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
				usable = append(usable, ifi)
				break
			}
		}
	}
	if len(usable) == 0 {
		t.Skip("no up interface with IPv4 and MULTICAST on this host")
	}
	return usable
}

// heardOn multicasts packet out of ifi until l has a name for ip. The packets
// have a TTL of 0, so they do not leave this computer.
func heardOn(t *testing.T, l *MDNSListener, ifi net.Interface, packet []byte, ip string) bool {
	t.Helper()
	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		t.Fatalf("sender: %v", err)
	}
	defer func() { _ = conn.Close() }()
	l.mu.Lock()
	delete(l.names, ip) // heard earlier
	l.mu.Unlock()
	p := ipv4.NewPacketConn(conn)
	for _, optErr := range []error{
		p.SetMulticastInterface(&ifi), p.SetMulticastLoopback(true), p.SetMulticastTTL(0),
	} {
		if optErr != nil {
			t.Fatalf("sender on %s: %v", ifi.Name, optErr)
		}
	}
	for range 50 {
		_, err = conn.WriteTo(packet, &net.UDPAddr{IP: net.ParseIP(mdnsIPv4Addr), Port: mdnsPort})
		if errors.Is(err, syscall.EHOSTUNREACH) {
			t.Skipf("this computer cannot send on %s: %v", ifi.Name, err)
		}
		if err != nil {
			t.Fatalf("send on %s: %v", ifi.Name, err)
		}
		time.Sleep(20 * time.Millisecond)
		if _, ok := l.GetName(ip); ok {
			return true
		}
	}
	return false
}

func beside(t *testing.T) []byte {
	t.Helper()
	return packResponse(t, []dnsmessage.Resource{aResource(t, "beside.local.", [4]byte{192, 0, 2, 7})}, nil)
}

// requireHears checks that l has a socket on ifi that hears this computer.
func requireHears(t *testing.T, l *MDNSListener, ifi net.Interface) {
	t.Helper()
	if l.conn == nil {
		t.Fatalf("no socket on %s: %s", ifi.Name, l.failure)
	}
	if !heardOn(t, l, ifi, beside(t), "192.0.2.7") {
		t.Errorf("did not hear an announcement sent by this computer on %s", ifi.Name)
	}
}

// Another product on this computer announces itself like any device, and the
// listener has to hear it on every system.
func TestMDNSListenerHearsThisComputer(t *testing.T) {
	for _, ifi := range multicastInterfaces(t) {
		t.Run(ifi.Name, func(t *testing.T) {
			l := NewMDNSListener(ifi.Name)
			defer l.Stop()
			l.Start()
			requireHears(t, l, ifi)
		})
	}
}

// Hearing this computer means hearing Seed's own queries too, and a query may
// carry the answers its sender already knows.
func TestMDNSListenerTakesNoNameFromAQuery(t *testing.T) {
	msg := dnsmessage.Message{
		Questions: []dnsmessage.Question{{
			Name: dnsmessage.MustNewName("beside.local."), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET,
		}},
		Answers: []dnsmessage.Resource{aResource(t, "beside.local.", [4]byte{192, 0, 2, 7})},
	}
	data, err := msg.Pack()
	if err != nil {
		t.Fatalf("pack query: %v", err)
	}
	l := NewMDNSListener("")
	l.processPacket(data, &net.UDPAddr{IP: net.ParseIP("192.0.2.1"), Port: mdnsPort})
	if names := l.GetNames(); len(names) != 0 {
		t.Errorf("names from a query: %v", names)
	}
}

func TestMDNSListenerMovesToAnotherInterface(t *testing.T) {
	ifi := multicastInterfaces(t)[0]
	l := NewMDNSListener("no-such-interface")
	announce(t, l, "192.0.2.1", aResource(t, "old.local.", [4]byte{192, 0, 2, 1}))
	defer l.Stop()

	l.Start()
	if l.conn != nil {
		t.Fatal("listens somewhere else instead of on the interface it was given")
	}
	l.SetInterface(ifi.Name)
	if names := l.GetNames(); len(names) != 0 {
		t.Errorf("names from the old interface are left: %v", names)
	}
	requireHears(t, l, ifi)

	l.Stop()
	l.SetInterface("")
	if l.conn != nil {
		t.Error("moving a stopped listener started it")
	}
}

// An adapter that is plugged in later, or comes back, is used without a restart.
func TestMDNSListenerFindsItsInterfaceLater(t *testing.T) {
	ifi := multicastInterfaces(t)[0]
	for name, again := range map[string]func(*MDNSListener){
		"next scan":           (*MDNSListener).Refresh,
		"same name set again": func(l *MDNSListener) { l.SetInterface(ifi.Name) },
	} {
		t.Run(name, func(t *testing.T) {
			l := NewMDNSListener("no-such-interface")
			defer l.Stop()
			l.Start()
			l.interfaceName = ifi.Name // as if the adapter had this name all along
			again(l)
			requireHears(t, l, ifi)

			// It came back as another device of the same name.
			old := l.conn
			l.joined++
			again(l)
			requireClosed(t, old)
			requireHears(t, l, ifi)

			listening := l.conn
			again(l)
			if l.conn != listening {
				t.Error("a listener that works was opened again")
			}
		})
	}
}

func TestMDNSListenerDropsASocketItCannotRead(t *testing.T) {
	ifi := multicastInterfaces(t)[0]
	l := NewMDNSListener(ifi.Name)
	defer l.Stop()
	l.Start()
	requireHears(t, l, ifi)

	old := l.conn
	l.lost(old, errors.New("the adapter is gone"))
	requireClosed(t, old)
	if l.conn != nil {
		t.Fatal("keeps the socket")
	}
	l.Refresh()
	requireHears(t, l, ifi)

	listening := l.conn
	l.lost(old, net.ErrClosed)
	if l.conn != listening {
		t.Error("the end of the old socket closed the new one")
	}
}

func TestMDNSListenerLogsAFailureOnce(t *testing.T) {
	var out bytes.Buffer
	if err := logging.InitLogger(&logging.LoggingConfig{Level: "info", Format: "text", Writer: &out}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = logging.InitLogger(nil) })
	l := NewMDNSListener("no-such-interface")
	defer l.Stop()
	l.Start()
	l.Refresh()
	l.Refresh()
	if n := strings.Count(out.String(), "mDNS listener cannot listen"); n != 1 {
		t.Errorf("logged %d times, want once:\n%s", n, out.String())
	}
}

func requireClosed(t *testing.T, conn *net.UDPConn) {
	t.Helper()
	if err := conn.SetReadDeadline(time.Time{}); !errors.Is(err, net.ErrClosed) {
		t.Errorf("the old socket is still open: %v", err)
	}
}

func TestMDNSListenerLeavesOneSocketAfterQuickMoves(t *testing.T) {
	ifi := multicastInterfaces(t)[0]
	l := NewMDNSListener(ifi.Name)
	defer l.Stop()
	l.Start()

	first := l.conn
	l.SetInterface("")
	second := l.conn
	l.SetInterface(ifi.Name)
	requireClosed(t, first)
	requireClosed(t, second)
	requireHears(t, l, ifi)
}
