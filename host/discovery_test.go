package main

import (
	"context"
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProbePairedHubRequiresMatchingCertificate(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("discovery must not make an HTTP request") }))
	server.StartTLS()
	defer server.Close()
	sum := sha256.Sum256(server.Certificate().Raw)
	if !probePairedHub(context.Background(), server.Listener.Addr().String(), sum[:]) {
		t.Fatal("saved fingerprint should match")
	}
	found, err := findPairedHub(context.Background(), sum[:], []string{"127.0.0.1:1", server.Listener.Addr().String()})
	if err != nil || found != server.URL {
		t.Fatalf("discovery returned %q, %v", found, err)
	}
	sum[0] ^= 1
	if probePairedHub(context.Background(), server.Listener.Addr().String(), sum[:]) {
		t.Fatal("different fingerprint must be rejected")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if probePairedHub(ctx, server.Listener.Addr().String(), sum[:]) {
		t.Fatal("cancelled discovery must not succeed")
	}
}

func TestDiscoveryRequiresSavedFingerprint(t *testing.T) {
	if _, err := discoverPairedHub(context.Background(), "", "https://127.0.0.1:47831"); err == nil {
		t.Fatal("discovery without a saved pin must fail")
	}
}
