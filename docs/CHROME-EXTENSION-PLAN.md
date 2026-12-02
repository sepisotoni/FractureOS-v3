# Chrome extension: "Send to TomTom"

## Development follow-up

The unpublished development branch checks whether a stream is occupied before the popup requests a tab capture ID, so an existing capture cannot prevent the replacement warning from opening. Tab and desktop capture end/error messages carry a capture ID, preventing an older capture event from stopping its replacement. Mocked extension tests cover these paths; interactive Chrome validation remains outstanding. The unpublished Windows dashboard moves pairing to a dedicated page accessible from Forwarding, avoiding overlap with the streaming status.

## v0.1.21.2 compact-video prerelease — 2026-12-02

The release candidate adds negotiated RGB332 output for video-element shares in
Balanced/Fast detail; Exact and unsupported devices stay on RGB565. A
branch-built v0.1.21.2 hub and a suffixed device test slot sent synthetic
full-screen changes through the physical TomTom: 106 RGB565 frames at 5.29 FPS
and 154,206 bytes/frame, versus 164 RGB332 frames at 8.18 FPS and 77,406
bytes/frame over 20.05 seconds per mode. The 55% full-interval throughput gain
is useful but still below the 15 FPS input target. A real v0.1.20.1 device rejected the
compact command and displayed an acknowledged RGB565 fallback frame.

The test slot was removed from the active path, v0.1.20.1 restored, and its
settings file hash stayed identical. The installed v0.1.21.1 Linux hub was
restarted after the branch-built hub test. The browser session still exposes
only GitHub, so the unpacked extension itself, Windows capture, video quality,
cursor, audio, CPU and capture-to-display latency were not tested. No
10-minute compact-mode soak was run.

After the candidate tests, v0.1.21.2 was published as a prerelease and installed
on the TomTom and Linux hub; current deployment evidence is recorded in
`docs/RELEASE-VALIDATION.md`. This release remains prerelease, not stable.

**Remaining possible errors and limitations:** RGB332 may cause visible color
banding; Exact mode and old-device fallback retain the original USB bandwidth
limit; the measured compact rate did not reach 15 FPS; `ERR invalid command`
is treated as an unsupported compact capability, while other receiver errors
must remain visible and should not silently fall back. The actual error
wording/recovery in the extension UI remains unverified. Protected video,
CORS-blocked `captureStream()`, restrictive CSP/iframes, browser policy, and
stale capture-end messages remain separate browser risks below.

The published base is **v0.1.21.2 prerelease**, which includes the compact
video format request. Earlier source was
loaded in interactive Chrome 156 and exercised against a localhost-only mock:
the mock received 746 frames of 153,600 bytes each, with 11.6 FPS during one
measured 10-second interval, and popup Stop ended that mock stream. Those
measurements predate the current pairing/UI changes and do not validate them.
Go pairing endpoint tests and the Windows CI check for app-side code
generation/revocation pass. The available isolated headless Chrome did not load
the unpacked extension page (`ERR_FILE_NOT_FOUND`), so no browser redemption,
real host/hub streaming, physical display, video/screen capture, or
capture-to-display measurement is claimed. This replaces the idea of emulating
a Cast receiver (see "Why not Cast" below); it does not change released code
paths.

Unreleased cursor/efficiency follow-up: tab capture now composites a pointer
tracked by the extension content script and can resend the latest captured
image when the tab itself is static. Native Windows mirroring composites the
OS pointer after scaling. Capture input is capped at 640x480 and the RGB565
output buffer is reused. A focused test covers static-frame cursor updates and
the Windows host cross-build passes, but neither cursor path has been visually
verified on a real browser/Windows desktop. PC CPU use has not been measured.

## Goal
Right-click something in Chrome and have the TomTom show just that thing:
- **Send this video to TomTom** (right-click a video): only that video element,
  scaled to the 320x240 display, not the rest of the page.
- **Send this tab to TomTom**: the whole tab, as the prototype does now.
- **Send screen or window to TomTom**: opens Chrome's picker.
A toolbar popup shows status (idle / forwarding / busy), a Stop button and the
Fit/Fill choice. Only one share can run at a time.

## Design (Manifest V3)
- `contextMenus` with `contexts: ["video", "page"]` for video, tab, and
  screen/window actions.
- **Screen/window capture:** `chrome.desktopCapture` opens Chrome's picker and
  the selected source uses the offscreen capture pipeline.
- **Video element capture:** a content script finds the right-clicked
  `<video>` (remember the `contextmenu` event target) and calls
  `video.captureStream()`. Frames are read with `MediaStreamTrackProcessor` and
  scaled/cropped with the same `computeRects` logic as the prototype page.
- **Tab capture:** `chrome.tabCapture` / `getMediaStreamId` from an offscreen
  document, feeding the same worker pipeline.
- **Transport:** frames go to the extension host on `127.0.0.1:47832`
  (`POST /frame`, 320x240 RGB565). The existing hub and device stream protocol
  are unchanged.
  The service worker or offscreen document makes the requests, not the web
  page, so page scripts never see the session key or the local port.
