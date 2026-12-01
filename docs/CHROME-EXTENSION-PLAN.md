# Chrome extension: "Send to TomTom" (planned, next update)

Status: **plan only. Nothing is built.** This replaces the idea of emulating a
Cast receiver (see "Why not Cast" below). It builds on the Chrome tab forwarding
prototype (`docs/CHROME-FORWARDING-PROTOTYPE.md`) and reuses its host server,
crop/Fit/Fill logic and one-share-at-a-time rule.

## Goal
Right-click something in Chrome and have the TomTom show just that thing:
- **Send this video to TomTom** (right-click a video): only that video element,
  scaled to the 320x240 display, not the rest of the page.
- **Send this tab to TomTom**: the whole tab, as the prototype does now.
- **Send screen or window to TomTom**: opens Chrome's picker.
A toolbar popup shows status (idle / forwarding / busy), a Stop button and the
Fit/Fill choice. Only one share can run at a time.

## Design (Manifest V3)
- `contextMenus` with `contexts: ["video", "page"]` for the menu items.
- **Video element capture:** a content script finds the right-clicked
  `<video>` (remember the `contextmenu` event target) and calls
  `video.captureStream()`. Frames are read with `MediaStreamTrackProcessor` and
  scaled/cropped with the same `computeRects` logic as the prototype page.
- **Tab capture:** `chrome.tabCapture` / `getDisplayMedia` from an offscreen
  document, feeding the same worker pipeline as the prototype.
- **Transport:** frames go to the existing `fracture chrome` host server on
  `127.0.0.1` (`POST /frame`, 320x240 RGBA). The host and hub are unchanged.
  The service worker or offscreen document makes the requests, not the web
  page, so page scripts never see the session key or the local port.
- **Pairing:** the host needs a stable port and a long-lived pairing code
  (`fracture chrome --extension` prints both). The user enters them once in the
  extension's options page; they live in `chrome.storage.local`. Every request
  still carries `X-Fracture-Session`, and the host keeps listening on loopback
  only.
- **One share at a time:** call the host's `/preflight` first and show the
  hub's "already running" message instead of starting. The hub's own lock is the
  final guard.
- **Audio:** stays on the PC (not forwarded), as in the prototype.

## Known risks to check before building
- Protected video (Widevine/EME: Netflix, some players) is likely to capture as
  black. This cannot be worked around and should be shown as a clear message.
- `captureStream()` on cross-origin media that is not CORS-enabled may produce a
  blank stream; most players that use blob/MSE sources are same-origin and fine.
- Pages with a restrictive CSP or sandboxed frames: the content script must
  reach the correct frame's `<video>`.
- Video elements inside iframes and shadow DOM need explicit handling.
- Sideloaded (unpacked) install only for now; no Chrome Web Store listing.
- Needs a stable host port and a pairing step, unlike the prototype's random
  port and URL fragment.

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
- [ ] Right-click video on a plain site: only the video appears on the TomTom
- [ ] Right-click video on a site using MSE/blob sources
- [ ] Protected video shows a clear "cannot capture this video" message
- [ ] Menu items and popup refuse to start when another share is running
- [ ] Stop from the popup, from Chrome's sharing bar, and by closing the tab
- [ ] Pairing survives a browser restart; a wrong code is rejected
- [ ] No frame data or session key is readable by the web page
