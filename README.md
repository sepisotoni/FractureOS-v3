<div align="center">
  <img src="assets/branding/fracture.png" alt="FractureOS logo" width="96" height="96">
  <h1>FractureOS v3 — Your quiet desk clock, powered by a TomTom ONE</h1>
  <p>
    <strong>Turns a classic TomTom ONE (v6) into a crisp, zero-bloat bedside &amp; desk companion — now with Direct USB PC hosting and a frosted glass dashboard.</strong>
  </p>
  <p>
    <a href="https://github.com/sepisotoni/FractureOS-v3/releases/tag/v0.1.20.3"><img src="https://img.shields.io/badge/stable-v0.1.20.3-62d1f8?style=for-the-badge" alt="Stable v0.1.20.3"></a>
    <img src="https://img.shields.io/badge/host-Go%201.22%20%2B%20Win32-00ADD8?style=for-the-badge" alt="Go 1.22 and Win32">
    <img src="https://img.shields.io/badge/device-C%20Framebuffer-1f2937?style=for-the-badge" alt="C Framebuffer">
    <img src="https://img.shields.io/badge/hardware-TomTom%20ONE%20v6-f28c68?style=for-the-badge" alt="TomTom ONE v6">
  </p>
</div>

---

**FractureOS v3** replaces the navigation shell on a repurposed TomTom ONE v6 with a lightweight C framebuffer clock and pairs it with a tiny Go companion on Windows or Linux. It boots quickly onto pure-black OLED-style faces, draws only when needed, and stays out of your way with minimal memory and CPU overhead.

Project-owned original software is available under the [MIT License](LICENSE). Third-party materials retain their own licenses and notices, including the archived TomTom kernel, Microsoft-derived audio-driver material, fonts and other attributed assets; see their accompanying notices and [asset provenance](docs/ASSETS.md).

**Two connection modes.** The Windows companion can host the hub locally in Direct USB mode, or connect to a Linux hub over pinned HTTPS. The current TomTom USB gadget presents CDC Ethernet, which needs a compatible Windows driver; direct USB has not yet been validated on the owner's PC. The Linux hub is the currently demonstrated connection path. Switch modes from System settings.

**Lightweight by design.** Background collectors for CPU/RAM, temperature, weather, Today agenda, lyrics, and audio capture use demand-driven lazy loading: workers only start while their widget or device page is actively visible, and unload cleanly when hidden or disabled.

<div align="center">
  <img src="docs/images/current-ui.png" alt="FractureOS clock face on TomTom ONE" width="46%">&nbsp;&nbsp;
  <img src="docs/images/notification-card.png" alt="Notification card overlay on clock dock" width="46%">
</div>

---

## Quick Install

### Windows (64-bit / ARM64)

Install using PowerShell (runs the verified Inno Setup `.exe` installer and creates a single **FractureOS** Start menu shortcut):

```powershell
irm https://raw.githubusercontent.com/sepisotoni/FractureOS-v3/v0.1.20.3/install/install.ps1 | iex
```