- **Pairing:** the Windows tray app starts the extension host on
  `127.0.0.1:47832`. Generate a five-minute, single-use code in the Windows
  Forwarding page and redeem it from the extension options page. The extension
  stores the returned random 256-bit session key in `chrome.storage.local`;
  requests carry `X-Fracture-Session`. Host requests are loopback-only and
  restricted to Chrome-extension origins or authenticated MV3 service-worker
  requests. Revoke from the Windows Forwarding page or extension options.
  `fracture chrome pair` / `fracture chrome --extension` remain available for
  non-Windows/manual host use.
- **Updates:** the package is an unpacked extension and has no Chrome Web Store
  update channel. Users update by replacing the extracted extension files and
  using Reload on the browser Extensions page; pairing remains in profile
  storage if the extension is not removed.
- **One active share:** call `/preflight` before capture. If another source is
  using the TomTom, show a clear warning and require an explicit Replace
  current share action; Cancel leaves the existing stream alone. A confirmed
  request uses the authenticated `override=true` mirror option, which cancels
  the old hub stream before accepting the new one. The hub's session lock stays
  the final guard against unconfirmed or racing requests.
- **Audio:** stays on the PC (not forwarded), as in the prototype.

## Known risks to validate before release
- The Windows app owns the fixed loopback port `127.0.0.1:47832`. If another
  process already binds it, the dashboard reports the extension host as
  unavailable; the extension cannot auto-select another port. This conflict
  occurred in the current test environment, so host/UI pairing could not be
  exercised there.
- Browser enterprise policy can block unpacked extensions, and browser
  versions may require local-network permission for loopback requests. The
  options page gives next steps for network failures, but Chrome/Edge policy
  and permission behavior still need testing on supported user configurations.
- The Windows app must remain open. If it closes or its local host becomes
  unreachable, new requests fail; the extension stops local capture on Stop,
  and disconnect still clears its local credential while explaining when the
  Windows app could not confirm server-side revocation.
- The hub may be unreachable or another app share may own the one-share lock.
  The toolbar checks availability before capture, while the desktop-picker
  action can open Chrome's picker before the host preflight runs. A selected
  source must still be refused clearly if the hub is unavailable or busy.
  Verify messages and recovery behavior on a live Windows/hub setup.
- Protected video (Widevine/EME: Netflix, some players) may capture as black
  without an error. There is no reliable black-frame detector yet; do not claim
  the extension can identify every protected stream.
- `captureStream()` on cross-origin media that is not CORS-enabled may produce a
  blank stream; most players that use blob/MSE sources are same-origin and fine.
- Pages with a restrictive CSP or sandboxed frames may block injection.
- Iframe, shadow-DOM, blob/MSE, and already-open-page targeting need browser
  verification; the content script is registered in all frames and records the
  right-clicked video when available.
- Sideloaded (unpacked) install only for now; no Chrome Web Store listing.
- The 30 FPS option is an upper capture request, not a guarantee. A
  320×240 RGB565 frame is 153,600 bytes; at 30 FPS this is about 4.6 MB/s
  before HTTP and mirror overhead. PC CPU use, hub throughput and sustained
  capture-to-display latency have not been measured for this candidate.
- Current UI pairing, key revocation, extension storage, and browser restart
  behavior need interactive browser validation; Windows CI covers only the
  native app's code generation/revocation controls.

## Post-release stress review

The following local-only review checks ran after publication. They did not use
interactive Chrome/Edge, a Windows capture session, or the physical TomTom.

- **P2, conditional share-lifecycle race:** a delayed `TAB_ENDED`/`TAB_ERROR`
  message from an older capture can stop whichever share is active because the
  message has no capture-generation ID. A local Node VM harness set a newer
  tab share active, dispatched `TAB_ENDED`, and observed the active share clear
  and `/stop` post. No old-capture event was observed in a real browser, so the
  timing window remains unverified. Relevant paths: `capture-core.js:188–195`,
  `offscreen.js:72–76`, and `background.js:435–443`.
- **P2, host allocation estimate:** `host/chrome_forwarding.go:820–826`
  allocates a 307,201-byte bounded scratch buffer per frame POST. At 15 FPS,
  this is 4,608,015 bytes/s (about 263.7 MiB/min) of source-derived allocation,
  not measured GC or CPU use.
- **P2, video bridge conversion cost:** `video-content.js:98` base64-encodes
  each 153,600-byte RGB565 frame; `background.js:462–466` decodes and copies
  it. A Node v20.20.2 synthetic microbenchmark (median of 5 batches × 30
  iterations) measured 11.781 ms/frame for encode/decode/copy, with a
  204,800-character base64 representation, about 18% of a 15 FPS frame
  interval. This is not a Chrome, Windows, or PC capture measurement.
