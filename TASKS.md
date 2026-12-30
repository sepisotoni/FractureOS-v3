# FractureOS v3 task board

Status: v0.1.20.3 remains the latest stable release. v0.1.21.7 is the latest regular-channel prerelease. All public package checksums, the Windows in-app upgrade and matching device-tools retrieval, and the Linux hub upgrade passed. On 2026-12-19 the TomTom ran the `v0.1.21.7-menu-test` slot; earlier slots were retained. See [release validation](docs/RELEASE-VALIDATION.md).

[Add-ons dev-v0.1.22.4](docs/DEVELOPER-BETA.md) offers both standard and developer Windows installers as a manual prerelease. The first catalog supports installing two bundled presets and importing validated timer or palette JSON files. A curated online catalog and installable app components remain design work. Open tests include physical stock boot and recovery, sustained WinUSB media, production driver signing, ARM64 runtime and Windows Server. See the [candidate checklist](docs/E2E-CHECKLIST.md#dev-v01224-manual-add-ons-beta).

Checkboxes mean the stated deliverable is complete, not merely discussed. Design tasks and implementation tasks are tracked separately. Update this file as each deliverable lands; add evidence or a limitation alongside completed implementation tasks. Experimental features remain open until demonstrated on the target hardware or explicitly declined by the owner.

## Historical handoff — 2026-12-19

This handoff records development context from before the v0.1.21.7 prerelease. That beta has since been published; inspect the current branch and working tree before making changes, and preserve any unrelated work. Read `docs/RELEASE-VALIDATION.md`, `docs/BOOT-CHAIN.md`, `docs/WINDOWS-DRIVERS.md`, `docs/PORTABLE-IMAGE.md` and `drivers/usb/PROTOCOL.md` for evidence and limits before changing anything. Follow the repository device/integration skills and mandatory `docs/RELEASE-PROTOCOL.md`.

The requested six items are startup sound, device update/rollback, shutdown-button wake, charging-only behavior, direct Windows USB, and a portable image. At that point the owner had observed a silent reset and deferred ESP32 recovery work and the production USB VID/PID decision; do not ship the private test ID. Shutdown does not wake by power button on this device, but Suspend wakes by button and experimentally by USB. The portable image has only disposable filesystem tests; the saved internal-storage snapshot was inconsistent and ESP32 recovery is unverified. Do not equate it with verified flash recovery.

The Windows update client and a physical test-slot update passed, including a deliberately lost start reply. Physical failed-slot rollback and power-loss recovery remain open. Earlier, one direct Windows WinUSB unplug/replug passed with a fresh session and status; a subsequent direct media attempt failed at device enumeration/readiness with Windows Code 10 near test expiry; the cause of that failure is unknown. Later direct media trials passed with silent audio slower than real time, and two further reconnects succeeded with an experimental bus-power monitor; see [the USB protocol](drivers/usb/PROTOCOL.md). Audio timeout diagnosis identified a 500 ms raw receive timeout; a development-only two-second raw timeout passed three lab-bridge silent-media trials, but audible quality, sustained direct WinUSB media, long-duration reliability, dashboard integration, production gadget startup, and USB identity remain open. The experimental CLI requires explicit IDs and is not a normal product connection.

A temporary Windows x64 display driver sent three test frames acknowledged by the ONE v6 over direct WinUSB. Full desktop use and production signing are open. The audio driver built on Windows x64 but was not loaded under the machine's current kernel signing policy. The owner expects a signing key later and previously asked about existing signed alternatives. Do not claim either driver is release-ready.

At handoff the physical ONE v6 responded over normal USB Ethernet, with current slot `v0.1.21.5-lost-reply-624a4c` and previous slot `v0.1.21.5-raw-audio-test`; test settings matched and temporary USB modules were removed. Recheck before use. Windows test PC was `192.168.101.110` (SSH user `Sepiso Toni`), Linux hub `192.168.101.105`, TomTom `192.168.101.115`; do not assume addresses remain valid. The owner agreed to cable moves during this session; reconfirm availability before another timed physical test. The user's unverified ESP32 programming idea is deferred.

At handoff, Go formatting, vet, race suite and four cross-builds passed; 59 Python device/boot tests passed with temporary mtools/Unicorn, 11 USB fixtures passed, and nine preview comparisons matched. Subsequent changes need their own validation. These are not release validation. Preserve private artifacts and credentials; never commit them.

## USB, early boot and recovery investigation

- [x] Compare interactive desktop extension through the Linux hub and direct Windows USB on the ONE v6. The owner confirmed matching colors with RGB565 in the [separate preview](docs/RELEASE-VALIDATION.md#direct-desktop-on-the-one-v6). The hub still felt smoother. Motion performance, dashboard integration and sustained link testing remain open.

- [x] Remove early boot sound on the owner's ONE v6. The 5.5003 flash readback matched the simulation exactly and the owner confirmed two silent resets on 2026-12-20. See [physical mute test](docs/BOOT-CHAIN.md#physical-mute-test).
- [ ] Check repeated battery starts after the reported mid-sound cutouts. A successful reset does not establish the original cause or rule out a power fault.
- [ ] Design a manageable TomTom OS-update flow: show the device's installed and available versions, verify downloads, stage an update, provide visible progress and health checks, and roll back to a previously healthy application/system slot after interrupted or failed activation. Keep bootloader updates separately identified and test recovery on the spare device. The development deployer stages verified files and records a responding previous slot. Fake-slot rollback and a Windows-to-development-hub update into a real test slot passed on the physical ONE v6. The Windows button and progress messages are in development. A Windows client also completed a physical test-slot update after the hub deliberately dropped its start response. GUI-driven deployment, direct USB, device-side interruption, power-loss recovery and real-slot rollback remain open.
  - The local supervisor also recovers to a valid previous slot when the current-slot marker is missing or malformed; disposable-filesystem tests passed. The change is not deployed and does not establish FAT power-loss recovery.
- [ ] Validate battery shutdown and a fresh power-button start without the reset pin. The [power test slot](docs/BOOT-CHAIN.md#one-v6-shutdown-test) requests board power-off on battery and refuses shutdown under external power. The connected guard passed on the ONE v6. Suspend remains a separate choice.
- [ ] Investigate a bootloader charging screen: on charger insertion while the TomTom is off, show a brief battery animation before the display goes dark, without starting FractureOS. Trace the Casablanca power/charging circuitry, GPF1 wake signal, CPU rails and reset behavior; observe USB and, if available, current or serial activity during an unplug/reconnect test. Determine whether external power starts the CPU from actual power-off or whether the existing bootloader-resume sleep path is required. Trace the bootloader's wake-reason and display code, confirm charging status separately from power presence, establish recovery, and validate the behavior and power-button startup on the device. The owner saw only the charging light after reconnecting USB while shut down. A temporary USB-wake setting did wake the screen on cable reconnect from Linux Suspend, which is a different state; see [boot investigation](docs/BOOT-CHAIN.md#charger-insertion-and-power-off-investigation).
- [ ] Make direct Windows USB usable: the existing gadget is CDC ECM (0525:a4a1). A temporary [raw WinUSB prototype](drivers/usb/PROTOCOL.md) passed physical command and small file tests, and the owner confirmed a single red screen frame. On 2026-12-18 a short raw PCM stream was sent and the owner confirmed hearing it. A later Windows-to-TomTom lab-bridge test passed concurrent status, full-size file, silent audio and an acknowledged screen frame. An explicit experimental Windows hub mode can create and restart raw sessions, and its authenticated status API passed against the physical device through the lab bridge. Later direct WinUSB trials exercised concurrent silent audio, screen and status, and two reconnects succeeded with an experimental monitor. Audio ran slower than real time; stream closures, sustained performance and recovery remain unresolved. Dashboard integration, device gadget startup, production cancellation, sustained audio/video and interrupted-transfer tests remain open. The owner deferred the release USB identity decision to a future update; private test IDs must not ship.
  - Unreleased follow-up fixes Go mux wakeup and close ordering races, adds an opt-in gadget reset/teardown watchdog and bus-power disconnect monitor, and uses overlapped WinUSB I/O. Three concurrent direct Windows media/status trials passed but ran slower than real time. The first reconnect failed with Code 10; with bus-power monitoring, two later unplug/replug tests recovered status and a further media/status trial passed. Settings and normal Ethernet were restored. Audible quality, long-duration reliability, interrupted I/O, automatic startup and production recovery remain open; the earlier Code 10 cause is not proven. A [community ID request](https://github.com/pidcodes/pidcodes.github.com/pull/1479) is pending and no PID is assigned.
- [x] Install the early FractureOS startup logo on the owner's TomTom. After a hardware reset, the owner observed the Fracture logo and a flash readback matched the intended logo and version changes. See [boot investigation](docs/BOOT-CHAIN.md).
- [ ] Establish independent bootloader recovery and verify a full power-off cold boot. The older SD `system` file alone is not a verified rollback method.
- [ ] Design and test a portable install image against a spare card or equivalent recovery media. Specify partition layout, licensed contents, device compatibility, settings migration, integrity checks and recovery; distinguish this from the existing application installer. A [private image builder](docs/PORTABLE-IMAGE.md) passes FAT16 fixtures and a FAT32 check with a local OpenTom base. Physical boot and recovery remain open.
- [ ] Verify the archived kernel source, local patch, configuration and kernel image in `third_party/tomtom-kernel` with a reproducible build before treating them as a replacement. The full `ttsystem` remains private and is not included in the repository.

## R — Initial deployable release (bounded subset of the roadmap)

- [x] R01 Build C framebuffer clock, switch-operated launcher, profiles, countdown/stopwatch, visual alarm and persistent settings.
- [x] R02 Reuse nine original face designs as data assets; exclude old sidebar/Nano-X/weather application code; retain font notices and artwork provenance.
- [x] R03 Load only the selected atlas; add editable colors/rectangles, face reset and host JSON import/export.
- [x] R04 Add an iOS-inspired pure-black UI, compact text atlas, geometric symbols and brief selection animations; add customizable UI themes and optional face recoloring; restore the original blue face with date/seconds, retain optional large stacked/horizontal layouts, blinking colon and hour-only behavior during minute 00.
- [x] R05 Run C core/face checks on the real ARM device; verify upload readbacks and capture framebuffer output.
- [x] R06 Implement TLS/pinned-certificate Go hub, CLI and on-demand settings UI.
- [x] R07 Implement separate optional Linux metrics worker and native Windows tray; cross-compile both PC architectures.
- [x] R08 Build platform-selecting Linux/Windows installers and uninstallers; Linux install/uninstall fixture passed.
- [x] R09 Manually check all nine faces with extra information, rehearse device restore/reinstall and test the actual TLS hub, collector shutdown and settings endpoints.
- [x] R10 Publish repository and release downloads, then test the public installation command. v0.1.7 public installation completed on the Linux hub.
- [x] R11 Validate Windows installer/tray on a real Windows session. Windows x64 runner passed native UI, tray close, in-place update/reopen and uninstall. Owner-specific playback acceptance remains separate; the owner reports PawnIO works.

## U — Requested UI, input and media revision

- [x] U01 Add separate Timer/custom duration, Stopwatch/pause/lap/reset, Alarm/custom time, Media and Settings pages.
- [x] U02 Add release-based 1.5s Back, 3s Home, 4.5–7s cancel and 7s+ suspend gestures with optional colored indicator. Owner physically confirmed indicator and Back/Home on preview. Suspend/reboot/shutdown have not been executed during development.
- [x] U03 Render date/seconds at final readable size and thicken digits by configurable 0–2 pixels; dynamically size status information. Manual device captures recorded.
- [x] U04 Restore CPU/RAM icons, add disk and download/upload measurements; verify live hub values and lazy worker shutdown on device.
- [x] U05 Implement a Windows Spotify client bridge without developer credentials; validate device/hub payloads and Windows cross-builds. Real Windows playback/artwork/control acceptance remains separate.
- [x] U06 Package, deploy and publish v0.1.8, update controls/install documentation and verify public installation. Version-pinned GitHub installer completed on Linux and the hub service reported active.

The P-series checkboxes below describe complete target modules. Initial implementations above do not imply those broader acceptance criteria are finished.

## V — Dashboard, weather and compact UI revision

- [x] V01 Hide missing metrics, show maximum traffic direction, center the date and adapt crowded clocks to horizontal time.
- [x] V02 Add on-device face/theme previews, day/night appearance and a compact neon dashboard face.
- [x] V03 Add persistent on-device module switches and PC controls.
- [x] V04 Add an opt-in hub weather worker, unusual-only settings and compact weather symbols.
- [x] V05 Add separate native Windows and web dashboards, with no dashboard process while closed.
- [x] V06 Build an Inno Setup installer with uninstallation and publish downloadable builds.
- [x] V07 Correct Linux/TomTom LAN address ownership and verify routing.
- [x] V08 Add authenticated notification forwarding and application exclusions. Silent webhook and an opt-in Windows listener candidate are implemented; Store/install/runtime gates and notification sound remain pending.
- [x] V10 Replace disk widget with live CPU temperature; add optional signed PawnIO sensor support for Windows.
- [x] V09 Manually validate on the TomTom, preserve settings and document measured limits.

## W — Adaptive dock, media controls and branding

- [x] W01 Pack timers/stopwatch/alarm into one measured strip; dock telemetry beside media/weather.
- [x] W02 Add rounded notification overlay, optional artwork and configurable 10-second lifetime.
- [x] W03 Add configurable 30-second menu inactivity timeout with preview cancellation.
- [x] W04 Draw Spotify and transport/volume/more icons; add player clock.
- [x] W05 Add bounded on-demand synchronized/plain lyrics lookup and authenticated lyrics webhook.
- [x] W06 Correct PawnIO access handling and add an explicitly approved elevated sensor helper. Flow and pinned-module checks implemented and Windows builds passed; the owner reports PawnIO works on their PC. The exact hardware and authorization path were not independently inspected.
- [x] W07 Create one FractureOS vector logo, app/tray/installer resources and web favicon; replace backed-up TomTom icon. Final root icon SHA-256 verified after reconnection.
- [x] W09 Add on-demand cached hourly/7-day Weather app.
- [x] W10 Add verified one-click app updates in native/web dashboards.
- [x] W08 Manually inspect real-device layouts/lifecycles, build Windows installers, deploy and publish. Final v0.1.10 activated after reconnection with settings preserved; matching Linux hub installed. Windows updater acceptance passed; W06 tracks actual sensor hardware separately.

## D — Design

- [x] D01 Reconcile requirements, inspected hardware, broken touch input, and physical connectivity. See `docs/ARCHITECTURE.md`.
- [x] D02 Define component ownership, actual unloading, scheduling, resource targets, and failure handling.
- [x] D03 Define protocol, configuration, face format, extension contract, and update/recovery design.
- [x] D04 Specify all README modules, defaults, dependencies, and acceptance scenarios. See `docs/MODULES.md`.
- [x] D05 Order implementation work and record hardware/platform gates in this task board.

## P0 — Prove the platform

- [x] P000 Build and verify Telnet/transfer harness, diagnostic C binary and device shell smoke script. Final run: 17 harness checks and seven C primitive checks passed; six host protocol regression tests passed. See `docs/DEVICE-VALIDATION.md`.
- [x] P001 Record current boot scripts, mounts, device drivers, relevant kernel headers, compiler ABI, libc/loader and executable format. Current boot image matched the local OpenTom build; targeted backups and SDK provenance saved. Previous prototype directory is absent.
- [ ] P002 Produce a reproducible ARMv5 build toolchain/sysroot compatible with Linux 2.6.13 and the discovered ABI. Installing an ARM compiler alone does not establish compatibility.
  - Progress: `tools/verify-legacy-sdk.py` checks every recorded SDK archive/compiler/sysroot/header/source hash and builds the device app and probe twice to verify byte-identical output. The tested archive hash matches provenance. A portable toolchain package/bootstrap and fresh-machine validation remain outstanding.
- [x] P003 Build and run a minimal v3 C binary on-device; 10,728 bytes, exit 0, libc-only dependency, 424 KiB measured RSS. Transfer readback SHA-256 matches.
- [x] P004 Validate framebuffer ioctls, pitch, offsets and pixel format using a reversible display session.
  - Verified RGB565/pitch/offsets and live rendering on the device; framebuffer screenshots captured during release validation.
- [ ] P005 Validate touch press/release, noise and power-button durations; inspect existing power policy before replacing its event owner. No coordinate-based navigation requirement.
- [ ] P006 Validate brightness, RTC retention, battery status, audio output and GPS separately. Record unsupported capabilities explicitly; do not infer hardware from device-node names.
  - Progress: brightness 30, battery voltage/charge status and RTC read verified. GPS hardware reports Global Locate (`gpstype=128`); the original `gltt` helper produced a valid fix when run with a process-scoped `LD_LIBRARY_PATH` to the existing `/mnt/sdcard/opentom/lib`. No library was copied or persistent configuration changed. RTC retention, brightness writes and audio remain unverified.
- [x] P007 Save a host-side backup and boot-file hashes; define and rehearse restoration before enabling v3 autostart.
  - Boot image/start scripts backed up and hashed; live restore/reinstall rehearsed. This is a targeted recovery backup, not a full SD-card image.
- [ ] P008 Establish Linux/device and real Windows measurement baselines. Windows runtime tests require access to a Windows session; cross-compiling is not runtime verification.

## P1 — Local clock and module foundation

- [ ] P101 Add build layout, dependency/license manifest and native simulator sharing C renderer and input logic.
- [ ] P102 Implement supervisor, exclusive display/input ownership, module registry, leases and worker shutdown.
- [ ] P103 Implement framebuffer renderer, bounded assets, dirty rectangles, fonts and minimal face (M01–M02).
- [ ] P104 Implement coordinate-free launcher and gesture state machine, configurable actions and input noise handling (M03).
- [ ] P105 Implement persisted settings, configuration revisions and local rollback (M18).
- [ ] P106 Implement time validity, timezone transitions, scheduler and profile arbitration (M04–M05).
- [ ] P107 Implement alarms, countdowns, stopwatch, intervals, Pomodoro and reminders (M06).
- [ ] P108 Implement quiet feedback, dimming and capability-aware power behavior (M07).
- [ ] P109 Demonstrate standalone bedside, kitchen, travel, guest and focus modes with Windows and hub disconnected.

## P2 — Connected core and Windows configuration

- [ ] P201 Implement bounded protocol, subscriptions, time sync, pairing, revocation and reconnect (M08).
- [ ] P202 Implement Go Linux broker/service and USB route binding without replacing unrelated host networking.
- [ ] P203 Implement Go Windows native tray and separate on-demand settings/editor process (M09).
- [ ] P204 Implement face editor, templates, widget/action binding, preview, import/export and bounded device asset compiler (M10).
- [ ] P205 Implement status/activity worker and consent controls; demonstrate idle/active face switching (M11).
- [ ] P206 Implement optional Windows and Linux metrics workers and subscription aggregation (M12).
- [ ] P207 Implement full Settings coverage for device, profiles, inputs, privacy, modules, connections and updates.
- [ ] P208 Demonstrate Windows → Linux hub → USB TomTom flow, PC-off operation, and actual worker removal after last consumer exits.

## P3 — Integrations and remote operation

- [ ] P301 Implement weather worker and manual location/timezone defaults (M13).
- [ ] P302 Implement calendar summaries, local/imported calendars and scoped notification forwarding (M14).
- [ ] P303 Implement configured service checks, home automation adapter and action allowlist (M15).
- [ ] P304 Implement native Windows media sessions for Spotify/other compatible players (M16).
- [x] P305 Resolve provider choice: owner declined the account/developer API; use the Windows client bridge. No OAuth provider or token-refresh code is included.
- [ ] P306 Validate on-demand GPS location/time on the physical TomTom (M17). The GPS page, face widgets and invalid-fix handling are implemented in development.
- [ ] P307 Implement hub settings access, authenticated remote relay over private network, revocation and stale-command rejection (M08/M09).
- [ ] P308 Demonstrate remote administration and offline recovery; document extra USB-host requirement for a physically relocated networked TomTom.

## P4 — Updates and observability

- [ ] P401 Implement bounded local diagnostics, module status and opt-in history/export (M19).
- [ ] P402 Implement signed manifests, staged release slots, validation and activation journal (M20).
- [ ] P403 Implement startup health check, automatic application rollback and host-assisted recovery; keep bootloader/kernel outside routine updates.
- [ ] P404 Implement Go host/Windows updater helper and configuration migration rollback.
- [ ] P405 Validate interrupted transfer, corruption, disk full, failed startup and interrupted activation on test storage before device trials.

## P5 — Media/display experiments

- [x] P501 Implement opt-in PCM audio forwarding with Linux and Windows capture sources and adjustable device gain. Linux playback is verified; Windows runtime, CPU, underruns and end-to-end latency still need measurement (M21).
- [x] P502 Add display, region and app-window mirroring with RGB565 dirty tiles, PC-side activation and USB frame-rate measurement (M22).
- [ ] Provide a signed TomTom-branded virtual Windows playback endpoint. The [x64 audio driver and loopback probe](drivers/audio/README.md) built on Windows. Ten offline position checks and eight Windows audio tests passed. The test signature was rejected by kernel policy. A test VM, live loopback, physical playback and production signing remain open.
- [ ] P503 Evaluate reuse of an installed virtual display driver for true extension (M23). [Virtual Display Driver 25.7.23](https://github.com/VirtualDrivers/Virtual-Display-Driver/releases/tag/25.7.23) is a candidate. Check Windows package trust, compatibility and licensing before offering any bundled installation. If reuse falls short, evaluate a FractureOS package based on [Microsoft's IddCx sample](https://learn.microsoft.com/en-us/samples/microsoft/windows-driver-samples/indirect-display-driver-sample/).
- [ ] P504 Implement and validate virtual monitor connect/disconnect, mode handling, frame forwarding and recovery on Windows; keep driver opt-in.
  - The [IddCx driver and host integration](docs/WINDOWS-DRIVERS.md) passed a test-signed Windows 11 x64 trial with monitor creation, frame changes, exclusive ownership, explicit disconnect, handle cleanup and Go mirror packet parsing. [Hardware testing](docs/RELEASE-VALIDATION.md#extended-display-over-raw-usb) covered three solid-color frames. Production signing, ARM64 runtime, lock and sleep recovery, and sustained desktop use remain open.
- [ ] P505 Document measured support matrix and unsupported modes. No simulated success for unavailable audio/driver functionality.

## P6 — Release readiness

- [ ] P601 Verify parser bounds, module lifecycle, protocol C/Go compatibility, clock transitions, gesture ambiguity and action authorization with meaningful tests.
- [ ] P602 Measure idle and active RAM/CPU/wakeups; compare against architecture targets; fix regressions or document evidence-based revised budgets.
- [ ] P603 Run device soak with 100 profile/module cycles, USB reconnects and a 24-hour clock/alarm session.
- [ ] P604 Validate Windows tray restart, login/logout, sleep/wake, editor closing and disabled-collector behavior on a real Windows machine.
- [ ] P605 Complete installation/restore instructions, capability matrix, package provenance and release notes.

## v0.1.21.4 handoff (historical)

v0.1.20.3 remains stable; v0.1.21.4 is published as a prerelease on merge commit `8fec8e6`. Local Go/device checks, 14 extension tests, four host cross-builds, Windows installer workflow 46800256322, all eight public package checksums and updater workflow 46801210555 passed. The Linux hub was upgraded and its settings page plus read-only dashboard APIs returned HTTP 200. A synthetic two-source takeover was confirmed by the physical TomTom, with a clean stop and link recovery. Actual browser capture/UI, visual frame inspection and real-video latency/soak remain open.

The public device payload is active in TomTom slot `v0.1.21.2`. Its settings SHA-256 remains `7c73078a84cb839a8734aad39a4e32033ab95e85a8b8943d3aac09f904461736`; the deployment backup is under `~/.local/share/fracture-v3/backups/20261201T233229Z-c13f59`, with the original startup saved on-device as `/mnt/sdcard/fracture-v3/stock-start.sh`. The latest hub status query showed `link_live=true` and `mirror_active=true`; this session did not start or stop the active share, so it is not controlled capture evidence.

The physical compact-protocol test remains synthetic: over the full 20.05-second intervals, 106 RGB565 frames equal 5.29 FPS and 164 RGB332 frames equal 8.18 FPS; the old-device RGB565 fallback was also acknowledged. The compact result remains below the 15 FPS input target. No interactive browser session was available beyond GitHub login, so actual Chrome capture/subtitle visibility, Windows streaming, cursor visibility, capture-to-display lag, a 10-minute compact-mode soak and PC resource use remain unverified. The earlier 10m56.5s soak and its 33.34 ms send-loop / 10.87 ms host-frame-age figures predate compact mode and are not capture-to-display latency.

Post-release review found no additional significant extension lifecycle defect in the reviewed source, but did identify a medium-severity mirror issue: sink write failures and acknowledgement-reader EOF can return `nil`, making a disconnected stream appear to finish successfully. It remains unfixed in the published release. An unreleased optional-subtitles change is in `feature/optional-video-captions`; its default remains video-only, and its Node routing tests pass, but it has not been exercised in Chrome or on the TomTom. Broader P-series roadmap items remain open.

## X — v0.1.11 playback, navigation and local preview

- [x] X01 Buffer timed lyrics on-device, track subsecond playback and seeks/pauses; use song title in header and Spotify in Media.
- [x] X02 Batch telemetry and keep the last valid readings through a five-second delivery grace period.
- [x] X03 Power opens Apps; touch opens Quick settings with real battery/link information. Group timer, stopwatch and alarms inside Clock; add Home.
- [x] X04 Refine the curved purple/blue F; add a lightweight Fracture → FractureOS startup animation and inspect the earlier boot-logo mechanism. Application animation checked; earlier firmware graphics remain unchanged.
- [x] X05 Render the home preview locally on Windows using the shared C renderer and synchronized face/theme/font/model data; unload it when hidden.
- [x] X06 Check on TomTom and Windows, preserve settings, package/install and publish v0.1.11 with explicit hardware limits.

## v0.1.12 — requested feature scope

- [x] V12-01 Add a date above and seconds at lower right on every supplied face except the owner's Nunito face; redesign TomTom Quick settings as compact icon-led tiles. Installed v0.1.12 on 2026-11-01, then deployed the refined centered-tile/top-right-status layout to a separate same-version slot with settings preserved; owner visual acceptance is pending.
- [x] V12-02 Add a read-only Today agenda from a user-configured ICS feed URL; send bounded upcoming summaries to the device. Disabled by default; local recurrence/payload tests pass, but no personal feed URL or new device build has been configured/validated.
- [x] V12-03 Add notification quiet hours using the Windows host's local time. Quiet-window notifications are dropped rather than replayed.
- [x] V12-04 Add opt-in Windows tray startup at user login. The existing Inno Setup installer exposes an unchecked startup task.
- [x] V12-05 Add notification listener/permission/hub/device health diagnostics, last-success time and a synthetic test-forward action. Code is implemented; Windows runtime acceptance remains gated below.
- [x] V12-06 Improve exact per-app allow/block controls while retaining an explicit privacy opt-in. Matching supports app display names and Windows app IDs; block rules take precedence.
- [x] V12-07 Add quick-select face presets for common face/layout/theme combinations in the web Appearance view and on the TomTom.
- [x] V12-08 Check the battery signal before adding a warning: the current driver/app path exposes charge state but no trustworthy capacity or low-charge threshold. No percentage is inferred from voltage and no low-battery warning is added.
- [ ] V12-09 Verify Windows notification forwarding end to end (needs a packaged build for listener access).

## v0.1.12 Beta — host and weather polish

- [x] B12-01 Reorganize the desktop web dashboard into Overview, Device, Appearance, Integrations and System views with local SVG icons. Mobile-specific layout is intentionally out of scope.
- [x] B12-02 Expand Open-Meteo condition names and device labels to distinguish cloud cover, precipitation type/intensity, showers, fog, snow and thunderstorms; unknown codes stay explicit.
- [x] B12-03 Replace question-mark corruption in song titles with bounded ASCII transliteration and an explicit fallback for unsupported scripts.
- [x] B12-04 Consolidate the Windows Start-menu shortcuts into one FractureOS dashboard entry; retain optional tray startup and the standard Installed Apps uninstaller.
- [x] B12-05 Validate the web dashboard in Chrome, capture a README screenshot, measure host process memory and check collector/preview cleanup. Desktop navigation passed; mobile-specific layout was subsequently dropped per owner request. Visible-view polling and the previous v0.1.11 native-preview unload evidence are recorded in `docs/RELEASE-VALIDATION.md`. The 13,060 KiB RSS figure is a point sample, not a soak result.
- [ ] B12-06 Test real Windows notification forwarding end to end; no public claim is made until verified.

## v0.1.13 Beta — native and device refinement

- [ ] B13-01 Redesign the native Go/Win32 dashboard and make controls reflow at supported window sizes; retain lazy preview and worker lifecycles.
  - Development progress on 2026-12-12 includes task-based navigation, separate audio and sharing pages, a [catalogue of built-in apps](docs/images/windows-dev-apps.png) with individual settings, compact advanced settings and a pinned clock or menu preview. [Wine and renderer checks](docs/RELEASE-VALIDATION.md) passed. Windows visual and interaction acceptance is still required.
- [ ] B13-02 Refine TomTom app views with practical scalable navigation and weather condition artwork; four device-side face/layout/theme presets are implemented, but device deployment and artwork acceptance still require separate validation.
- [x] B13-03 Implement the opt-in read-only agenda with host-local Today filtering, recurrence expansion, bounded transient device summaries and optional locations. A live personal feed and physical TomTom acceptance remain unverified; notification diagnostics and quiet hours are implemented.
- [x] B13-04 Add a shared Go changelog and expose it in the web and native dashboards; clearly distinguish stable releases from unpublished Beta work.
- [x] B13-05 Refresh README and implementation/release guides to distinguish the published v0.1.14 base from the unpublished v0.1.15 Beta candidate and record remaining acceptance gates.

## v0.1.18.1 integration status

The v0.1.18.1 candidate preserves per-face hour-only overrides, defaults Neon to hour-only, and exposes the setting on Windows and the TomTom. Its configurable idle timeout covers ordinary menus. The candidate also adds city search and an on-demand exact screen capture alongside the web clock preview. Windows x64 installer, resize, staged updater and uninstaller checks passed. Physical Windows USB, ARM64 execution and published-update checks remain open. See [release validation](docs/RELEASE-VALIDATION.md).

## Future — not scheduled for 0.1.18.1

- [ ] F-01 Menu previews. The development build has a pixel-tested Settings root sample for theme selection. Live menu navigation remains open. For live previews, `render()` compiles `navigation_draw()` out of the `FRACTURE_RENDER_ONLY` build and the preview forces `menu=0`. Previewing menus needs `navigation.h` (and its `agenda.h`, `forecast.h`, `power.h`, `startup.h` dependencies) in the render-only build, menu/selection state in `home-state`, and the wallpaper blur levels (`wallpaper_blur1/2`, which the device derives from the undimmed image) exported as preview assets. Needs native pixel tests like `tests/preview_drift.sh`, an ARM build, and Windows DLL validation. Declined for 0.1.18.1.
- [ ] F-02 Web dashboard preview fidelity. The dashboard draws faces with browser fonts and hand-tuned scale factors; measured 17.6–22.3% of pixels differ from the device renderer (`tests/preview_drift_js.sh`, images in `docs/preview-drift/`). Any fix must not add a C toolchain dependency to the Linux hub (`CGO_ENABLED=0`).
- [ ] F-03 On-device wallpaper file backup/restore. Only the selection is backed up today (`previous.json`); a device-side copy of `wallpaper.rgb` would need new telnet shell commands and hardware validation.


## v0.1.19 development — desk and bedside controls

- [x] Merge the released v0.1.18.1 fixes into the v0.1.19 branch.
- [x] Show the reason for current and near-term weather warnings.
- [x] Add an offline quiet schedule, separate Bedside brightness, and a clean Bedside face.
- [x] Put brightness, mute and Bedside on the first Quick settings page. Add shortcuts to Weather and Agenda.
- [x] Honor device mute in the notification receiver and Windows forwarding. Expose mute and chime controls.
- [x] Show upcoming ICS events and send optional silent reminders.
- [x] Add wallpaper contrast backing and adjustable night dimming. Preserve style when switching presets from Windows.
- [x] Build Linux, Windows x64/ARM64, and ARMv5. Check overnight schedule boundaries, Quick settings, reminder suppression/deferral, warning visibility, and wallpaper persistence locally. Existing Go and C checks passed, and six native home preview cases matched pixel for pixel.
- [ ] Validate quiet-hour transitions, Agenda reminders from a live feed, and visuals on the physical TomTom and Windows.


- [x] Add a persistent clock format override while retaining per-face hour-only, layout and color settings.
- [x] Rebuild the native dashboard navigation and paint labels in their own columns. Use a single tray and dashboard process.
- [x] Read the Windows primary monitor wallpaper and let notification text display before artwork transfer.
- [x] Keep Windows device deployment available after updating from Setup by verifying and fetching the portable device tools when needed.
- [ ] Measure actual notification delivery and validate wallpaper selection on the owner's Windows session.

## Shipped in v0.1.20 through v0.1.20.2

- [x] Raise the screen forwarding target to 30 FPS, report device-confirmed FPS and cap optional recordings at 100 MB per session.

- [x] Adjust lyric timing for device connection delay, correct LRC offsets, and reload the lyric window when the page reopens.
- [x] Add Settings → Display → Wallpaper on TomTom with the PC desktop, three presets, and the five most recent custom images. Keep a saved copy of the PC wallpaper for when the desktop is unavailable.
- [x] Group TomTom Settings under Clock, Display, Apps & alerts, and System. Return to the parent menu when closing a submenu or cancelling an editor or preview.
- [x] Add wallpaper previews on TomTom, web and Windows. Stage other appearance choices before applying them and use pill switches in both dashboards.
- [x] Load gallery assets only while browsing, cancel hidden preview transfers, and match Windows sensor and media workers to visible consumers.
- [x] Align Windows and web dashboard navigation, group notification settings with collapsible app filter editors, and retain quiet-hours preferences when disabled.
- [x] Cache five notification icons on the TomTom so repeat notifications can display text and the icon together.
- [x] Verify the native Windows notification and quiet-hours controls, and confirm cold and warm notification icons on the physical TomTom.
- [ ] Verify lyric timing with Spotify on Windows and exercise the wallpaper picker on the physical TomTom in Direct USB and Remote Hub modes.

## Feature backlog

- [ ] Complete first-time PC ↔ hub pairing and hub/PC ↔ TomTom pairing with a time-limited, user-enabled TomTom Settings flow. Paired-hub rediscovery is implemented locally for the Windows app using the saved TLS certificate pin; it does not provision credentials or authenticate the current root Telnet device transport. Do not present discovery as device authentication. Real Windows and device validation remain open.

- [x] Add an explicit warning/confirmation before replacing an active TomTom stream from the Windows forwarding page, Chrome extension, or Chrome prototype; Cancel preserves the current source. Implemented on `feature/confirmed-stream-override`, not in a published release.
- [ ] Live-check replacement and cancellation across sources on Windows and the physical TomTom.
- [ ] Validate the v0.1.20.4 bounded screen-forwarding send queue with a live Windows capture and physical TomTom; measure capture-to-display latency.
- [ ] Validate the v0.1.21 Chrome tab-forwarding prototype with playback audio on the PC (`fracture chrome`, see `docs/CHROME-FORWARDING-PROTOTYPE.md`); test background playback, measure capture-to-display latency without saving per-frame images, reduce video lag, and evaluate an adjustable local audio delay.
- [x] Implement the unpacked Chrome extension source for right-click video, tab, and screen/window forwarding, with one-time Windows-app pairing, FractureOS branding, actionable status/errors, Fit/Fill, performance settings and one-share controls (`chrome-extension/`; see `docs/CHROME-EXTENSION-PLAN.md`). Published in the v0.1.21.2 prerelease; Windows CI verified native code generation/revocation, but interactive browser pairing remains open.
- [x] Add an opt-in RGB332 tile protocol for Chrome video-element shares, preserve RGB565 Exact mode, and negotiate/fallback for older devices. Host/C tests pass; the real v0.1.20.1 device rejected the new request and displayed an acknowledged RGB565 fallback frame; physical test-slot output reached 8.18 FPS versus 5.29 FPS RGB565 over the same 20.05-second synthetic full-screen interval. Included in the published v0.1.21.2 prerelease; see `docs/RELEASE-VALIDATION.md`.
- [ ] Validate the Chrome extension end-to-end on the real browser and physical TomTom. The synthetic host/hub/device test does not exercise Chrome capture, the Windows app or video decoding. Real tab/video/screen forwarding, background playback, audio, cursor rendering, capture-to-display latency and a 10-minute compact-mode soak remain open. The current browser session exposes only GitHub; keep capture-to-display measurements separate from host frame-age statistics.
- [ ] Verify cursor rendering in Chrome static-tab shares and native Windows screen/window shares; current evidence is unit coverage and a Windows cross-build only. Measure PC CPU use before claiming an efficiency improvement.
- [ ] Validate capture-generation IDs in Chrome: local source associates tab capture end/error events with the originating share, with a mocked regression test. The published extension is unchanged.
- [ ] Reduce or measure the host's 307,201-byte frame scratch allocation at 15 FPS; current 4.6 MB/s estimate is source-derived, not runtime GC/CPU evidence.
- [ ] Measure the video content-script base64 bridge in Chrome and evaluate transferable/recycled frame buffers; current ~11.8 ms/frame result is a Node microbenchmark only.
- [x] Validate mirror stream termination on the physical TomTom. The Power action closed the receiver, the development Chrome extension showed the error, and a fresh share succeeded. The subsequent Disconnect dialog preserved pairing on cancellation and revoked it on confirmation. See the [end-to-end checklist](docs/E2E-CHECKLIST.md).
- [ ] Finish and validate optional subtitle capture on `feature/optional-video-captions`. The setting keeps video-element capture as default and switches to whole-tab capture when enabled; unit coverage passes, but Chrome behavior, visible subtitle rendering, whole-tab crop, resource use and device output remain unverified. Do not treat this as part of the published release.
- [ ] Validate the unreleased Chrome screen/window-picker and video-port cleanup fixes in an interactive browser; mock tests pass, but the public v0.1.21.2 extension still contains the picker signature bug.

- [x] Add a visual face editor for digits, the date, and three widgets. Preview changes before saving and keep layouts portable through JSON import/export (P204).
- [x] Add an on-demand GPS page with fix age and a clear waiting state, plus optional face widgets for the last location and UTC (P306).
- [x] Add TomTom controls for wallpaper style, lyrics lookup, and notification chimes with a connected-hub indicator and save status (P207).
- [x] Verify the face studio and layout persistence, the GPS helper lifecycle and synthetic fix display, and device-to-hub settings on the physical TomTom.
- [ ] Confirm satellite acquisition outdoors and test the settings round trip in Windows Direct USB mode.
