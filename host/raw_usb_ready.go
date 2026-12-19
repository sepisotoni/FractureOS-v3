package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// waitForRawUSBReady tests only the read-only status command. A new USB
// handle may briefly lead to an old or restarting device multiplexer. Failed
// probes are discarded; ordinary user commands are never retried here.
func waitForRawUSBReady(ctx context.Context, open func(context.Context) (*rawUSBSession, error), port uint16) (*rawUSBSession, error) {
	var lastErr error
	for {
		if err := ctx.Err(); err != nil {
			if lastErr != nil {
				return nil, fmt.Errorf("raw USB readiness: %w (last error: %v)", err, lastErr)
			}
			return nil, err
		}
		session, err := open(ctx)
		if err != nil && session != nil {
			_ = session.Close()
			session = nil
		}
		if err == nil && session == nil {
			err = errors.New("USB opener returned no session")
		}
		if err == nil {
			broker := &Broker{ctx: ctx, rawUSB: session, rawUSBCommandPort: port}
			var out string
			out, err = broker.deviceCommands([]string{"status"}, nil)
			if err == nil {
				var status struct {
					Version string `json:"version"`
				}
				if json.Unmarshal([]byte(out), &status) != nil || status.Version == "" {
					err = errors.New("invalid TomTom USB status")
				}
			}
			if err == nil {
				return session, nil
			}
			_ = session.Close()
		}
		// Keep the last transport failure when the outer deadline expires;
		// otherwise the final cancelled open hides the useful diagnosis.
		if ctx.Err() == nil || lastErr == nil {
			lastErr = err
		}
		timer := time.NewTimer(500 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
	}
}
