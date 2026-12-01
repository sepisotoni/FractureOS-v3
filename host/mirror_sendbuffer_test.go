package main

import (
	"context"
	"net"
	"testing"
	"time"
)

// queuedBeforeBlocking returns how many bytes a writer can push into a peer
// that accepts the connection but never reads, before Write stops accepting.
func queuedBeforeBlocking(t *testing.T, dial func(ctx context.Context, network, addr string) (net.Conn, error)) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		if c, err := listener.Accept(); err == nil {
			accepted <- c
		}
	}()
	conn, err := dial(context.Background(), "tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	peer := <-accepted
	defer peer.Close()
	chunk := make([]byte, 16*1024)
	total := 0
	for total < 64<<20 {
		_ = conn.SetWriteDeadline(time.Now().Add(250 * time.Millisecond))
		n, err := conn.Write(chunk)
		total += n
		if err != nil {
			break
		}
	}
	return total
}

func TestMirrorUploadQueueIsBounded(t *testing.T) {
	plain := queuedBeforeBlocking(t, (&net.Dialer{}).DialContext)
	capped := queuedBeforeBlocking(t, mirrorDialContext)
	t.Logf("kernel queued before Write blocked: default dialler %d KB, mirrorDialContext %d KB", plain/1024, capped/1024)
	if capped > 2<<20 {
		t.Fatalf("a stalled link must block Write within about 2 MB, but %d KB were accepted", capped/1024)
	}
	if capped > plain {
		t.Fatalf("the capped dialler must not queue more than the default one (%d KB vs %d KB)", capped/1024, plain/1024)
	}
}

func TestChromeLoopStatsReportSendLoopTiming(t *testing.T) {
	var store chromeFrameStore
	store.put(chromeTestFrame(1, 2, 3))
	dest := make([]byte, mirrorPixelBytes)
	for i := 0; i < 4; i++ {
		if err := store.take(context.Background(), dest); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	avg, max := store.loopStats()
	if avg < 15 || max < avg || max > 500 {
		t.Fatalf("send loop timing implausible: avg %.1f ms, max %.1f ms", avg, max)
	}
	store.reset()
	if avg, max := store.loopStats(); avg != 0 || max != 0 {
		t.Fatal("reset must clear the loop timing")
	}
}
