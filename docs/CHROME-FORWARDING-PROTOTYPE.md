# Chrome tab forwarding (v0.1.21 prototype)

Status: **prototype, not released, not validated on hardware.** Nothing here is
evidence of working behaviour until the checklist below has been run on a real
Windows PC and TomTom.

## What it does
`fracture chrome` starts a local web server on `127.0.0.1` (random port, session
key in the URL fragment) and opens its page in the default browser. The page
captures one browser tab with `getDisplayMedia`, scales frames to 320x240 in a Web
Worker (`MediaStreamTrackProcessor` + `OffscreenCanvas`, so a background page is
not timer-throttled), and posts raw RGBA frames to the host. The host converts
them to RGB565 and feeds the existing `streamMirror` pipeline, so the hub,
receiver and device protocol are unchanged. Only the newest frame is kept; no
frame is written to disk.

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

## Run it
    fracture.exe chrome            (use Chrome or Edge; prints the URL too)
    fracture.exe chrome --no-open

Uses the normal FractureOS config (hub address and token). Stop the native
screen forwarding first; the hub allows one mirror stream at a time.

## Files
- `host/chrome_forwarding.go`: frame store, session, local API, `chrome` command
- `host/chrome.html`: capture page; `host/chrome_clock.html`: latency/beep test tab
- `host/chrome_forwarding_test.go`: conversion, auth, frame validation, session flow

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
- Adding a tray or dashboard entry, persisted options and a release version bump
  are not done.
