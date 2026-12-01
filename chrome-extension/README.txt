FractureOS Chrome extension (unpacked prerelease)

1. Extract this archive into a folder.
2. In Chrome, open chrome://extensions, enable Developer mode, and choose
   "Load unpacked". Select the extracted folder containing manifest.json.
3. In the FractureOS install folder, start the paired host in a terminal:
   fracture.exe chrome --extension
4. In a second terminal in that folder, run fracture.exe chrome pair and enter
   the displayed code in the extension's Options page.

The extension sends video to the FractureOS host on this computer; audio stays
on the PC. This is a prerelease, unpacked extension, not a Chrome Web Store
release. Some capture modes and cursor behavior still need real-device testing.
