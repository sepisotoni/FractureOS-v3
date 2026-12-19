package main

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseExperimentalUSBIDsRequiresExplicitValidIDs(t *testing.T) {
	vendor, product, err := parseExperimentalUSBIDs([]string{"0x1234", "0xabcd"})
	if err != nil || vendor != 0x1234 || product != 0xabcd {
		t.Fatalf("valid IDs: %x %x %v", vendor, product, err)
	}
	for _, args := range [][]string{nil, {"1"}, {"0", "1"}, {"1", "65536"}, {"no", "1"}, {"1", "2", "3"}} {
		if _, _, err := parseExperimentalUSBIDs(args); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}

func TestRawUSBHubReconnectStopsOldBrokerFirst(t *testing.T) {
	firstLink, firstPeer := net.Pipe()
	secondLink, secondPeer := net.Pipe()
	defer firstPeer.Close()
	defer secondPeer.Close()
	first, second := newRawUSBSession(firstLink), newRawUSBSession(secondLink)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan *rawUSBSession, 2)
	finished := make(chan error, 1)
	var connects int
	var active atomic.Int32
	go func() {
		finished <- runRawUSBHub(ctx, func(context.Context) (*rawUSBSession, error) {
			connects++
			if connects == 1 {
				return first, nil
			}
			if connects == 2 {
				return second, nil
			}
			return nil, errors.New("unexpected third connection")
		}, func(c context.Context, s *rawUSBSession) error {
			if active.Add(1) != 1 {
				return errors.New("overlapping brokers")
			}
			started <- s
			<-c.Done()
			active.Add(-1)
			return nil
		})
	}()
	select {
	case got := <-started:
		if got != first {
			t.Fatal("wrong first session")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("first broker did not start")
	}
	_ = first.Close()
	select {
	case got := <-started:
		if got != second {
			t.Fatal("wrong second session")
		}
	case err := <-finished:
		t.Fatalf("supervisor stopped early: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("second broker did not start")
	}
	cancel()
	select {
	case err := <-finished:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("supervisor did not stop")
	}
	select {
	case <-second.done:
	default:
		t.Fatal("last session remained open")
	}
}

func TestRawUSBHubReportsServerFailure(t *testing.T) {
	link, peer := net.Pipe()
	defer peer.Close()
	session := newRawUSBSession(link)
	want := errors.New("listener failed")
	err := runRawUSBHub(context.Background(), func(context.Context) (*rawUSBSession, error) { return session, nil },
		func(context.Context, *rawUSBSession) error { return want })
	if !errors.Is(err, want) {
		t.Fatalf("server error: %v", err)
	}
	select {
	case <-session.done:
	default:
		t.Fatal("failed server left USB open")
	}
}
