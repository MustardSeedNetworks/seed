package snmpclient_test

import (
	"net"
	"net/netip"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/polling/snmp"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/snmpclient"
)

// A link-local address needs its zone, which is an interface by name or, usual on Windows,
// by number.
func TestAnAgentAtALinkLocalAddressAnswers(t *testing.T) {
	t.Parallel()
	address, link := ownLinkLocal(t)
	port := answerSysName(t, address.WithZone(link.Name))
	for _, zone := range []string{link.Name, strconv.Itoa(link.Index)} {
		client, err := snmpclient.NewFactory(snmpclient.Options{Port: port, Timeout: 5 * time.Second})(
			snmp.Target{IPAddress: address.WithZone(zone).String(), SNMPVersion: "v2c"},
			snmp.ResolvedCredentials{SNMPCommunity: "test"},
		)
		require.NoError(t, err)
		answer, err := client.Get(t.Context(), []string{"1.3.6.1.2.1.1.5.0"})
		require.NoError(t, err, "zone %q", zone)
		require.Len(t, answer, 1)
		require.Equal(t, "core-sw", string(answer[0].Value.([]byte)))
	}
}

// ownLinkLocal is a link-local address of this computer. The CI jobs that set
// SEED_NEEDS_LINK_LOCAL have one, so there a lack of it fails the test. The container of the
// Linux backend job has none.
func ownLinkLocal(t *testing.T) (netip.Addr, net.Interface) {
	t.Helper()
	links, err := net.Interfaces()
	require.NoError(t, err)
	for _, link := range links {
		if link.Flags&net.FlagUp == 0 {
			continue
		}
		addresses, addrErr := link.Addrs()
		require.NoError(t, addrErr)
		for _, address := range addresses {
			prefix, parseErr := netip.ParsePrefix(address.String())
			if parseErr != nil || !prefix.Addr().Is6() || !prefix.Addr().IsLinkLocalUnicast() {
				continue
			}
			t.Logf("%s on %q, interface %d", prefix.Addr(), link.Name, link.Index)
			return prefix.Addr(), link
		}
	}
	if os.Getenv("SEED_NEEDS_LINK_LOCAL") != "" {
		t.Fatal("this computer has no link-local IPv6 address")
	}
	t.Skip("this computer has no link-local IPv6 address")
	return netip.Addr{}, net.Interface{}
}

// answerSysName answers each request at address with the name core-sw.
func answerSysName(t *testing.T, address netip.Addr) uint16 {
	t.Helper()
	conn, err := net.ListenUDP("udp6", net.UDPAddrFromAddrPort(netip.AddrPortFrom(address, 0)))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	go func() {
		buf := make([]byte, 2048)
		for {
			n, from, readErr := conn.ReadFromUDPAddrPort(buf)
			if readErr != nil {
				return
			}
			request, decodeErr := (&gosnmp.GoSNMP{Version: gosnmp.Version2c}).SnmpDecodePacket(buf[:n])
			if decodeErr != nil {
				t.Errorf("decode the request: %v", decodeErr)
				return
			}
			answer, encodeErr := (&gosnmp.SnmpPacket{
				Version: gosnmp.Version2c, Community: request.Community, PDUType: gosnmp.GetResponse,
				RequestID: request.RequestID,
				Variables: []gosnmp.SnmpPDU{{Name: request.Variables[0].Name, Type: gosnmp.OctetString, Value: "core-sw"}},
			}).MarshalMsg()
			if encodeErr != nil {
				t.Errorf("encode the answer: %v", encodeErr)
				return
			}
			if _, writeErr := conn.WriteToUDPAddrPort(answer, from); writeErr != nil {
				t.Errorf("answer: %v", writeErr)
				return
			}
		}
	}()
	return conn.LocalAddr().(*net.UDPAddr).AddrPort().Port()
}
