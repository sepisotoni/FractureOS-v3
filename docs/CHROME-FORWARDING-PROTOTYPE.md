# Chrome tab forwarding (v0.1.21 prototype)

Status: **prototype, not released.** A synthetic frame stream has reached the
real hub and TomTom, but Windows capture, visual quality, audio behavior and
capture-to-display latency are not validated. The checklist below remains open
until its real-PC/device steps have been performed.

## What it does
`fracture chrome` starts a local web server on `127.0.0.1` (random port, session
key in the URL fragment) and opens its page in the default browser. The page
captures one browser tab with `getDisplayMedia`, scales frames to 320x240 in a Web
worker (`MediaStreamTrackProcessor` + `OffscreenCanvas`, so a background page is
not timer-throttled), and posts raw RGBA frames to the host. The host converts
them to RGB565 and feeds the existing `streamMirror` pipeline. This browser-page
prototype continues to use RGB565; the extension's video-element path can request
the negotiated compact format described below. Only the newest frame is kept;
no frame is written to disk.

Audio is not sent to the TomTom. It stays on the PC:
- default: the tab plays normally, no delay;
- "play through this page with a delay": the tab is muted locally
  (`suppressLocalAudioPlayback`) and replayed through an `AudioContext` with an
  adjustable `DelayNode` (0 to 1500 ms) so it can be matched to video lag.

## Picture region and one share at a time
- While forwarding, the page shows a preview of what Chrome is capturing. Drag a
  box on it to show only that part (for example just a video player) on the
  TomTom; "Show everything" resets it. "Picture" chooses Fit (black bars) or Fill
  (crops the edges to fill 4:3). Changes apply live.
- Only one thing can share the screen. The hub already refuses a second stream
  (409); the page also asks the hub before opening Chrome's picker and says so
  plainly if the Windows app or another page is already forwarding.
- Not implemented: Chrome's own right-click "Cast..." on a video. That needs a
  real Cast receiver (Chrome checks the receiver's identity and the receiver
  fetches the media itself), so it is out of scope for this prototype.

## Delay that grew while sharing
Early testing showed the picture falling further behind the longer a share ran.
The video upload socket from the PC to the hub had no limit on its kernel send
queue, and Windows grows that queue automatically, so whenever frames were made
faster than the link drained them the backlog (and the delay) kept growing. The
upload socket's send buffer is now capped at 64 KB (`mirrorDialContext` in
`host/mirror.go`), so a slow link makes the capture loop wait and always send the
newest frame; this applies to every mirror upload, including native screen
forwarding. The page also asks Chrome to keep at most one pending frame
(`maxBufferSize: 1`) and shows "Send loop to hub": near 33 ms means the link keeps
up, much higher means writes are blocking and the link is the limit. A Linux test
showed the default socket queued 3.8 MB before blocking and the capped one
271 KB. **Not yet confirmed on Windows hardware; check that the delay now stays
flat over a 10+ minute share.**

## Data per frame (second lag fix)
After the send-buffer cap, a heavier test (busy video, 8 FPS from the tab, about
60 KB per displayed frame) still felt very laggy on the build that had the
preview but not the cap. To cut the work per frame:
- The page now posts RGB565 (153,600 bytes) instead of RGBA (307,200); the host
  still accepts RGBA.
- **Detail** setting (`/start?detail=`): Exact (tolerance 0), Balanced (2, the
  default) or Fast (3). A pixel that moves by no more than the tolerance in RGB565
  steps keeps its old value, so compression noise does not make the encoder
  resend whole 16x16 tiles. Gradients update in steps of the tolerance.
  Measured on a **synthetic** noisy clip (not real video): exact 150 KB per
  frame, balanced and fast 5 KB. Real video will differ; compare the modes with
  the latency test tab.
- The live preview is now opt-in ("Show a preview to choose a region"), because
  decoding and drawing it costs CPU on the same machine that is capturing.
  A region chosen earlier stays in effect with the preview off.
- To tell builds apart: the newest page has a "Send loop to hub" row in Live
  numbers. If it is missing you are running an older exe.

### Compact wire format for extension video shares

The published v0.1.21.2 prerelease uses an opt-in `FRM2` RGB332 tile format for
video elements in Balanced/Fast detail. Each changed 16x16 tile is 258 bytes
instead of 514 bytes, so a fully changing 320x240 frame is 77,406 bytes instead
of 154,206. Exact detail, the prototype page, and older devices continue to use
full-color RGB565. The hub asks the device for `rgb332` when opening a receiver;
an unsupported older device rejects that command and the hub retries with the
legacy acknowledged RGB565 command.

On 2026-12-02, a branch-built v0.1.21.2 hub and the physical TomTom were tested
with a synthetic full-screen color change at a 15 FPS capture interval. Over
20.05 seconds per mode, the device acknowledged 106 RGB565 frames at 5.29 FPS
(154,206 bytes/frame) and 164 RGB332 frames at 8.18 FPS (77,406 bytes/frame).
The compact path improved full-interval device-confirmed FPS by 55% and halved
payload size, but did not reach 15 FPS. This was not a real video, browser, or Windows
capture test. No "Send loop to hub" timing was recorded in this short protocol
test, so these FPS counts do not provide a compact-mode send-loop or
capture-to-display latency measurement. The real v0.1.20.1 device also rejected the compact
negotiation and successfully displayed an acknowledged RGB565 fallback frame.

