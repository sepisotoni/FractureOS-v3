# End-to-end checklist: host, web dashboard and device push

## dev-v0.1.22.5 native Add-ons beta

| Area | Result | Evidence and limits |
|---|---|---|
| Windows companion | PASS on x64 CI | [Developer](https://github.com/sepisotoni/FractureOS-v3/actions/runs/51862984813) and [standard](https://github.com/sepisotoni/FractureOS-v3/actions/runs/51862987789) built x64 and ARM64 installers. Native CI opened the catalog inside Apps and exercised the preview, disabled timer cancellation and control retention after timer actions. ARM64 runtime and physical timer and palette effects remain open. |
| Web and host | PASS | Chromium rendered the authenticated catalog. Its preview exercised install, settings, cancel, palette retention, disable and uninstall at desktop and compact widths. Go vet, race suite, updater tests and four host cross-builds passed. The hub actions were tested against a simulated TomTom. |
| Device build | PASS offline | ARM build, 21 renderer comparisons and 16 storage, deployment and release fixtures passed. Physical upgrades, WinUSB media and device recovery remain open. |
| Distribution | PASS | All 12 public hashes matched. The Linux script installed into an isolated prefix. The manual tag is excluded from version selection. |

## dev-v0.1.22.4 manual Add-ons beta

| Area | Result | Evidence and limits |
|---|---|---|
| Build and dashboard | PASS | Formatting, Go vet, race, updater and four host cross-builds passed. [Developer CI](https://github.com/sepisotoni/FractureOS-v3/actions/runs/50941123728) and [standard CI](https://github.com/sepisotoni/FractureOS-v3/actions/runs/50941127596) passed x64 install, dashboard, capture and uninstall and built ARM64 installers. |
| Add-ons | PASS for tested scope | Chromium rendered the live catalog. Its interactive preview passed install, settings, enable, disable, uninstall and import at desktop and 640 px widths. Route tests exercised authentication, package validation, persisted settings and exact countdown and palette commands through the hub to a simulated device. The physical add-on effects remain unverified. |
| Device payload | PASS offline | ARM build, 21 renderer comparisons and 16 storage/deployer fixture tests passed. The running TomTom was left on its existing preview slot. |
| Published downloads | PASS | All 12 [public release](https://github.com/sepisotoni/FractureOS-v3/releases/tag/dev-v0.1.22.4) checksums matched. The public PowerShell installer reached the verified x64 setup launch with the launch intercepted. The public Linux script installed in an isolated prefix. Version-selection tests cover skipping manual releases. |
| Hardware | OPEN | Sustained physical WinUSB, x64/ARM64 driver execution from this setup, a physical device upgrade and stock-device recovery were outside this candidate's tests. |

## dev-v0.1.22.3 manual Windows beta

| Area | Result | Evidence and limitations |
|---|---|---|
| Build and dashboard | PASS | Go vet, race, updater and host cross-builds passed. Windows [developer CI](https://github.com/sepisotoni/FractureOS-v3/actions/runs/50936131571) and [standard CI](https://github.com/sepisotoni/FractureOS-v3/actions/runs/50936136288) built both architectures and exercised the native x64 installer, pages, capture, pairing and uninstall. The Windows resize test verified the compact navigator and Developer mode preference in both editions. |
| Device render and upgrade | PASS for tested scope | The ARM build and all 21 preview cases passed. Offline storage and deployer fixtures passed. The physical ONE v6 ran a separate application slot based on the same version with a menu redesign. Clock tools, Agenda, Media, Weather and Settings opened. The running settings matched the pre-upgrade file byte for byte. |
| Public install and tools | PASS | All twelve public file hashes matched. The Windows 11 test PC ran the public PowerShell installer through checksum verification with setup launch intercepted. The manual standard build fetched the verified device-tools ZIP and cancelled the wizard at the target prompt. |
| Regular updater and Linux hub | PASS for isolation | The regular v0.1.21.7 client skipped the manual tag. The published Linux package upgraded an isolated hub with settings and pairing intact. Dashboard, changelog, integrations and wallpaper requests returned HTTP 200 before and after. |
| Hardware limits | OPEN | Sustained WinUSB screen/audio, ARM64 runtime, fresh stock boot and physical recovery under power loss remain unverified on this build. |

## dev-v0.1.22.2 manual follow-up

[The published follow-up](https://github.com/sepisotoni/FractureOS-v3/releases/tag/dev-v0.1.22.2) fixes the manual standard edition's device-tools lookup. [Developer CI](https://github.com/sepisotoni/FractureOS-v3/actions/runs/50905281761) and [standard CI](https://github.com/sepisotoni/FractureOS-v3/actions/runs/50905287205) passed for the packaged commit. All twelve downloads matched their public checksums. The Windows 11 test PC ran the public PowerShell script through download and checksum verification with setup launch intercepted. An isolated standard build retrieved the matching device-tools ZIP, launched the wizard and cancelled before selecting storage. The Linux installer succeeded in a private prefix. The regular v0.1.21.7 client skipped both manual tags. See the hardware limits below.

## v0.1.22.1 dashboard and driver follow-up

| Area | Result | Evidence and limits |
|---|---|---|
| Builds and dashboard | PASS | Go race and targeted updater tests, host cross-build checks, ARM device build, and 19 shared renderer comparisons. [Developer Windows CI](https://github.com/sepisotoni/FractureOS-v3/actions/runs/50904479576) and [standard Windows CI](https://github.com/sepisotoni/FractureOS-v3/actions/runs/50904485659) built x64 and ARM64 installers and exercised install, dashboard, pairing, notifications, capture and uninstall on x64. |
| Small window and Forwarding | PASS on Windows x64 | Native test on Windows 11 and CI moved the real window through 640×440, 520×370 and full size. The Audio control instance stayed in place and scrolling reached Save. Standard and developer builds use the same navigation. |
| Drivers | PARTIAL | Both CI builds verified bundled files were installed by setup. The test PC verified the Virtual Display Driver DLL against its catalog and the VB-CABLE SYS under kernel policy. Creating the new display using the bundled installer, playing sound through VB-CABLE on the physical TomTom and ARM64 hardware execution remain open. |
| USB and upgrade | PARTIAL | 16 raw USB protocol tests and 23 browser extension tests passed. Controller and GadgetFS rebuilt with the project SDK. Offline storage, release staging and deployment fixtures passed. A physical timed WinUSB session, audio and screen recovery, and fresh stock boot were not rechecked. |
| Standard update path | MANUAL | This release uses a developer tag, so both editions require manual setup. Standard installers are optional assets on the same release. |

## dev-v0.1.22 Horizon developer beta

| Area | Result | Evidence and limitations |
|---|---|---|
| Build and updater | PASS | Version check, Go formatting, vet, race, updater tests, four host builds and device build passed. Numeric release selection skips the developer tag. |
| Installation and desktop | PASS on Windows x64 | [Workflow 50876047539](https://github.com/sepisotoni/FractureOS-v3/actions/runs/50876047539) built both installers, tested an explicit install over a prior-version fixture, connection settings, capture, dashboard and uninstall. The compact controls fit down to 400×370. No ARM64 runtime or Server test. |
| Rendering, settings, apps | PARTIAL | Native core and 19 preview comparisons passed. Offscreen ARM measurements covered Horizon rain and Settings. A physical upgrade with the final build, all five app launches, hour-only, menu timeout, integrations and wallpaper round trip remain untested to preserve the active installation. |
| Device push and recovery | PARTIAL | 67 Python tests passed. A spare directory copied from stock storage passed setup and backup checks. Fixture upgrades kept settings, IP and the previous slot. A physical boot, rollback and power interruption require recovery equipment. |
| Hub and USB | PARTIAL | Windows x64 accepted an authenticated Go request against a disconnected endpoint. 16 USB and 23 extension tests passed. No simultaneous physical WinUSB capture, audio quality, cable recovery or prolonged stream run on this candidate. |
| Public assets | PASS | Downloaded and verified all ten public hashes. Windows x64 PowerShell verified setup and the standalone hub retrieved and verified the portable device tools. The wizard opened and cancelled before choosing a volume. |
| Standard update check | PASS | The v0.1.21.7 client queried the public release feed and offered no update. The developer channel requires manual setup. |
| Linux dashboard | PASS in isolated prefix | Installed the public archive with service changes disabled. Web interface, changelog, integrations and device status returned HTTP 200 with the existing hub. |

## v0.1.21.7 candidate — 2026-12-19

| Area | Result | Evidence / limitation |
|---|---|---|
| Version, Go and device builds | PASS | Version consistency, formatting, Go vet and race tests, updater tests, four host cross-builds and ARMv5 build. |
| Device and recovery fixtures | PASS (local) | 61 Python tests, including disposable FAT images and boot rollback; nine shared-renderer comparisons matched. These do not demonstrate a physical power interruption or image boot. |
| Windows installer and dashboard | PASS (Windows CI) | Workflow 50468450085 built both architectures, exercised the redesigned dashboard, upgraded from v0.1.21.5 and checked settings preservation and uninstall. Owner interaction on Windows remains separate. |
| Update and settings preservation | PASS (test-slot deployment) | The candidate was staged and activated on the ONE v6; settings matched byte for byte, the previous slot was retained and the hub link returned. This used the command-line deployer, not the Windows dashboard button. |
| USB, media, wallpaper and physical device | PARTIAL | The owner reported that Clock, Weather, Media, Agenda and Settings opened and looked okay on the initial test slot; a later menu reorder needs its own physical check. Candidate media and wallpaper end-to-end flows and direct Windows raw USB require further hardware checks. |
| Packages, checksums and public updater | PASS | All eight public checksum entries passed after download. Windows workflow 50470149898 exercised the v0.1.21.5-to-v0.1.21.7 Update button, retained connection settings and fetched the matching device tools. The first run failed a stale progress-text assertion, which was corrected before this rerun. |

## Toolbar confirmation follow-up — 2026-12-03

Chrome 158 opened the actual extension toolbar popup over a synthetic video tab while a separate stream was active. The replacement warning appeared inside that popup and Chrome opened no confirmation tab. Keep current share preserved the original stream, and Replace share switched to tab capture with at least 12 changed frames acknowledged by the physical TomTom. Closing the test host left the receiver idle with its link up. This development check used a temporary Chrome profile and extension host on a spare loopback port.

## Development disconnect follow-up — 2026-12-03

A temporary candidate host and Chrome 158 streamed two synthetic videos to the physical TomTom. Replacing the video element kept the same capture, with 14 to 27 changed frames acknowledged. The replacement warning preserved the share on Cancel and started an acknowledged replacement on Confirm. The TomTom’s Power action then closed the live receiver. Chrome showed the disconnect error, and a fresh share reached 12 acknowledgements. The new Disconnect dialog preserved the active stream and pairing on Keep sharing. Stop and disconnect revoked pairing and left the TomTom connected and idle. The test used an isolated Linux Chrome profile with site access configured and a spare loopback port. The new confirmation and Chrome upload error handling are development changes beyond the v0.1.21.5 tag.

## v0.1.21.5 candidate — 2026-12-03

| Area | Result | Evidence |
|---|---|---|
| Release, Go and device | Pass | Version consistency, formatting, Go vet and race tests, updater tests, four host cross-builds, six Python tests, ARMv5 build and eight native preview comparisons. |
| Chrome extension | Pass (automated) | 29 tests, including replacement warning order, stale capture events and recovery across same-page episode transitions. |
| Windows dashboard and Inno Setup | Pass (Windows CI) | [Run 46991320485](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46991320485) at source commit `d1da52b` built both architectures, exercised native capture and pairing, and verified installation over v0.1.21.4, the staged updater, settings preservation and uninstall. The two dashboard screenshots were inspected for the original overlap and clipped labels. |
| Web dashboard | Pass (HTTP/API) | The candidate Linux binary served the page and returned HTTP 200 for configuration, changelog, integrations and wallpaper while connected to the installed hub. The changelog returned v0.1.21.5. |
| Candidate packages | Pass | Both Windows installer hashes matched CI and all eight local release manifest entries passed. Both portable Windows ZIPs contain device deployment tools. |
| Performance | Pass (local benchmark) | Host frame processing showed no slowdown compared with v0.1.21.4. See [performance details](RELEASE-VALIDATION.md). |
| Chrome video capture and physical TomTom | Pass (controlled Chrome run) | Chrome 158 loaded the v0.1.21.5 extension in a temporary Linux profile and paired with the candidate extension host. Replacing a video element in the same test page kept its capture ID, with 37 → 50 frames received and 15 → 27 changed frames acknowledged. Cancel preserved the share, Confirm started a new acknowledged capture, and Stop returned the v0.1.21.2 TomTom to idle with its link up. The test used a spare loopback port, pregranted site access and disabled Chrome’s local-network permission check in the temporary profile. DevTools invoked the video start handler. Interactive permissions, the Windows Chrome integration, the owner’s streaming site and visual inspection remain open. |
| Public update and installed hub upgrade | Pass | [Windows run 47012970904](https://github.com/sepisotoni/FractureOS-v3/actions/runs/47012970904) passed the public Update button and device-tools retrieval checks. Linux upgraded with the existing configuration unchanged and the dashboard responding. All eight public hashes verified. |


## v0.1.21.4 confirmed stream replacement prerelease — 2026-12-02

| Area | Result | Evidence / limitation |
|---|---|---|
| Release, Go and device checks | PASS | `python3 tools/release.py check`, `gofmt -l host` (no output), `go vet ./host`, `go test -race ./host`, updater tests, Linux/Windows amd64/arm64 builds and `sh tools/build-device.sh` passed. |
| Chrome extension regression coverage | PASS | `node --test tests/*.test.mjs`: 14/14 passed, including explicit confirmation, cancel-preserves-share and capture-picker ordering. |
| Windows forwarding, dashboard and installers | PASS (Windows CI) | Workflow [46800256322](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46800256322), retry passed: native builds, screen/window test, dashboard, both renderers/installers, install/update-helper/uninstall checks. The first attempt failed to find the temporary test window; the full workflow passed on retry. |
| Release packages and public checksums | PASS | `tools/package-release.py` created both Windows setup exes and ZIPs, both Linux tarballs, the extension ZIP and `build-info.json`; all eight entries passed local `sha256sum -c` and passed again after downloading the public v0.1.21.4 assets. The Windows workflow manifest also verified both setup exes. |
| Public v0.1.21.3-to-v0.1.21.4 Update button | PASS (Windows CI) | Workflow [46801210555](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46801210555) installed the prior setup, used its Update button to install the public candidate, reopened the app and preserved the configured connection fields. It also obtained the matching public device-tools ZIP. This fixture does not test preservation of all real-user preferences. |
| Linux hub upgrade and settings preservation | PASS | Ran the published v0.1.21.4 `install/install.sh`; the service is active from the v0.1.21.4 slot. Host config SHA-256 stayed `99bf39e48eaa98a664dfa9b275731ca701752d56ce927393809ea8a677ebe346`; pre-upgrade config and unit backups are in the private host backup directory `~/.local/share/fracture-v3/backups/pre-v0.1.21.4-hub-upgrade-20261202T153541`. Device app was not upgraded; its protocol is compatible and no device code changed. |
| Web settings/dashboard API with updated hub | PASS (HTTP/API) | The `fracture settings --no-open` page returned HTTP 200 with FractureOS HTML. Authenticated read-only `/config`, `/changelog`, `/integrations`, `/wallpaper`, and `/command` (device status) requests all returned 200; changelog included v0.1.21.4 and no hub 404 occurred. Visual browser rendering was not verified: Chrome DevTools was unavailable and headless Chrome did not complete. The hub API root 404 is expected and is not the web UI. |
| Occupied-stream replacement on physical TomTom | PASS (synthetic transport) | On v0.1.21.4 hub / v0.1.21.2 TomTom, two independent `fracture chrome --no-open` backend sessions posted synthetic RGB565 frames through their authenticated local APIs. Preflight found the occupied stream; an unconfirmed second start was rejected while the first remained live. Explicit `override=true` stopped the old source and the device acknowledged the replacement. First phase: 18 frames submitted, 12 device acknowledgements, 1,850,724 bytes; second: 25 submitted, 11 acknowledged, 1,696,482 bytes. At the final samples, device-reported rolling FPS was 3.50 and host send-loop average 33.33 ms. These are synthetic inputs, not browser/video capture or end-to-end latency. |
| Clean stop and recovery | PASS | Stopping the replacement returned `mirror_active=false` while `link_live=true`; TomTom remained v0.1.21.2. |
| Interactive Chrome/Windows capture and visual confirmation | NOT TESTED | The stream takeover transport was tested on hardware, but actual `getDisplayMedia`, the browser confirmation dialog, visual pixels on the device, Windows UI confirmation, real-video FPS/lag, and a 10+ minute soak were not tested. Extension automated tests and Windows CI passed. |
| Stable promotion | DEFERRED | Keep v0.1.21.4 as a prerelease while actual browser/Windows capture, visual quality and real-video latency remain unverified. |

## v0.1.21.2 post-publication follow-up — 2026-12-02

These results supplement, rather than replace, the candidate protocol checks
below. The release is published as a prerelease, not stable.

| Area | Result | Evidence / limitation |
|---|---|---|
| Public assets and Windows update | PASS | All eight public `SHA256SUMS` entries verified. Windows installer workflow [46768977753](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46768977753) and public v0.1.21.1-to-v0.1.21.2 updater workflow [46770038026](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46770038026) passed; updater checked settings preservation. |
| Linux hub | PASS | Public checksum-verifying installer installed v0.1.21.2; user service active, settings UI routes HTTP 200, configuration hash preserved, authenticated status `link_live=true`. |
| TomTom deployment and settings | PASS (install/status) | Public v0.1.21.2 payload runs in slot `v0.1.21.2`. The post-install settings hash matches pre-deployment (`7c73078a84cb839a8734aad39a4e32033ab95e85a8b8943d3aac09f904461736`). The original startup and host rollback backup were retained. |
| Live mirror state | OBSERVED, not controlled test | The final hub query reported `link_live=true`, `mirror_active=true`; this session did not start or stop the share. No FPS or latency was measured from it. |
| Browser capture, subtitles, cursor and PC resources | NOT TESTABLE HERE | Chrome DevTools exposed only a GitHub login page; no unpacked extension or interactive capture session was available. The released screen/window picker has a known `chooseDesktopMedia` argument mismatch; its source fix is not released. |
| Post-release stream review | FOLLOW-UP REQUIRED | Static review found mirror sink write failures and acknowledgement-reader EOF can return success-shaped `nil` errors; see `docs/CHROME-EXTENSION-PLAN.md` and `TASKS.md`. |

## v0.1.21.2 compact-video protocol candidate addendum — 2026-12-02

This candidate changes the hub-to-device mirror packet format. Results for the
applicable USB/device checks:

| Area | Result | Evidence / limitation |
|---|---|---|
| Go protocol, format validation and compatibility tests | PASS | `go test -race ./host -run 'Chrome|Mirror|CommandBoundaries' -count=1`; RGB332 keyframe/delta, request validation, negotiation and old-device fallback covered. |
| ARMv5 build and C decoder | PASS | `sh tools/build-device.sh`; native `tests/core_test.c` decodes an FRM2 full frame and verifies RGB332-to-RGB565 color expansion. |
| New compact receiver on physical TomTom | PASS (synthetic) | Temporary v0.1.21.2 test slot accepted the branch-built hub's FRM2 stream and acknowledged 164 full-motion frames at 8.18 FPS over 20.05 seconds; 77,406 bytes/frame. This is not a real browser/video capture or visual color-quality review. |
| Old-device compatibility | PASS (physical) | The actual v0.1.20.1 device rejected the compact command with `ERR invalid command`; the new host retried RGB565 and the device acknowledged a full-color frame. |
| Recovery/settings | PASS | Returned the device to v0.1.20.1, confirmed `link_live=true` and `mirror_active=false`, and verified the settings SHA-256 was unchanged. Stopped the branch-built test hub and restored the installed v0.1.21.1 service. |
| Chrome/Windows capture, audio, cursor, measured latency and CPU | NOT TESTABLE HERE | The browser session exposed only a GitHub login page; no unpacked extension or interactive Windows capture session was available. No capture-to-display measurement or 10-minute compact-mode soak was run. |
| Windows installer CI and release package checksums | PASS | Final-source Windows workflow [46768977753](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46768977753) built both installers/DLLs and passed installer, dashboard, update-helper and uninstall checks. `tools/package-release.py` produced all packages; all eight entries in `SHA256SUMS`, including `build-info.json`, passed. The public updater and Linux hub upgrade subsequently passed; see the post-publication follow-up above. |

## v0.1.21.1 Chrome extension candidate addendum

This candidate adds a Windows Forwarding-page pairing section and extension
status controls. It does not change the hub API, web dashboard, device protocol,
wallpaper, preview renderer, or USB transport. Results for the applicable items:

| Area | Result | Evidence / limitation |
|---|---|---|
| Go host/static checks | PASS | `go vet ./host`, `go test -race ./host`, updater/version tests, `gofmt -l host` (no output), and `python3 tools/release.py check` passed. |
| Cross-platform host/device builds | PASS | Windows and Linux amd64/arm64 host builds; `sh tools/build-device.sh` ARMv5 build. |
| Extension source/package inputs | PASS | Node syntax checks, `capture-core.test.mjs` (8/8), manifest JSON and icon-file checks, `git diff --check`. |
| Pairing endpoints | PASS (unit tests) | Single use, normalization/display formatting, expiry, failed-attempt limit, extension-origin restrictions, and revocation tests pass. |
| Native Windows Forwarding dashboard | PASS (Windows CI) | Installer workflow [46751417249](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46751417249) opened the candidate dashboard and verified one-time code generation and revocation. This is automated CI, not an owner's Windows session. |
| Interactive extension options/pairing | NOT TESTABLE HERE | Isolated Chrome 158 did not load the unpacked extension; its options URL returned `ERR_FILE_NOT_FOUND`. A pre-existing process owned `127.0.0.1:47832`, so the candidate host could not bind for a browser pairing run. The listener was left untouched. |
| Hub, USB, device, wallpaper, preview and web-dashboard sections below | NOT RE-RUN | No code paths in these areas changed. No physical TomTom or Windows runtime test was performed. |

This addendum does not turn the older environment/results below into current
candidate evidence.

Branch `agent/device-web` on `release/v0.1.18.1`. Written by AGENT-B.
Environment of every run below: Linux x86-64 sandbox, Go 1.22.2, Node 18+ with jsdom, **no physical TomTom, no Windows machine, no ARM toolchain, no real browser, no access to api.open-meteo.com or Spotify/Windows APIs.**

Legend
- **PASS**: ran automatically, the command is given, and a deliberate break of the code made it fail (mutation checked where marked `M`).
- **PASS (fake)**: passes against the fake TomTom in `host/fakedevice_test.go`. That fake was written from reading the host's own code, so it proves the host's framing and flow, **not firmware behaviour**.
- **FAIL**: known problem, not fixed.
- **NOT TESTABLE HERE**: cannot be run in this environment; the reason is stated.
- **NOT COVERED**: could be tested here but is not yet.

## How to run everything

```sh
export GOPROXY=direct GOSUMDB=off                    # sandbox has no module proxy
go vet ./host/ && go test -race -count=1 ./host/     # 71 top-level tests + 20 subtests
CGO_ENABLED=0 go build -o /dev/null ./host/          # Linux hub release build mode
GOOS=windows go build -o /dev/null ./host/           # Windows cross-build
sh tests/preview_drift.sh                            # device renderer vs PC preview renderer, native x86
cd tests/ui && npm i jsdom && node wallpaper-ui.test.js
NODE_PATH=... sh tests/preview_drift_js.sh           # web preview vs device (needs jsdom + @napi-rs/canvas)
```

Last run (this branch): vet OK, `go test -race` 71/71 + 20/20 subtests PASS, `CGO_ENABLED=0` build OK, Windows build OK, drift script 6/6 PASS, UI test 25/25 PASS.

## 1. Build and static checks

| Item | Result | How / reason |
|---|---|---|
| `go vet ./host/` (linux) | PASS | clean |
| `go build` with `CGO_ENABLED=0` | PASS | the Linux hub release mode |
| Windows cross-build incl. new tests | PASS | `GOOS=windows go build`; tests compile for windows via `go vet` |
| `GOOS=windows go vet ./host/` | FAIL (pre-existing) | 9 warnings `possible misuse of unsafe.Pointer`: `audio_windows.go` 187, 248, 258; `dashboard_windows.go` 441, 823 (AGENT-A); `media_windows.go` 45, 46, 93, 352 (AGENT-C). None are in files changed by AGENT-B |
| `gofmt -l host` | FAIL (not mine) | `dashboard_layout.go` (AGENT-A), `media.go`, `notifications_windows.go` (AGENT-C). `telnet.go` fixed |
| Race detector | PASS | `go test -race` |
| ARM device build (`tools/build-device.sh`) | NOT TESTABLE HERE | needs the OpenTom ARM gcc 3.3.4 SDK |
| Windows binary run | NOT TESTABLE HERE | no Windows host |

## 2. Settings UI routes (`newSettingsMux`, session header auth)

Run: `go test -race ./host/ -run 'TestUI'`. These go UI mux -> real pinned-TLS `hubRequest` -> real hub mux -> real telnet client -> fake device.

| Route | Result | What is asserted |
|---|---|---|
| `/` page + `/favicon.ico`, `/fracture.svg` | PASS | served without a session, `X-Frame-Options: DENY`, `no-store`, contains the Wallpaper tab |
| session check (all routes) | PASS M | missing/wrong `X-Fracture-Session` -> 401 on every route; unknown route -> 404 |
| `/changelog` | PASS | GET returns a non-empty JSON array; POST -> 405 |
| `/config` GET/POST | PASS | token hidden on GET; bad connection mode -> 400; stale form cannot overwrite hub-only weather/agenda/notification/audio settings |
| `/config` direct mode | PASS | fills `127.0.0.1:47831`, hub URL, `192.168.101.115`; generates token, cert, key, 64-hex fingerprint |
| `/command` | PASS | valid command reaches the device as `control.sh` args; invalid command refused before the device; device error -> 502 with message; unreachable device -> 502 |
| `/integrations` | PASS | GET/POST round trip persists weather; out-of-range latitude refused and config unchanged; disabling weather sends `weather-clear` |
| `/wallpaper` | PASS (fake) | dry run touches nothing; apply uploads exactly 153,600 bytes to `wallpaper.rgb` and sends `wallpaper load`; unchanged sync does not re-upload; restore returns to the previous selection |
| old hub missing an endpoint | PASS | UI returns "the connected hub is older than this app ...", never the raw "404 page not found" (the original "hub: 404" bug) |
| `/update` | PASS | see section 8 |
| `/notification-test` | NOT TESTABLE HERE | Windows-only; on Linux the route returns a clear 502 (asserted) |

## 3. Hub API routes (`newHubMux`, bearer auth)

Run: `go test -race ./host/ -run 'TestHub'`.

| Route | Result | What is asserted / what is not |
|---|---|---|
| all 10 `/api/*` routes | PASS M | missing/wrong bearer token -> 401; wrong method -> 405 where applicable |
| `/api/command` | PASS (fake) | valid -> 200; below-range time, unknown JSON field, non-JSON, 2 KB command -> 400 |
| `/api/integrations` | PASS | see section 2 |
| `/api/notifications` | PASS (fake) | disabled by default; excluded app -> "excluded"; empty app / unknown field -> 400; delivery sends `notice -`, `notice-text app/title/body`, `notice-show N`; burst -> 429; device-side disable honoured |
| `/api/forecast` | PASS (fake) | valid forecast lands on the device as `weather.dat`; out-of-range temperature and empty forecast -> 400 |
| `/api/agenda` | PASS (fake) | valid events send `agenda-clear` + events; empty title, missing time, unknown field -> 400 |
| `/api/media` | PASS (fake) | valid snapshot -> `media ...` commands; position > duration, huge duration, negative volume, garbage -> 400 |
| `/api/audio` | PASS (guards only) | wrong content type -> 415; bad source -> 400; disabled -> 409. Streaming frames: see section 6 |
| `/api/preview` | PASS (fake) M | model op returns `FPR1`; old device -> actionable "0.1.11" message; asset op downloads in 8 KiB hex chunks and returns identical bytes; stale hash -> 409; unknown kind, zero hash, unknown op -> 400; truncated chunk from the device -> 502 |
| `/api/lyrics` | PASS (fake) M | session; provide (wrong track -> 409, disabled in settings -> 403); clear-provided; schedule (sends `lyrics-begin`/`lyrics-line`/`lyrics-commit`; decreasing times, no lines, 13 lines, time past a day -> 400); update (sends `media-lyrics ...`; oversized -> 400; view closed -> 409); unknown op -> 400; oversized title / unknown field -> 400. Note `Broker.call` caches `status` for 1 s by design, so a lyrics-view change can lag up to 1 s |
| `/api/wallpaper` | PASS (fake) | see section 4 |

## 4. Wallpaper (item 1 and 3)

Run: `go test -race ./host/ -run 'Wallpaper|Offline|Stale|Reflash|Solid|Legacy|Unconfirmed|DryRun|Restore|Invalid|Pending|Colour|Truncate|HTTP|TestUI'`.

| Behaviour | Result |
|---|---|
| Save -> apply -> persist across restart (config on disk) | PASS (fake) |
| Apply while TomTom unplugged saves and warns; later plug-in pushes exactly once; second sync is a no-op | PASS (fake) M |
| Selection changed while unplugged replaces the *stale* wallpaper on the device (old "wallpaper_active only" hole) | PASS (fake) |
| Device re-flashed / wallpaper lost -> restored | PASS (fake) |
| Firmware older than 0.1.11 (no `home-state`) falls back to `status` | PASS (fake) |
| Unconfirmed load reported and retried | PASS (fake) |
| Dry run saves, stores and sends nothing | PASS (fake) |
| Restore previous selection | PASS (fake) |
| Delete of the applied custom wallpaper -> 409; of another one -> OK | PASS |
| Invalid input (path traversal, missing preset/id, bad colour, bad mode) leaves config untouched | PASS |
| Legacy black (#000000) changes no theme/face background | PASS (fake) |
| Solid colour records originals and restores exactly those values; never calls `theme-reset`/`face-reset`; pending restore completes on plug-in; refuses to override when originals unreadable | PASS (fake) |
| `mode:"pc"` on a Remote Linux hub reads the **hub's** desktop, not the Windows PC | FAIL (design): Windows must upload its own wallpaper as a custom image (AGENT-A) |
| Real `wallpaper_hash`/dim/blur on the ARM firmware | NOT TESTABLE HERE (no TomTom) |
| Real telnet over USB | NOT TESTABLE HERE |
| Selection-level backup/restore (`previous.json`, "Restore previous") | PASS (fake) |
| Device-file backup/restore (copy of `wallpaper.rgb` on the TomTom) | NOT IMPLEMENTED. Hardware-gated, TASKS F-03. There is no device-side backup in 0.1.18.1 |
| Caveat: restoring a colour override writes the original value back (an override file with the original value remains); a user's own theme-background edit made during an override is overwritten on restore | KNOWN GAP |

## 5. Preview (item 2)

| Item | Result | How / reason |
|---|---|---|
| PC preview renderer == device renderer, home screen, 3 faces x {no wallpaper, wallpaper} | PASS M | `tests/preview_drift.sh`: 0 differing pixels. Control: feeding an undimmed wallpaper gave 69,238 differing pixels |
| Menu screens in the preview | NOT SUPPORTED | `navigation_draw()` is compiled out of the preview build; TASKS F-01 (declined for 0.1.18.1) |
| Notification overlay / dock / other model states in the drift test | NOT COVERED | only the default home state with a fixed clock is compared |
| Home-preview packet (`fetchHomePreview`): downloads atlas/font/notice/wallpaper from the device, reuses unchanged assets, serves a fresh client from the disk cache, repairs a corrupted cache entry by hash, degrades to no wallpaper if the wallpaper download fails, rejects a missing face or malformed model | PASS (fake) M | `TestFetchHomePreview*`. The fake's asset bytes are synthetic; the real firmware hash/size contract is not testable here |
| Windows DLL path (`preview_windows.go` -> `fracture-preview.dll`) | NOT TESTABLE HERE | no Windows; the native x86 build of the same C source is what is tested. Note the renderer emits **BGRA** |
| Web dashboard preview vs device | **FAIL** | `tests/preview_drift_js.sh`: aqua 17.66%, neon 22.28%, sunset 17.61% of pixels differ; 14.8% / 10.8% / 14.8% differ by more than 32/255. Images: `docs/preview-drift/`. Cause is structural (browser fonts and hand-tuned scale factors vs bitmap atlases): thinner glyphs, higher position with clipping at the top edge, bold bright date and minutes label. Font fallback in this sandbox affects the absolute number but not these differences |

## 6. Weather, notifications, audio, media

| Item | Result | Reason |
|---|---|---|
| Weather settings validation and persistence | PASS | section 2 |
| Weather forecast push to device | PASS (fake) | section 3 |
| Weather description text | PASS | existing `TestWeatherDescription` |
| Lyrics search (`fetchLyrics`/`cachedLyrics`, LRCLIB): found, 404, 5xx, malformed, oversized, over-long lyrics, redirect refused, duration filter omitted when implausible, 7-day expiry, 8-entry bound, failures not cached | PASS M | `TestFetchLyricsResponses`, `TestCachedLyricsCachesExpiresAndPrunes` against a fake TLS server. The real lrclib.net is not reachable from the sandbox |
| Weather fetch + parse from Open-Meteo (`weatherSupervisor`) | NOT COVERED | the sandbox cannot reach api.open-meteo.com and the URL has no test seam; supervisor code is AGENT-C's |
| Notification filtering, quiet hours, queue | PASS | existing `notifications_test.go` |
| Notification route and device delivery | PASS (fake) | section 3 |
| Windows notification capture (WinRT listener) | NOT TESTABLE HERE | Windows only; also TASKS B12-06 |
| Audio config validation, frame scaling, queue, device frame write | PASS | existing `audio_test.go` |
| Audio route guards | PASS | section 3 |
| Audio capture and streaming to the TomTom | NOT TESTABLE HERE | needs Windows/Pulse capture and the device's audio path |
| Media text transliteration | PASS | existing `media_test.go` |
| Media route | PASS (fake) | section 3 |
| Spotify/Windows media session, artwork upload | NOT TESTABLE HERE | needs those services; artwork upload uses the same wget-back path as the wallpaper |

## 7. Time sync

| Item | Result | How |
|---|---|---|
| `syncDeviceTime` sends current Unix time as `time <epoch>` | PASS (fake) M | `TestTimeSyncSendsCurrentUnixTime` |
| Out-of-range / malformed `time` commands refused | PASS M | validateCommand cases in the same test |
| Unreachable device -> error | PASS | same test |
| 5-minute cadence inside `hubBackground` | NOT COVERED | timer loop (AGENT-C's supervisor code) |
| Device applying the time and timezone offset | NOT TESTABLE HERE | firmware |

## 8. Update

| Item | Result | How |
|---|---|---|
| Release check: newer, four-part hotfix, draft ignored, junk tags ignored, current, older-only | PASS | `TestCheckUpdateOffers` against a fake TLS release server |
| Release server error / malformed JSON -> error | PASS | same |
| Download verifies `SHA256SUMS`: valid accepted; tampered archive, missing entry, ambiguous entry, short digest rejected | PASS M | `TestDownloadUpdateVerifiesChecksum` |
| Malformed version / no-update offer will not download | PASS | same |
| `/update` route: check, unknown action, bad JSON, up-to-date install, release server down | PASS | `TestUpdateRouteActionsAndUpToDateInstall` |
| Actual install (Linux `install.sh` via curl; Windows installer helper) | NOT TESTABLE HERE | deliberately destructive: replaces the running install, needs network to GitHub and (Windows) an elevated installer |
| Real GitHub API/redirect host allow-list | NOT TESTABLE HERE | sandbox cannot reach GitHub release assets; the allow-list code is exercised only for direct requests |

## 9. Direct USB (host side)

| Item | Result | How / reason |
|---|---|---|
| Direct-mode config defaults and identity generation | PASS | `TestUIDirectModeConfigGeneratesIdentity` |
| Hub served with the generated cert (TLS 1.3, loopback) and driven by the pinned client end to end | PASS (fake) | `TestDirectModeLocalHubEndToEnd`; wrong fingerprint and wrong token are refused |
| `effectiveConnectionMode` selection | PASS | same |
| USB RNDIS link to `192.168.101.115`, driver, PawnIO, tray app, Windows dashboard | NOT TESTABLE HERE | Windows + hardware (AGENT-A) |

## 10. Web dashboard (`host/ui.html`)

Run: `cd tests/ui && node wallpaper-ui.test.js` (jsdom with a stubbed API).

| Item | Result |
|---|---|
| No top-level Wallpaper tab; wallpaper card inside Appearance | PASS M (fails on the pre-change page) |
| Launch deep links `?page=appearance/wallpaper#token` and legacy `?page=wallpaper#token`; session token preserved; clean `#appearance/wallpaper` afterwards | PASS M |
| `?page=appearance` opens Clock & faces; tab click, `hashchange`, in-page link all navigate | PASS |
| Staging sends only `dry_run`; Apply sends exactly one real request; Restore; Discard | PASS |
| Apply disabled until a change; Restore disabled while changes pending | PASS |
| Real browser rendering, layout, canvas crop tool, mobile layout | NOT TESTABLE HERE (jsdom is not a browser; canvas is stubbed) |
| Other views (Device, Integrations, System, What's new) | NOT COVERED beyond loading |

## 11. Hygiene

| Item | Result |
|---|---|
| No tokens/secrets committed | PASS (`git diff` scan for GitHub token patterns on every commit: 0 matches) |
| No version strings, workflows or `install/*` touched | PASS |

## 12. Release-notes wording (draft, for LEAD)

Suggested text for the 0.1.18.1 notes; it makes no claim of a device-side backup:

- Wallpaper now lives under Appearance (Clock & faces | Wallpaper). Choosing a wallpaper only previews it; nothing is sent to the TomTom until you press **Apply to TomTom**.
- **Restore previous** returns to your previous wallpaper *selection*. FractureOS does not back up the wallpaper file stored on the TomTom itself.
- A wallpaper chosen while the TomTom is unplugged, or lost if the TomTom is re-flashed, is applied automatically when it connects.
- A solid colour records the theme and face background it replaces and puts exactly those back when you pick something else; Legacy black changes no theme or face colours.
- Fixed: "hub: 404 page not found" when the app is newer than the Linux hub; the message now says to update the hub or use Direct USB.
- Fixed: opening the dashboard on a specific page (`?page=`) showed an error.
