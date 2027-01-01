package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Both hubs extract only the ARM TomTom payload and Python deployer. The
// portable x64 ZIP is a common source even when the hub itself runs on ARM.
func betaDeviceArchive(tag string) string {
	return "fracture-" + strings.TrimPrefix(tag, "dev-") + "-windows-amd64.zip"
}

func betaDeviceTag(tag string) bool {
	return strings.HasPrefix(tag, "dev-") && releaseTag.MatchString(strings.TrimPrefix(tag, "dev-"))
}

func latestDeviceBeta(ctx context.Context, current string) (updateOffer, error) {
	var offer updateOffer
	if !releaseTag.MatchString("v" + current) {
		return offer, errors.New("Could not read the installed TomTom version")
	}
	offer.Current = current
	endpoint, err := url.Parse(releaseListURL)
	if err != nil {
		return offer, err
	}
	for page := 1; ; page++ {
		if page > 50 {
			return offer, errors.New("Could not finish checking the release catalog")
		}
		q := endpoint.Query()
		q.Set("per_page", "20")
		q.Set("page", strconv.Itoa(page))
		endpoint.RawQuery = q.Encode()
		releases, err := readReleasePage(ctx, endpoint.String())
		if err != nil {
			return offer, err
		}
		for _, r := range releases {
			if r.Draft || !betaDeviceTag(r.Tag) {
				continue
			}
			numeric := strings.TrimPrefix(r.Tag, "dev-")
			if offer.Version != "" && compareVersions(numeric, offer.Version) <= 0 {
				continue
			}
			var archive, manifest bool
			for _, asset := range r.Assets {
				if asset.State != "uploaded" {
					continue
				}
				archive = archive || asset.Name == betaDeviceArchive(r.Tag)
				manifest = manifest || asset.Name == "SHA256SUMS"
			}
			if archive && manifest {
				offer.Version = numeric
			}
		}
		if len(releases) < 20 {
			break
		}
	}
	if offer.Version == "" {
		return offer, errors.New("No published TomTom beta with a complete download is available")
	}
	offer.Available = compareVersions(offer.Version, current) > 0
	offer.Page = "https://github.com/sepisotoni/FractureOS-v3/releases/tag/dev-" + offer.Version
	return offer, nil
}

func installedTomTom(ctx context.Context, address string) (string, error) {
	raw, err := deviceCommandsContext(ctx, address, []string{"status"})
	if err != nil {
		return "", fmt.Errorf("Connect the TomTom over USB Ethernet: %w", err)
	}
	var device struct{ Version string }
	if json.Unmarshal([]byte(raw), &device) != nil || !releaseTag.MatchString("v"+device.Version) {
		return "", errors.New("Could not read the installed TomTom version")
	}
	return device.Version, nil
}

func installDeviceBeta(ctx context.Context, address, tag string, output io.Writer) error {
	if !betaDeviceTag(tag) {
		return errors.New("Invalid TomTom beta version")
	}
	current, err := installedTomTom(ctx, address)
	if err != nil {
		return err
	}
	if compareVersions(strings.TrimPrefix(tag, "dev-"), current) <= 0 {
		return fmt.Errorf("TomTom %s already matches or exceeds %s", current, tag)
	}
	fmt.Fprintln(output, "FRACTURE_PROGRESS Downloading and verifying TomTom beta "+tag)
	return withBetaDevicePackage(ctx, tag, func(root string) error {
		return runPackagedDeviceTool(ctx, root, []string{"install", "--slot", strings.TrimPrefix(tag, "dev-")}, address, output, output, nil)
	})
}

func withBetaDevicePackage(ctx context.Context, tag string, use func(string) error) error {
	if !betaDeviceTag(tag) {
		return errors.New("Invalid TomTom beta version")
	}
	archive, stage, err := downloadCheckedAsset(ctx, tag, betaDeviceArchive(tag))
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err = extractDeviceTools(archive, stage); err != nil {
		return err
	}
	return use(stage)
}
