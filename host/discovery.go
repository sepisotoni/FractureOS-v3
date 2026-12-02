package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// discoverPairedHub finds an already trusted hub. Discovery never sends the
// bearer token and only accepts an endpoint with the saved certificate pin.
func discoverPairedHub(ctx context.Context, fingerprint, hub string) (string, error) {
	pin, err := hex.DecodeString(strings.TrimSpace(fingerprint))
	if err != nil || len(pin) != sha256.Size {
		return "", errors.New("Pair with a hub first and save its certificate fingerprint")
	}
	port := "47831"
	if parsed, err := url.Parse(hub); err == nil && parsed.Port() != "" {
		n, err := strconv.Atoi(parsed.Port())
		if err != nil || n < 1 || n > 65535 {
			return "", errors.New("Invalid hub port")
		}
		port = parsed.Port()
	}
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return "", err
	}
	subnets := map[string]bool{}
	for _, address := range addresses {
		ip, network, err := net.ParseCIDR(address.String())
		if err != nil {
			continue
		}
		ip = ip.To4()
		if ip == nil || ip.IsLoopback() || !ip.IsPrivate() {
			continue
		}
		ones, bits := network.Mask.Size()
		if bits != 32 || ones > 24 {
			continue
		}
		subnets[fmt.Sprintf("%d.%d.%d", ip[0], ip[1], ip[2])] = true
	}
	if len(subnets) == 0 {
		return "", errors.New("No private IPv4 network found for hub discovery")
	}
	var nets []string
	for n := range subnets {
		nets = append(nets, n)
	}
	sort.Strings(nets)
	// Limit the search to keep it bounded on hosts with many virtual interfaces.
	if len(nets) > 8 {
		nets = nets[:8]
	}
	var candidates []string
	for _, n := range nets {
		for i := 1; i < 255; i++ {
			candidates = append(candidates, net.JoinHostPort(fmt.Sprintf("%s.%d", n, i), port))
		}
	}
	return findPairedHub(ctx, pin, candidates)
}

func findPairedHub(ctx context.Context, pin []byte, addresses []string) (string, error) {
	jobs := make(chan string)
	results := make(chan string, 1)
	searchCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var workers sync.WaitGroup
	for i := 0; i < 32; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for address := range jobs {
				if probePairedHub(searchCtx, address, pin) {
					select {
					case results <- address:
						cancel()
					default:
					}
					return
				}
			}
		}()
	}
	go func() {
		defer close(jobs)
		for _, address := range addresses {
			select {
			case jobs <- address:
			case <-searchCtx.Done():
				return
			}
		}
	}()
	finished := make(chan struct{})
	go func() { workers.Wait(); close(finished) }()
	select {
	case address := <-results:
		<-finished
		return "https://" + address, nil
	case <-finished:
		select {
		case address := <-results:
			return "https://" + address, nil
		default:
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		return "", errors.New("No hub with the saved fingerprint was found on the local networks")
	case <-ctx.Done():
		cancel()
		<-finished
		return "", ctx.Err()
	}
}

func probePairedHub(ctx context.Context, address string, pin []byte) bool {
	probeCtx, cancel := context.WithTimeout(ctx, 350*time.Millisecond)
	defer cancel()
	raw, err := (&net.Dialer{}).DialContext(probeCtx, "tcp", address)
	if err != nil {
		return false
	}
	defer raw.Close()
	conn := tls.Client(raw, &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true, VerifyConnection: func(state tls.ConnectionState) error {
		if len(state.PeerCertificates) == 0 {
			return errors.New("missing certificate")
		}
		cert := state.PeerCertificates[0]
		sum := sha256.Sum256(cert.Raw)
		if subtle.ConstantTimeCompare(sum[:], pin) != 1 || time.Now().Before(cert.NotBefore) || time.Now().After(cert.NotAfter) {
			return errors.New("certificate mismatch")
		}
		return nil
	}})
	return conn.HandshakeContext(probeCtx) == nil
}
