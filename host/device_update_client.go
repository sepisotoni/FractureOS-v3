package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

func deviceUpdateViaHub(ctx context.Context, c Config, progress func(string)) error {
	return deviceUpdateViaHubWithRequest(ctx, c, progress, hubRequestContext, time.Second)
}

// Only status queries may be retried. A failed start request can already have
// reached the hub, so it must never be sent again automatically.
func deviceUpdateViaHubWithRequest(ctx context.Context, c Config, progress func(string), request func(context.Context, Config, string, any) (string, error), interval time.Duration) error {
	return deviceUpdateFromRelease(ctx, c, progress, request, interval, "start", version)
}

func deviceUpdateFromRelease(ctx context.Context, c Config, progress func(string), request func(context.Context, Config, string, any) (string, error), interval time.Duration, operation, target string) error {
	requestedID, err := randomToken()
	if err != nil {
		return fmt.Errorf("Could not prepare TomTom update: %w", err)
	}
	raw, err := request(ctx, c, "/api/device-update", map[string]string{"operation": operation, "version": target, "id": requestedID})
	jobID := ""
	if err != nil {
		// The server may have started the update before its reply was lost.
		// Ask about our ID, but never replay the mutating start request.
		if progress != nil {
			progress("Reconnecting to check TomTom update progress")
		}
		startErr := err
		raw, err = pollDeviceUpdate(ctx, c, requestedID, progress, request, interval)
		if err != nil {
			return fmt.Errorf("Could not start or confirm the TomTom update; check the hub and TomTom before retrying: %v (%w)", startErr, err)
		}
		jobID = requestedID
	}
	for {
		var status deviceUpdateStatus
		if err := json.Unmarshal([]byte(raw), &status); err != nil {
			return errors.New("Could not read update status; the update may still be running on the hub")
		}
		if jobID == "" {
			jobID = status.ID
		}
		if jobID == "" || status.ID != jobID {
			return errors.New("The hub returned a different update; check the TomTom before retrying")
		}
		if status.Step != "" && progress != nil {
			progress(status.Step)
		}
		if status.Done {
			if status.Error != "" {
				return errors.New(status.Error)
			}
			return nil
		}
		if !status.Running {
			return errors.New("The hub lost track of the update; check the TomTom before retrying")
		}
		raw, err = pollDeviceUpdate(ctx, c, jobID, progress, request, interval)
		if err != nil {
			return err
		}

	}
}

func pollDeviceUpdate(ctx context.Context, c Config, jobID string, progress func(string), request func(context.Context, Config, string, any) (string, error), interval time.Duration) (string, error) {
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return "", fmt.Errorf("Stopped checking progress; the update may still be running on the hub: %w", ctx.Err())
		case <-timer.C:
		}
		poll, cancel := context.WithTimeout(ctx, 8*time.Second)
		var raw string
		raw, err = request(poll, c, "/api/device-update", map[string]string{"operation": "status", "id": jobID})
		cancel()
		if err == nil {
			return raw, nil
		}
		if ctx.Err() != nil {
			return "", fmt.Errorf("Stopped checking progress; the update may still be running on the hub: %w", ctx.Err())
		}
		if attempt < 2 && progress != nil {
			progress("Reconnecting to check TomTom update progress")
		}
	}
	return "", fmt.Errorf("Could not check update progress; it may still be running on the hub: %w", err)
}

func checkDeviceBetaViaHub(ctx context.Context, c Config) (updateOffer, error) {
	var offer updateOffer
	raw, err := hubRequestContext(ctx, c, "/api/device-update", map[string]string{"operation": "check-beta"})
	if err != nil {
		if strings.Contains(err.Error(), "invalid operation") {
			return offer, errors.New("Update the connected hub to a build with TomTom beta updates, or use Direct USB Ethernet with this companion")
		}
		return offer, err
	}
	if json.Unmarshal([]byte(raw), &offer) != nil || !releaseTag.MatchString(offer.Version) || !releaseTag.MatchString("v"+offer.Current) {
		return offer, errors.New("Could not read the TomTom beta offer")
	}
	return offer, nil
}