Or download `fracture-v0.1.20.3-windows-amd64-setup.exe` or the ARM64 equivalent and verify it against `SHA256SUMS`. [v0.1.20.3 release](https://github.com/sepisotoni/FractureOS-v3/releases/tag/v0.1.20.3)

### Linux (Host / USB Hub — x86-64 / ARM64)

On the Linux machine connected to your TomTom:

```sh
curl -fsSL https://raw.githubusercontent.com/sepisotoni/FractureOS-v3/v0.1.20.3/install/install.sh | sh
```

Then deploy the C clock binary to the USB-connected TomTom (requires Python 3 on the Linux host) and open Settings:

```sh
~/.local/bin/fracture device install
~/.local/bin/fracture settings
```

> **Note:** FractureOS uses the existing OpenTom kernel/drivers and backs up startup files before changing the startup script. When the device is running and reachable, `fracture device restore` restores the preserved OpenTom startup; it does not restore the original TomTom firmware or recover a damaged bootloader.

---

## Choose Your Setup Mode

| Mode | Best For | How It Works |
|---|---|---|
| **Direct USB to this PC** | Single-PC desk setup on Windows, pending a compatible USB network driver and validation | Runs the pinned TLS hub inside the Windows tray app and targets the TomTom at `192.168.101.115`. The existing device uses CDC ECM; selecting this mode alone does not install a Windows driver or configure the USB network. |
| **Remote Linux hub** | Always-on hub (Raspberry Pi / Linux box) + Windows PC | Linux runs `fracture serve` over USB (`192.168.101.105:47831`); Windows connects over pinned HTTPS using your certificate fingerprint and bearer token from `fracture pair-info`. |

### Pairing Windows to a Linux Hub

On the Linux machine:

```sh
fracture config set listen 192.168.101.105:47831
systemctl --user restart fracture-v3.service
fracture pair-info
```

In Windows **FractureOS → Connection** (or web **System**): select **Remote Linux hub**, paste `https://192.168.101.105:47831`, the SHA-256 fingerprint, and bearer token, then save.

### Windows app redesign

The v0.1.21.7 prerelease introduces this Windows layout. Earlier published builds use the navigation shown below.

- **Home** opens common tasks. **Connection details** shows the last CPU, memory, temperature and traffic readings.
- **My TomTom** previews clock modes and approximate brightness. Choose **Save device settings** to apply your changes.
- **Personalise** keeps the preview still as you scroll. Choosing a face shows the clock. Choosing a menu colour shows Settings. Switch between **Clock** and **Menu** to compare, then choose **Apply to TomTom**. Wallpaper has its own Apply button.
- **Share screen** offers display, window and region sharing plus **Browser pairing**. The experimental **Extend desktop** option needs the [separate display driver](docs/WINDOWS-DRIVERS.md). A Windows 11 x64 trial passed local display and frame tests. **Existing second display** can share a separately installed virtual display. See the [driver guide](docs/WINDOWS-DRIVERS.md) for setup and testing limits. A production installer and testing on the TomTom are pending.
- **Apps** shows a [catalogue of built-in apps](docs/images/windows-dev-apps.png). Choose **Enabled** to see what’s turned on. Use **Manage** to set up Weather, Agenda, Music or PC temperature. In [Agenda](docs/images/windows-dev-agenda.png), leave the calendar link blank to keep the saved one. Use **Refresh** after connecting your hub.
- **Audio** selects a playback device. Choose **Refresh outputs** after plugging in headphones or installing a virtual cable. **Notifications** controls alerts. In **Connection**, use **Advanced options** for the hub fingerprint and token.

[Clock preview](docs/images/windows-dev-clock.png) · [Menu preview](docs/images/windows-dev-personalise.png) · [Desk mode preview](docs/images/windows-dev-profile.png) · [Test scope](docs/RELEASE-VALIDATION.md)

### Windows and TomTom updates

![FractureOS v0.1.19 Windows dashboard, with sidebar navigation](docs/images/windows-dashboard-v019.png)

- The native Windows app is built in Go using Win32 and GDI. Its clock renderer is a small C DLL shared with the TomTom. The setup program is built with Inno Setup.
- **Clock & faces** offers hour-only display at `:00` and menu timeout. Set a positive timeout to return to Home after inactivity. A value of `0` disables this, and the active player and lyrics pages stay open.
- **Appearance → Wallpaper** stages a preview before applying. In Direct USB, PC wallpaper follows the Windows desktop automatically. With a remote Linux hub, **Use this PC’s wallpaper** sends and saves a copy of the Windows desktop image.
- **TomTom Settings → Display → Wallpaper** lets you choose the PC wallpaper, three built-in presets, or up to five recent custom images while the hub is connected. The hub uses the last saved PC wallpaper when the desktop is unavailable. In Remote Hub mode, the running Windows companion supplies the current desktop image.
- Browse wallpaper and clock previews before applying. On TomTom, tap to see the next preview, press Power to keep it, or hold to go back. Use the arrows beside the chooser in the web dashboard or Windows app.
- **Face & widget studio** opens from **Appearance → Clock & faces** on the web or **Clock & faces** in the Windows app. Drag the four clock digits, date and up to three widgets, resize them in the fields, or import a layout for review. **Apply layout** saves it to the active face. Export a layout to use it with another face.
- **Apps → GPS** shows location, UTC and fix age on supported Global Locate TomToms with the OpenTom GPS helper installed. The receiver runs while the page is open. Optional face widgets show the last location or UTC for five minutes after a fix.
- The TomTom can change wallpaper brightness, night dimming and menu blur under **Settings → Display → Wallpaper style**. Find lyrics lookup and notification chimes under **Settings → Apps & alerts → Hub settings**. These controls require the hub connection and save the same preferences as the companion apps.
- Web **Overview → View TomTom screen** captures the current display on request. The Windows Home preview renders locally. **Weather** can search for a city or town, or take coordinates directly.
- **Screen and audio forwarding** in v0.1.20.1 lives under Windows **Integrations → Forwarding**. Select a display, app window, or display region and press **Start sharing**. The TomTom shows it automatically. Stop from Windows, the tray menu, or the TomTom's Power button. When closing the dashboard, you can keep sharing in the tray and remember your choice.
- The Forwarding panel reports frames the TomTom confirms it displayed. Optional recording saves captured frames under Videos → FractureOS and stops at 100 MB per session. A stationary screen sends heartbeats, so its displayed FPS can fall to zero.
- **Chrome sharing (v0.1.21.5 prerelease):** download and extract `fracture-v0.1.21.5-chrome-extension.zip`, then in `chrome://extensions` enable Developer mode and choose **Load unpacked** on the extracted folder. Keep the FractureOS Windows app running, open **Integrations → Forwarding → Chrome extension pairing**, generate a one-time code, and enter it in the extension's **Pairing and settings** page. No terminal command, separate server, or endpoint setup is needed. Use the popup to send a tab, or right-click a page/video to open other capture actions. When the TomTom is occupied, the extension and Windows forwarding page ask before replacing the current share; cancel keeps it running. Screen/window picker errors and video-port disconnect handling are fixed. An optional video-sharing setting includes website subtitles and overlays by capturing the tab; video-only capture remains the default. Audio stays on the PC. The extension is unpacked and does not auto-update; its options page documents manual updates. A controlled Chrome test verified same-page video recovery and replacement with acknowledgements from the physical TomTom. Protected-video handling, cursor visibility, and capture-to-display latency remain open.
- **Audio forwarding** can listen to the Windows default output or a specific installed playback device. Install a signed virtual cable and select its playback output to route individual apps through the Windows audio mixer. The TomTom's OpenTom USB connection currently presents Ethernet.
- For intentional device updates, run `fracture device install` from the Linux host installation. From v0.1.19 on Windows, run `fracture.exe device install` with Python 3 and the TomTom connected over USB. The installed app fetches the matching portable ZIP and checks its published SHA-256. The portable ZIP already contains the tools. Updating the companion and updating the TomTom are separate actions.
- **v0.1.21.7 prerelease:** Windows **Updates → Update TomTom** installs the device software matching the installed Windows app and shows transfer progress. In hub mode the Linux hub must run the matching version; in direct mode the PC needs Python 3 and a working network connection to the TomTom. The update client has been tested through a development hub; the dashboard button has not yet started a physical update.

---

## Features & Gallery

<div align="center">
  <img src="docs/images/windows-dashboard.png" alt="Native Win32 FractureOS Dashboard" width="46%">&nbsp;&nbsp;
  <img src="docs/images/temperature-clock.png" alt="Desk mode telemetry and CPU temperature" width="46%">
</div>

- **10 Editable Clock Faces & Live 320×240 Preview**: Classic stacked and horizontal `HH : MM` layouts, `0–2 px` digit weight, blinking colon, hour-only `:00` display (`10:00` shows `10`), and custom color/layout presets (`Classic blue`, `Warm sunset`, `Cool aqua`, `Neon compact`). Only the active 170 KB atlas stays in device RAM.
- **Native Win32 & Frosted Glass Web Dashboards**: Manage everything from the ultra-low-footprint Win32/GDI app (`fracture dashboard`) with its local C renderer preview, or launch the glassmorphic web UI (`fracture web`) complete with live 320×240 Home Preview and instant Minimal / Desk / Bedside switching.
- **Desk Telemetry (Linux & Native Windows)**: CPU load, RAM usage, CPU temperature (Linux `hwmon` or optional Windows PawnIO helper), and peak upload/download rate. Collected **only** when Desk mode is visible.
- **Weather & Stored Forecasts**: Powered by [Open-Meteo](https://open-meteo.com/) (CC BY 4.0) via the host — never directly from the TomTom — with 24-hour hourly and 7-day offline caches on the device.
- **Today Agenda**: Opt-in read-only HTTPS `.ics` calendar summary fetched only while **Apps → Today** is open.
- **Windows Spotify Companion & Synced Lyrics**: Reads local Windows media sessions (no Spotify developer keys/OAuth needed) and streams rolling 12-line timestamped LRCLIB lyrics while the Lyrics page is open.
- **Low-Latency Audio Forwarding**: Opt-in 16 kHz mono PCM streaming from Windows WASAPI loopback or Linux PipeWire/PulseAudio to the TomTom speaker, with adjustable gain (5% default).
- **Silent Timers, Stopwatch, Visual Alarm & Webhooks**: Measured bottom dock strip, hardware power-button hold indicator, and `POST /api/notifications` with optional `48×48` artwork cards.

<div align="center">
  <img src="docs/images/weather-hourly.png" alt="Stored 24h weather forecast" width="46%">&nbsp;&nbsp;
  <img src="docs/images/weather-weekly.png" alt="Stored 7-day weather forecast" width="46%">
</div>

---

## Everyday Device Controls

- **Home Screen**: Short **Power** press opens **Apps** (`Home`, `Clock`, `Agenda`, `Media`, `Weather`, `GPS`, `Settings`). Tap screen opens **Quick settings**, with battery/charging and hub link status.
- **Power Hold Gestures** *(acts on release)*: `< 1.5s` selects · `1.5–3s` goes back · `3–4.5s` returns Home · `4.5–7s` cancels · `7s+` requests suspend. Double Power press returns Home.

### New in v0.1.20.3

- **Screen forwarding** now catches up to the latest image when the TomTom is busy instead of building a backlog of older frames.

### New in v0.1.19

- **Time format** is available under TomTom **Settings → Clock**, web **Device**, and Windows **Clock & faces**. Choose 12-hour with AM/PM, 24-hour, or each face's own format. This preserves the hour-only display at `:00`.
- **Windows dashboard** opens from the tray or Start menu. Closing the window releases its controls and preview and leaves the tray running. Use **Exit** in the tray menu to stop the app.
- **TomTom Quick settings** opens with a tap from Home. Its four tiles adjust brightness, mute notifications, toggle Bedside, and open Settings. Tap to move between tiles and press Power to select.
- **TomTom Settings** groups controls under **Clock**, **Display**, **Apps & alerts**, and **System**. Hold the screen to go back one level.
- **Device → Quiet hours and bedside** sets a schedule in TomTom local time. Choose notification mute or automatic Bedside. Bedside uses its own brightness and a clean face. Timers and alarms still show visual alerts. On Windows, open **Clock & faces → Quiet hours and bedside**.
- **Weather** shows a warning for a current condition or one expected within six hours. **Unusual conditions only** limits the home weather display to warnings. The warnings are based on Open-Meteo conditions and configured thresholds. Consult local authorities for official alerts.
- **Integrations → Upcoming events** shows up to eight events across one to seven days from a private HTTPS ICS feed. Optional silent reminders appear before timed events while the hub and TomTom are connected. Quiet hours and manual mute also suppress those reminders.
- **Notifications** keeps per-app filtering, display duration, manual mute, and optional chimes. Quiet hours for the TomTom also apply to forwarded webhooks.
- In the 0.1.20 dashboard, open **Integrations → Notifications** to manage forwarding. **App filters** shows a summary of the allowed and blocked apps. Select **Edit**, then **Done** to review the summary and **Save notifications** to apply. **Device → Quiet hours** uses TomTom local time. The separate Windows forwarding schedule lives under **Notifications → Quiet hours · Windows PC**. Turning either schedule off keeps its saved settings for later.
- The TomTom keeps up to five recently used notification icons in memory. A repeat icon can appear with the card, while a new icon can arrive after the text.
- **Appearance → Wallpaper** includes day and night brightness, menu glass strength, and a solid backing for the clock digits. **Clock & faces → Custom / Crop studio** opens these controls from the Windows app.

### Essential CLI Commands

```sh
fracture status                         # Inspect device state JSON
fracture profile desk                   # minimal | desk | bedside
fracture face neon                      # Switch active clock face
fracture face-set layout horizontal     # stacked | horizontal | custom
fracture face-set hour_only 1           # Show only hour digits at :00
fracture theme midnight                 # midnight | teal | amber | blue
fracture timer 1500                     # 25-minute countdown
fracture alarm 7 30                     # Silent visual alarm (or: alarm off)
fracture notify "Build" "Done" "Ready"  # Push notification card
fracture config set connection_mode direct
```

---

## What Changed in v0.1.17

- **Dual Connection Modes**: Run Windows connected straight to the TomTom over USB (`direct`) or routed through a remote Linux hub (`hub`).
- **Native Windows Telemetry & Subnet Audio Fix**: Built native Win32 CPU/RAM reporting (`GetSystemTimes` / `GlobalMemoryStatusEx`) and relaxed TomTom audio peer validation to `192.168.101.0/24`.
- **Dashboard Overhaul**: Reorganized the native Win32 dashboard into symmetric cards with zero clipping, redesigned the web dashboard with dark frosted glassmorphism and an interactive 320×240 Home Preview, and consolidated Windows Start Menu search results down to one **FractureOS** entry.
- **Bug & Leak Fixes**: Removed a duplicate Go 1.22+ `/api/audio` route registration panic, removed duplicate `audio-start` dispatch, and closed leaked framebuffer descriptors on error paths in C.

> **Historical note:** `v0.1.11` established the Inno Setup `.exe` installer and in-app updater workflow, which remains the standard Windows distribution path today. Hardware notes and limits for previous builds are documented in [Release Validation](docs/RELEASE-VALIDATION.md).

---

## Documentation, Building & Recovery

- [Codebase Architecture](docs/CODEBASE-ARCHITECTURE.md) — module map across C device code, Go host, and installers
- [Face Format & Provenance](docs/FACES.md) — editable `.face` schema, 170 KB `.pgm` atlases, and font licenses
- [Current Implementation](docs/IMPLEMENTATION.md) & [Task Board](TASKS.md) — implementation status and open gates
- [Network & Recovery](docs/NETWORK.md) & [Device Validation](docs/DEVICE-VALIDATION.md) — USB networking and hardware notes
- [Boot chain investigation](docs/BOOT-CHAIN.md) — startup logo, audio, updater traces and physical-device evidence
- [TomTom kernel reference](vendor/tomtom-kernel/README.md) — archived source, configuration and kernel image; private full boot image excluded

Build & test from source (requires Go 1.22+ and OpenTom GCC 3.3.4 SDK via `FRACTURE_SDK` for device binaries):

```sh
sh tools/build-device.sh
go test ./host
python3 tools/package-release.py
```

To restore the preserved OpenTom startup on a reachable TomTom, or uninstall the host application:

```sh
fracture device restore   # On the Linux USB host
fracture uninstall        # Removes host files/services while keeping backups
```
