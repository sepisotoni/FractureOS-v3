# Chrome extension: "Send to TomTom"

Status: **unreleased development implementation exists** in `chrome-extension/`.
The unpacked extension was loaded in interactive Chrome 156 and exercised
against a localhost-only mock: pairing and wrong-code rejection, busy-share
refusal, and animated synthetic tab capture were observed. The mock received
746 frames with 153,600 bytes per frame; one measured 10-second interval
delivered 11.6 FPS. Popup Stop ended the mock stream. This does not verify a
real host/hub, physical display, video or screen capture, or capture-to-display
latency; those checks remain open. This replaces the idea of emulating a Cast
receiver (see "Why not Cast" below); it does not change released code paths.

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
- **Pairing:** run `fracture chrome pair` to print the local pairing code, then
  `fracture chrome --extension` to start the stable-port host. Enter the code
  once in extension options; it is stored in `chrome.storage.local`. Every
  request carries `X-Fracture-Session`; the host listens on loopback and accepts
  extension-origin requests or originless MV3 service-worker requests only
  when the pairing key is valid. `fracture chrome unpair` revokes the key.
- **One share at a time:** call the host's `/preflight` first and show the
  hub's "already running" message instead of starting. The hub's own lock is the
  final guard.
- **Audio:** stays on the PC (not forwarded), as in the prototype.

## Known risks to validate before release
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
- Pairing key revocation, extension storage, and browser restart behavior need
  interactive validation.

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

Source validation so far: `go vet ./host`, `go test -race ./host`, Node's
capture-core tests (8/8), JavaScript syntax checks, manifest parsing, Linux and
Windows amd64 host builds, and the ARMv5 device build passed. The added static
tab test verifies that cursor movement triggers a fresh composited frame even
without a new video frame. These checks do not prove Chrome API runtime
behavior or physical-device rendering.
