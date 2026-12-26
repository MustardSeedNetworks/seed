package enumerate

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/seed/internal/capture"
)

// oneFrame has the same frame at every read.
type oneFrame struct{ capture.Handle }

func (oneFrame) ReadPacketData() ([]byte, gopacket.CaptureInfo, error) {
	return make([]byte, 60), gopacket.CaptureInfo{}, nil
}

// The capture is stopped while the reader holds a frame that nobody takes. synctest fails
// the test if the reader is still there at the end.
func TestTheReaderEndsWithTheCapture(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		packets := readTaggedPackets(ctx, oneFrame{}, layers.LinkTypeEthernet)
		<-packets
		synctest.Wait()
		stop()
		synctest.Wait()
		if _, open := <-packets; open {
			t.Fatal("the reader goes on")
		}
	})
}