- **P2, mirror disconnect can look successful:** the compact-stream review
  found that `host/mirror.go` returns `nil` on sink write failure and
  acknowledgement-reader EOF in the relay path. A dropped TomTom connection
  may therefore end the HTTP stream without a transport error. This was a
  static review finding, not a live disconnect reproduction, and remains
  unfixed in the published prerelease.
- **Extension lifecycle review:** no additional significant issue was found
  in the reviewed source. The review did not exercise an interactive browser
  or physical capture; the known capture-generation race above remains open.

The source checks passed:
`node --test tests/chrome-extension-background.test.mjs tests/chrome-extension-video-content.test.mjs chrome-extension/capture-core.test.mjs` (17/17),
`go test ./host -run 'Chrome|Mirror|Forwarding' -count=1`, and
`go test -race -count=1 ./host -run 'Chrome|Mirror|Forwarding'`.
No real capture, active streaming, physical-device FPS/lag, or PC resource
measurement was obtained. Follow-up tasks are listed in `TASKS.md`.

## Unreleased optional subtitle capture

The `feature/optional-video-captions` follow-up adds an unchecked-by-default
**Include website subtitles and overlays when sharing a video** preference.
When enabled, right-click video shares use the existing whole-tab capture
path; otherwise they continue capturing only the video element. Whole-tab
capture can include page content/player controls and use more resources.
Focused Node tests cover the default video-only route, the opt-in tab route,
tab-capture permission errors and an empty stream ID. Chrome/Edge behavior,
subtitle visibility, crop quality, device rendering and resource use have not
been tested. This is unreleased and does not change v0.1.21.2.

## Reported picker and video-port errors — unreleased follow-up

The v0.1.21.2 screen/window picker passed a numeric tab ID to
`desktopCapture.chooseDesktopMedia`, whose optional target is a `tabs.Tab`
object. The picker stream is consumed by the extension-origin offscreen page,
so the follow-up uses the callback overload without a target tab. The video
content script now settles pending frame sends when its runtime port disconnects,
stops the local stream, and does not post a second error to a closed port.
Mocked regression tests cover the overload, picker cancellation, port
disconnect, and synchronous disconnected-port exception. These fixes are not
released and have not received interactive Chrome validation.

`Extension context invalidated` usually means the unpacked extension was
reloaded, disabled, or replaced while old content scripts or promises were
still active. Once Chrome invalidates that context, it cannot send cleanup
messages; reload only after stopping capture when possible. If this appears
without an extension reload/disable, that remains an interactive-browser
diagnostic to reproduce.

## Why not Cast
Chrome only sends to receivers whose identity it can verify against Google's
certificate chain. Open Screen's test receiver works only with a Chrome started
with a developer-certificate flag, and the only workaround found reuses another
product's credentials, which this project will not do. Even if it worked, it
would only run from that one Chrome, not from "anything on the network", and the
picture would still be limited by the same 320x240 link. Right-click Cast on a
video hands the receiver a URL to fetch and play itself, which would mean writing
a media player and still failing on protected video.

## Validation checklist
- [x] Load the unpacked extension in Chrome 156, open options, accept the
  correct pairing code, and reject a wrong code.
- [x] With another share active on the hub, show the popup's busy state and
  disable Send.
- [x] Capture an animated local HTTP tab into the localhost-only mock: 746
  correctly sized frames, no missing pairing headers, and 11.6 FPS in a
  measured 10-second interval. Stop from the popup and confirm frames stop.
- [ ] Verify actual capture and rendering through the real host, hub, and
  physical TomTom.
- [ ] Right-click video on a plain site: only the video appears on the TomTom
- [ ] Right-click video on a site using MSE/blob sources
- [ ] Protected video shows a clear "cannot capture this video" message
- [ ] Context-menu actions refuse to start when another share is running
- [ ] Popup Fit/Fill selection changes the next capture as expected (the
  setting was changed, but its effect on captured pixels has not been verified)
- [x] Stop from the popup on the local mock
- [ ] Stop from Chrome's sharing bar and by closing the tab
- [ ] Pairing survives a browser restart
- [ ] Exercise the Chrome screen/window picker
- [ ] No frame data or session key is readable by the web page
- [ ] Confirm the cursor is visible and follows movement in static tab,
  desktop/window and native Windows screen shares
- [x] Unit-test one-time code generation/redemption, displayed-code
  normalization, expiry, guess lockout, origin restrictions, and revocation.
- [x] Windows installer workflow verifies native Forwarding-page code
  generation/revocation ([run 46751417249](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46751417249)).
- [ ] Load and exercise the v0.1.21.2 extension UI in interactive Chrome/Edge;
  this environment's isolated Chrome launch returned `ERR_FILE_NOT_FOUND`.

Source validation so far: `go vet ./host`, `go test -race ./host`, Node's
capture-core tests (8/8), JavaScript syntax checks, manifest parsing, Linux and
Windows amd64 host builds, and the ARMv5 device build passed. The added static
tab test verifies that cursor movement triggers a fresh composited frame even
without a new video frame. These checks do not prove Chrome API runtime
behavior or physical-device rendering.
