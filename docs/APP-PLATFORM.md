# FractureOS app marketplace draft

The TomTom owns installed apps, launcher entries, preferences and current runtime state. The Windows companion browses the catalog, prepares packages and configures a selected TomTom. The hub supplies network access and media services on request. The launcher and offline apps work with the PC disconnected. The existing Add-ons library remains the compatibility path for PC-owned timer and palette presets.

## What people install

| App | What the TomTom runs | What it needs |
|---|---|---|
| Focus Timer | Native timer screen, focus and break presets, resume view and Cancel | No host after install. The device owns one countdown and records its current owner. |
| Themes and faces | Existing device renderer with bounded, verified assets and a preview | No host after install. Remove an active theme only after offering an available replacement. |
| Puzzles, desk pets and pixel toys | A small scene and built-in interactions designed for the screen and button inputs | No network. Autosave bounded progress, pause under a system overlay and let the user erase saved data. |
| Now Playing for Spotify | Device UI for play, pause, skip and track details | The user's official player on the host. Extend the existing OS media-session integration first. A native Spotify Connect product would need to qualify for Spotify's embedded hardware program. [Spotify hardware requirements](https://developer.spotify.com/partner/documentation/commercial-hardware/implementation/requirements/technical) |
| YouTube Music controls | Track details and buttons only when a permitted, user-operated player exposes them | Validate actual browser and OS support. Treat YouTube Music playback as a separate provider integration. YouTube restricts background players, audiovisual downloads and derived audio in API clients. [YouTube developer policies](https://developers.google.com/youtube/terms/developer-policies/) |
| Local video | Player UI, pause, seek, stop and a device-sized picture | Start with user-supplied media decoded on the PC and a measured USB stream. Then benchmark offline playback. Budget decoding, audio sync, buffering and interruptions using rights-cleared fixtures. |

## Companion and device screens

- **Browse apps** shows the selected TomTom, whether it is online, and compatible packages first. Each package shows where it runs, what it needs, download size, permissions and whether it can work away from the PC.
- **On this TomTom** shows installed version and state reported by the device. Updates, saved data and removal live here. If the device is offline, show the last verified state, allow caching a package and resume only the operation intended for that device.
- **On the TomTom** shows installed launcher entries that can open from the physical controls. A host-dependent app can explain which player or connection it is waiting for. Local timers, puzzles and saved preferences remain usable while the host sleeps.
- **App details** includes a small schematic preview, the publisher, permissions, settings and the uninstall consequences. Give developer packages a distinct origin and a separate opt-in from the curated catalog.

## Package and runtime

- Start with a curated catalog and three registered capabilities for offline apps, renderer assets and host media controls. Declare the package ID, publisher, version, supported hardware, platform API range, storage budget, permissions, file sizes and digests. A package provides data consumed by a registered runtime.
- Authenticate catalog and release metadata using the platform's supported signature verification tools and a release key kept off the device. Verify staged assets on the side that activates them. Handle signing-key rotation and revocation as part of the update design. Keep the developer menu marker separate from app and update trust.
- Keep a single framebuffer and input owner. The launcher, notifications, clock, sleep and power remain system services. A foreground app gets timed input and draw callbacks. Define explicit save limits and an unload deadline. Delay third-party executable packages until device isolation, resource limits and a scoped control transport can be demonstrated. The current root Telnet leg is for trusted local development and carries no app permissions.
- Use distinct account and device identities. Store provider login tokens in the PC credential store. Share only the controls and track fields needed on the device. Request launcher, media session, file or network permissions before activation. Disable or revoke access without deleting saves.

## Install and lifecycle

1. The companion shows a clear prerequisite and compatibility summary before install. The device reports its hardware, API level, free space, enabled permissions, installed generations, active app and last operation result. Reconcile on reconnect. Label cached status with the last check time.
2. Stage an immutable version alongside the active one. Reject unsupported manifests, invalid signatures, missing files, oversized archives, traversal and dependencies the device cannot satisfy. Use the same transaction ID if the companion reconnects mid-transfer.
3. Verify the complete version, prepare any settings migration on a copy, then switch the registry generation and run a bounded health check. Restore the previous version and settings if health fails. A recovery journal and startup checks must survive cases where power is lost during a FAT write. Test actual interruption before trusting rollback.
4. When an app closes, release foreground resources and pause background work unless explicitly approved. Disabling hides the launcher entry, prevents new work and preserves preferences. Uninstall stops jobs, revokes access and offers to keep or erase saves. Explain shared or lasting changes first and protect unrelated system settings.
5. A failed update or timeout leaves the previous version available. A failed launch returns to the system launcher with an explanation. Same-device concurrent installs serialize by generation. Selecting a different device never carries a pending action over to it.

## Release gates

Ship a first-party offline timer or original button-driven puzzle first. Prove install, launch, disable, enable, uninstall, update, rollback and disconnected behavior on hardware. Test a full storage card, low battery, power loss during staging and activation, stale companion state, multiple PCs, package corruption, revoked publisher and a blocked provider session.

Measure the old device’s memory, frame pacing and input response with clock animations, screen sharing and system alerts before raising app budgets. For video, report resolution, measured frame rate, sync under load and reconnect timing for Ethernet and WinUSB. Publish separate compatibility status for official player controls, host-streamed local video and device-only playback. 