The compact decoder and temporary deployment were tested in slot
`v0.1.21.2-rgb332-test`; the device was returned to `v0.1.20.1`, the installed
v0.1.21.1 hub was restored, and the settings SHA-256 remained unchanged. A
10-minute compact-mode soak, color-quality review, capture-to-display latency,
PC CPU use, and interactive extension testing remain open. RGB332 can show
visible color banding; choose Exact when color fidelity matters. Exact mode and
older-device fallback retain the original USB bandwidth limit.

After publication, the public v0.1.21.2 payload was installed in the TomTom's
`v0.1.21.2` slot and the Linux hub was upgraded. The settings hash still matches
the pre-deployment value. The latest status query reported a live mirror, which
this session did not start or stop; it is not controlled capture/latency
evidence. See `docs/RELEASE-VALIDATION.md`.

## Run it
    fracture.exe chrome            (use Chrome or Edge; prints the URL too)
    fracture.exe chrome --no-open

Uses the normal FractureOS config (hub address and token). Stop the native
screen forwarding first; the hub allows one mirror stream at a time.

For the unpacked extension development host:

    fracture.exe chrome pair
    fracture.exe chrome --extension
    fracture.exe chrome unpair

## Files
- `host/chrome_forwarding.go`: frame store, session, local API, `chrome` command
- `host/chrome.html`: capture page; `host/chrome_clock.html`: latency/beep test tab
- `host/chrome_forwarding_test.go`: conversion, auth, frame validation, session flow
- `chrome-extension/`: unpacked Manifest V3 source (see
  `docs/CHROME-EXTENSION-PLAN.md`); it is not part of a release package

## Validation checklist (all open)

### Host-side validation — 2026-12-01, commit `ebcd658`

- `go vet ./host`, `go test -race ./host`, and `go test ./host -run 'Chrome|Mirror'` passed; `gofmt -l host` printed no files. `go build -o fracture-proto.exe ./host` succeeded as a Linux amd64 executable.
- Running that branch-built executable served `/` and `/clock` locally with HTTP 200 responses. The FractureOS hub service was active on `192.168.101.105:47831`, and the host had a USB route to `192.168.101.115`.
- No browser tab was captured: this session has no graphical display (`DISPLAY` unset), and the Chrome DevTools connection was unavailable. No authenticated hub preflight or device forwarding was attempted; FPS, send-loop duration, and measured lag are unverified. All hardware/browser checklist items below remain open.

- [ ] Drag-to-crop and Fit/Fill change the TomTom picture live; a fullscreen (F) video fills it
- [ ] Starting while the Windows app is forwarding is refused with a clear message
- [ ] Delay stays flat over a 10+ minute share (send loop stays near 33 ms)
- [ ] Tab video appears on the TomTom; letterboxing correct for 16:9 and 4:3 tabs
- [ ] Shared tab in the **background** (another tab or window in front) keeps updating
- [ ] Capturing page in the background keeps forwarding (worker path)
- [ ] Tab audio keeps playing on the PC in both audio modes
- [ ] Latency: share the latency test tab, photograph PC and TomTom together
- [ ] Delay slider brings the beep in line with the video
- [ ] Stop from the page, from Chrome's "Stop sharing" bar, and by closing the page
- [ ] Static tabs: Chrome may emit few frames; confirm the display does not blank
- [ ] CPU use of Chrome and the host while forwarding

## Known limits
- Chrome and Edge only (tab audio capture).
- Browser frame delivery, the worker, the loopback POST and the hub all add
  latency; the page reports the parts it can see, not the device-side display time.
- The browser-page prototype has no tray/dashboard entry or persisted options.
  The separate extension has local options but remains unreleased; no version
  bump or release was made.

## Unreleased development follow-up — 2026-12-01

- On `feature/chrome-forwarding`, `gofmt -l host` printed no files; `go vet
  ./host`, `go test -race ./host`, Linux and Windows amd64 host builds, and
  `sh tools/build-device.sh` passed. The extension's four Node tests, JavaScript
  syntax checks and manifest parse passed.
- A Canvas-generated source (mocked `getDisplayMedia`, 100 ms draw interval)
  was forwarded through the prototype worker to the real hub and TomTom for
  **656.5 seconds (10m56.5s)**. It was not a real tab or video. The host received
  6,604 frames at about 10 FPS; device-confirmed display rate stayed at 9.5–10
  FPS. At stop, the hub reported 6,455 displayed frames and 35,525,118 bytes.
  The host send loop averaged 33.34 ms (last sample 35.61 ms maximum; one
  sampled maximum was 40.03 ms). Host frame age averaged 10.87 ms and peaked at
  46.49 ms. Those age values are not capture-to-display latency. The device
  receiver released after stream stop; its link remained live.
- One earlier synthetic attempt ended after about 331 seconds with only the
  generic forwarding-ended message. The cause was not established. A repeat
  stayed live for over ten minutes with no rising send-loop or frame-age trend.
- The available headless Chrome did not register the unpacked extension, so its
  popup, pairing, Chrome pickers, actual tab/video capture, and extension-driven
  stop behavior were not runtime-tested. No interactive Windows session,
  photo-based PC-to-TomTom lag measurement, audio check, CPU sample, or visual
  crop/Fit/Fill check was performed. No frame images were saved; all physical
  and browser checklist items remain open.
