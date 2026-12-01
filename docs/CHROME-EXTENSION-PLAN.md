# Chrome extension: "Send to TomTom"

Status: **unreleased development implementation exists** in `chrome-extension/`.
The host provides a separate loopback listener and `fracture chrome pair` /
`fracture chrome unpair` commands. Source checks and host tests pass, but the
unpacked extension has not yet been validated in an interactive Chrome session
or against a real tab/video selection. The browser test environment did not
load the unpacked extension, and the physical capture/display checklist remains
open. This replaces the idea of emulating a Cast receiver (see "Why not Cast"
below); it does not change released code paths.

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
  only extension-origin requests. `fracture chrome unpair` revokes the key.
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

## Validation checklist (all open)
- [ ] Load the unpacked extension in interactive Chrome and verify options,
  pairing, tab/video/screen capture, sharing-bar stop, and browser restart.
- [ ] Right-click video on a plain site: only the video appears on the TomTom
- [ ] Right-click video on a site using MSE/blob sources
- [ ] Protected video shows a clear "cannot capture this video" message
- [ ] Menu items and popup refuse to start when another share is running
- [ ] Popup Fit/Fill selection changes the next capture as expected
- [ ] Stop from the popup, from Chrome's sharing bar, and by closing the tab
- [ ] Pairing survives a browser restart; a wrong code is rejected
- [ ] No frame data or session key is readable by the web page

Source validation so far: `go vet ./host`, `go test -race ./host`, Node's
capture-core tests (4/4), JavaScript syntax checks, manifest parsing, Linux and
Windows amd64 host builds, and the ARMv5 device build passed. These checks do
not prove Chrome API runtime behavior or physical-device rendering.
