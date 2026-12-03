FractureOS - Send to TomTom (unpacked prerelease)

Install
1. Extract this folder to a location you will keep.
2. In Chrome or Edge, open the browser's Extensions page and enable Developer
   mode. Choose "Load unpacked" and select the extracted folder containing
   manifest.json.
3. Keep the FractureOS Windows app running. Open Forwarding, choose "Chrome extension
   pairing…", and then choose "Generate code".
4. Open this extension's Pairing and settings page, enter the displayed
   one-time code, and choose "Pair extension". The code expires after five
   minutes and is used only once.

Use
- Select the extension toolbar button and choose "Send this tab".
- Right-click a page to select "Send screen or window to TomTom".
- Right-click a video to send only that element. This optional action requires
  granting website access in Pairing and settings.
- If another share is running, confirm replacement in the toolbar popup.
  If the popup cannot open automatically, click the extension icon marked SWAP.
- Stop forwarding from the extension popup. Only one screen share can run at
  a time. Audio stays on the PC.

The Windows app starts the local-only extension host itself. No terminal
command, separate server, or manual endpoint configuration is needed. The
extension host accepts paired requests only from this computer.

Updates
This prerelease is unpacked and does not auto-update. Download the latest
Chrome extension ZIP from the FractureOS GitHub Releases page, extract its
contents over the existing extension folder, then choose "Reload" for the
extension on the browser's Extensions page. Do not remove the extension or its
browser profile storage if you want to keep its pairing.

Limitations
- Some protected or cross-origin videos can appear blank even when capture
  starts successfully.
- Real Windows, browser, hub and physical TomTom streaming acceptance is
  tracked separately in docs/CHROME-EXTENSION-PLAN.md.
