# Development validation — 2026-12-21

## Unreleased .6 development checks

The Windows dashboard repaint fix was exercised with the x64 executable under Wine using an offline configuration. At 1066×720, the original build left stale pixels after entering Personalise and Apps, changing the preview selection, and scrolling the editor. Resizing to 640×480 also left stale controls. After the fix, those five views matched a forced full repaint pixel for pixel. An additional Horizon/amber capture matched outside the animated clock preview. The compact layout showed the complete Clock & colours tab and menu preview caption. This check did not run on the owner's Windows desktop.

The icon refresh was reviewed across [55 device menu captures](DEVICE-MENU-REVIEW.md#icon-review-for-6-development). The ARM build and native navigation tests passed. The Windows companion cross-built for x64 and ARM64.

The latest-beta check found the public .5 release, verified its archive against the GitHub manifest, extracted the TomTom payload and loaded the packaged deployer. Tests exercised selection across multiple release pages, incomplete and draft releases, the same or a newer installed version, and keeping the chosen tag through the update request. Chromium exercised cancel, an up-to-date device, confirmation, a lost start response, and resuming progress after reload against a simulated hub. Ten deployer tests covered staging, verification and recovery paths. No physical application slot was changed during these checks.

## TomTom menu preview

The ONE v6 ran `v0.1.22.3-menu-grid-finish` after staged readback of all 30 payload files. Live framebuffer captures showed the Apps grid, Quick settings state labels and the brightness meter. A temporary change to 77% followed by Cancel kept the saved 100% automatic brightness limit. Clock tools, Agenda, Media, Weather and Settings opened through the new launcher. Device settings matched the pre-upgrade file byte for byte. Wallpaper hash, USB Ethernet, and live weather were verified. The original pre-preview slot remains on the device. This menu build is separate from the Windows beta packages.

## Windows everyday and developer views

The native Windows 11 dashboard test passed with both standard and developer builds. It opened the regular Apps pages at 640×440, returned from an app to the catalogue, used **Connection → Developer settings**, and checked that the preference persisted. Weather coordinates, recording, and USB diagnostics appeared when enabled and the ordinary sharing, city lookup, and hub-pairing controls remained available. The developer build offered the WinUSB connection choice when enabled. Go vet, race tests, and the Windows ARM64 build passed. Device streaming and driver installation were outside this UI test.

## Small Windows window and Horizon sky motion

The native Windows 11 test resized an open Audio page to 640×440 and 520×370. It retained the playback selector, reached Save by scrolling, and kept **← All sections** in place. The button returned to the category list, which reopened Forwarding. Enlarging restored the sidebar with the Audio controls still in place. The browser mockup separately exercised the list, back arrow, Forwarding tabs and time slider.

The Horizon sunrise and sunset use the cached forecast. Offscreen tests checked both sides of the solar arc and the moon’s continuity across midnight. All 21 device and PC renderer fixtures matched, including the clear night and rainy scenes. The device ARM build, both Windows executables and both renderer DLLs compiled. Go vet and race tests passed. Live ONE v6 framebuffer timing and physical display use remain to be checked on this development build.

## Horizon manual developer beta

[dev-v0.1.22](https://github.com/sepisotoni/FractureOS-v3/releases/tag/dev-v0.1.22) points to the tested branch commit `a4f55d8` on [PR #32](https://github.com/sepisotoni/FractureOS-v3/pull/32). This opt-in build uses its own tag so the numeric updater skips it. The PR remains in draft pending hardware checks. After publication the v0.1.21.7 Linux client checked the public feed and reported v0.1.21.7 with no update available. All ten public downloads matched the local and published manifests.

On the physical ONE v6, two offscreen 32-frame runs per scene measured mean CPU time per render before and after the changes. Rainy Horizon fell from 18.12 to 15.62 ms and Settings from 38.12 to 28.44 ms. A stress case that changed every digit on every draw rose from 10.62 to 14.06 ms because it continually invalidated the digit cache. These samples do not measure visible frame rate, input latency or USB bandwidth. The active device slot was preserved.

[Windows CI](https://github.com/sepisotoni/FractureOS-v3/actions/runs/50876047539) built both architectures and tested the dashboard and installer on x64. The sampled dashboard working set increased from 55.8 MB to 72.3 MB. The compact view restored its full controls on resize. An isolated Windows 11 x64 session verified the public setup hash in PowerShell. The released standalone hub binary downloaded and verified the device tools without a local tools directory. Python 3.12 opened the storage wizard and cancelled at the first prompt without writes to a target. The wizard was separately tested with a disposable copy of stock storage and a compatible private OpenTom build, with the pending bootloader file excluded on the copy.

The published Linux x64 installer passed in a separate prefix. Both clients loaded the dashboard, changelog, integrations and live status from the running hub. See [end-to-end results](E2E-CHECKLIST.md#dev-v0122-horizon-developer-beta) for open hardware checks.

## Horizon face on the ONE v6

The first transfer stopped before activation. The original app kept running. A fresh install verified all 29 files and started `v0.1.21.7-horizon-test`, retaining `v0.1.21.7-power-test` as the previous slot. After the hub selected [Horizon](FACES.md#horizon-development-preview), only the face name differed in the settings. The wallpaper and UI font matched their original files byte for byte. A framebuffer capture showed the night scene, date, time, live weather and media footer with sharing stopped.

Offscreen renders from the installed ARM binary matched the native renderer byte for byte at 06:42, 13:42, 18:42 and 21:42 local time. Those checks used simulated times without changing the device clock. The native preview suite passed all 11 comparisons and checked both sides of each scene boundary. Only the night scene was observed on the live framebuffer. This development test did not update the desktop app or publish a release.

The follow-up animation build `v0.1.21.7-horizon-motion3` was deployed to the ONE v6. Two live captures of the dawn scene showed the rain moving. Offscreen ARM checks at zero, two and four seconds matched the expected day-to-sunset RGB565 blend. The shared native preview passed all 11 comparisons and the Windows renderer DLL cross-compiled.

The ARM benchmark for a simulated rainy night with the music footer measured 56 ms of CPU time per frame before optimizing the small text renderer and 19 ms afterward. A 12-second live sample with rain and music measured 22.5% process CPU and 11.7 framebuffer updates per second including hub-triggered redraws. These measurements do not establish battery runtime. Settings matched the pre-test copy except for the brightness, which was 1% at recheck. The wallpaper and UI font matched byte for byte.

The `v0.1.21.7-horizon-brightness` slot adds moving tail lights, stronger drizzle and scene-based backlight control. Dynamic brightness was enabled on the ONE v6 with a 100% manual ceiling, and the PWM readback reported 100% in daylight. An offscreen ARM test verified the brightness targets for all four scenes, the sunset ramp and the Bedside override without changing the system clock. The previous animation slot was retained and the core and 11 preview checks passed.

The `v0.1.21.7-horizon-notice` slot shows notifications in a scene-coloured card. A silent test message appeared beneath the time and live weather on the ONE v6, then expired after its requested eight seconds. The framebuffer capture showed the app label, title, two lines of text and timeout bar. Settings matched byte for byte, and the brightness slot was retained as the previous slot. All 13 native preview comparisons passed, including the card with and without app artwork. The Windows renderer DLL cross-compiled. The physical test injected the notice at the device command boundary.

The follow-up `v0.1.21.7-horizon-notice-direct` slot removes the entrance slide. The preview suite verified that the card is fully visible on its first frame. A silent test appeared in place and expired on the ONE v6 with the settings preserved.

The `v0.1.21.7-horizon-weather` slot adds clouded skies and wet roads to Horizon. The ONE v6 received live drizzle (weather code 51), exported the matching RGB565 wet landscape hash, and showed cloud cover, wet asphalt and moving drizzle in a framebuffer capture. An offscreen ARM test matched the clear-to-wet midpoint and verified continuity when an overcast update interrupted the dissolve. The core suite and all 15 preview comparisons passed, and the Windows renderer DLL cross-compiled. The device settings matched the backup byte for byte.

The `v0.1.21.7-horizon-solar` hub and ONE v6 application slots synced seven dates of Open-Meteo sunrise and sunset times for the configured weather location. The installed ARM app read the cached forecast and produced the expected scenes and blend midpoints around both events in eight offscreen samples. The device clock and settings were preserved. The host tests, core tests and 17 preview comparisons passed, and the Windows renderer DLL cross-compiled. The original hub slot and the preceding device slot remain available.

The `v0.1.21.7-horizon-menus` device slot carries the scene into menus. Framebuffer captures from Settings and Media on the ONE v6 show the tinted wet landscape during live drizzle. The settings matched byte for byte and the saved wallpaper hash matched across the update. The legacy ARM build, core suite and all 19 preview comparisons passed, including Horizon Settings in light and dark appearances. The Windows renderer DLL cross-compiled.

The `v0.1.21.7-horizon-menu-colours` slot applies the solar scene palette to menu icons and selected controls. The live daytime Settings capture contained the expected gold icon colour. The ONE v6 also rendered all four palettes with simulated times in both light and dark appearances. The core suite and all 19 preview comparisons passed, and the Windows renderer DLL cross-compiled. Settings and the saved wallpaper hash matched across the update.

## Direct desktop on the ONE v6

On the test PC the previous timed cleanup had removed the Fracture display adapter but left its package in the Windows driver store. Rebinding the same package restored the enabled display interface and a working virtual monitor. The owner chose to keep the adapter installed. Secure Boot remained enabled and no test certificate was reinstalled. Persistence across reboot or a Windows update remains unverified.

The Windows x64 preview used the hub's latest-frame sender, 2,048-byte screen submissions and a temporary ARM gadget with larger reads and TCP_NODELAY on the screen socket. During the RGB332 trial the device acknowledged over 1,800 changed frames. The owner reported improved motion, a small remaining advantage for the hub and visibly reduced color quality. During a 16.7-second sample the preview client used 1.09 CPU seconds across four logical processors. That sample excludes the driver and the rest of Windows and does not isolate the cause of delays.

A second interactive preview sent RGB565 at the same 320×240 size as the hub and received over 850 changed-frame acknowledgements. The owner confirmed that colors matched the hub and found motion usable, with the hub still smoother. A full RGB565 frame uses 154,206 bytes compared with 77,406 for RGB332. Neither the sample counts nor the subjective comparison isolate the remaining bottleneck. The temporary Windows control negotiates both formats and can switch within the same session. The [development CLI](../drivers/usb/README.md#direct-desktop-preview-on-windows) selects a fixed format at startup. These tests used the shared extension code from a separate launcher. Normal dashboard support for direct USB, automatic gadget startup and long-duration recovery remain open.

The Go host race suite, Linux and Windows x64 vet, Windows x64 test compilation, Windows x64 and ARM64 builds, 16 USB fixtures and the ARM gadget build passed. Tests cover delayed acknowledgements, repainting unchanged pixels on a color mode switch, changes below RGB332 precision and USB reads across payload boundaries.

# Development validation — 2026-12-20

The private ONE v6 bootloader change and the application test slot are separate from published packages. The owner confirmed two silent resets on 5.5003. The full flash readback matched the simulation, including the installed logo. See [physical mute test](BOOT-CHAIN.md#physical-mute-test) for the limits of the result.

The ARM build and native device core tests passed. The deployer verified the `v0.1.21.7-power-test` application on the ONE v6, retained `v0.1.21.7-menu-test` as the previous slot, and the hub link returned. Settings matched the pre-deployment copy. See the [shutdown test](BOOT-CHAIN.md#one-v6-shutdown-test).

The experimental USB host now handles canceled operations while queued and drains buffered data after remote close. The gadget watchdog also covers blocked and failed output. The Go race suite and vet passed, as did 16 USB fixtures and cross-compilation of the Windows x64 tests and ARM gadget. These local checks do not revalidate the physical WinUSB path or establish real-time media performance. See [USB transport](../drivers/usb/PROTOCOL.md).

## Extended display over raw USB

On 2026-12-20 Windows 11 x64 build 22621 built the FractureOS IddCx driver with WDK 26100. A temporary locally trusted test package started with Secure Boot enabled. In the signed-in console, [TestExtendedDisplayUSB](../host/extended_display_usb_windows_test.go) created a secondary 640×480 desktop and verified every pixel of three 320×240 driver frames before encoding them as RGB332. The local check passed. The Windows client then ran against the physical ONE v6 in two configurations.

| Connection | Red | Green | Blue |
| --- | ---: | ---: | ---: |
| Windows through the Linux lab bridge | 381 ms | 532 ms | 524 ms |
| Direct Windows WinUSB | 480 ms | 932 ms | 897 ms |

Times cover encoding, sending a full frame and receiving the app's presentation acknowledgement. They exclude Windows capture time. The first direct attempt expired during the cable move. The retry enumerated with WinUSB and passed with driver sequences 178, 410 and 513. The owner saw red during the short direct run. The test now holds each color for three seconds instead of one to make visual checks easier.

A separate Linux raw USB replay held each color for three seconds. A temporary read-only framebuffer check counted all 76,800 pixels matching red, green and blue for 16, 15 and 15 samples respectively. The owner saw all three. This replay used generated frames. The Windows trials used the actual display adapter. These checks do not establish sustained desktop performance, dashboard operation, or third-party display driver compatibility.

The first temporary launcher restored USB Ethernet but lost the device default route. The route was restored and the updated launcher preserved it in the replay with a shortened timer. The active and previous slots, settings bytes and Ethernet modules matched the pre-test state. The temporary Windows adapter, package, trust entries, signing key, task and files from the color tests were removed. Secure Boot remained enabled.

For a separate interactive preview, the installed v0.1.21.7 Windows dashboard started **Share screen → Extend desktop** through the normal Linux hub with recording off. Windows enumerated the TomTom ONE v6 at 640×480 immediately to the right of the primary display. The physical TomTom reported an active stream. The preview used a fresh temporary driver installation. The test key and trust entries were removed and adapter cleanup scheduled. App movement, sustained performance and recovery still need observation.

A later interactive trial used a temporary Windows client to send the FractureOS virtual desktop directly to the ONE v6 over WinUSB. The first attempt lost the USB read pipe during startup and the TomTom returned to Ethernet. The next attempt added a connection delay, startup heartbeats and extra gadget retries. It observed a 640×480 secondary monitor, a healthy WinUSB device and 107 acknowledged changed frames over roughly one minute using RGB332 tiles. The cause of the first failure remains unknown. This trial used a separate preview window, bypassing the installed dashboard and Linux hub. Sustained speed and reconnection remain open.

SignTool verified both the x64 SYS and INF in [VB-CABLE Pack 46](https://vb-audio.com/Cable/) under kernel policy against a Microsoft Windows Hardware Compatibility Publisher catalog. The cable was not installed. FractureAudio still needs an accepted signature and live playback validation.

### Screen transfer timing

The owner reported lag and freezes during direct extension. One early preview attempt lost its receiver, and a subsequent reset timed out even though Windows still enumerated the USB device. Returning the cable to Linux restored the Ethernet route and the settings matched. The temporary log recorded a local screen service connection reset. Its cause is unresolved.

A fresh Windows x64 direct preview alternated two submission sizes for eight full RGB332 frames of 77,406 bytes each. Elapsed times include encoding, sending and waiting for the device presentation reply. They exclude desktop capture. Each pair of values below is from consecutive frames, with packet writes first.

| Full frame pair | 64-byte writes | Up to 2,048 bytes per write |
| --- | ---: | ---: |
| 1 | 1,753 ms | 226 ms |
| 2 | 226 ms | 260 ms |
| 3 | 1,174 ms | 232 ms |
| 4 | 322 ms | 180 ms |

The preview continued with larger writes and passed 1,100 changed-frame acknowledgements. One sampled 522-byte update took 1 ms to write and another 3,281 ms for the reply. The helper process priority was subsequently changed from Below Normal to Normal. The result supports further testing of batching, with no guarantee of smooth playback. The temporary client used a test switch for this comparison. The repository implementation limits batching to screen data, and passed targeted race tests, Windows x64 test compilation and vet. That exact build has not been substituted into the running session.

# Development validation — 2026-12-19

Unreleased raw USB follow-up: three concurrent direct Windows WinUSB trials passed silent audio, screen acknowledgements and status, but audio transfer was slower than real time. An initial physical reconnect failed with Code 10 and generic status `0xC0000001`. After a temporary gadget was given a read-only bus-power disconnect monitor, two physical unplug/replug tests recovered status and another simultaneous silent media/status trial passed. Ethernet modules and the device link returned, active/previous slots were preserved, settings matched their pre-test copy, and temporary device and Windows binaries were removed. See [USB protocol evidence](../drivers/usb/PROTOCOL.md). These results do not establish audible quality, long-duration reliability, interrupted-transfer behavior, automatic startup or a release identity. The [community PID request](https://github.com/pidcodes/pidcodes.github.com/pull/1479) is pending.

v0.1.21.7 was published as a prerelease on merge commit `896e9b3`. All eight downloaded public checksum entries passed. The Linux hub was upgraded from v0.1.21.5 to v0.1.21.7; its config hash was unchanged, its service was active, the settings page and read-only config, changelog, integrations, wallpaper and device status endpoints returned HTTP 200, and the TomTom reported v0.1.21.7 with a live link. A private backup of the hub config, certificate, key and unit was retained. Public Windows workflow 50469947988 updated from v0.1.21.5, reopened the unified app and retained connection settings; its later device-tools smoke failed because the assertion expected an older progress message. After correcting the assertion, workflow 50470149898 passed the complete public upgrade and matching device-tools retrieval, reaching the expected loopback connection refusal. The menu visual check, physical failed-slot rollback and power-loss recovery remain open.

The reordered Apps and four-tile Quick settings were built as v0.1.21.7 and activated on the ONE v6 in the `v0.1.21.7-menu-test` slot. The preceding candidate slot was retained, settings matched the pre-update copy byte for byte and the hub link returned. Native core navigation tests, the ARM build and nine preview comparisons passed; the owner's visual and interaction check of the revised menus is pending. Windows workflow 50468450085 passed both installer builds, the redesigned dashboard checks and an upgrade from v0.1.21.5. Candidate archives and all eight checksum entries were also generated and verified locally.

The v0.1.21.7 candidate was deployed to the physical ONE v6 in the separate `v0.1.21.7-beta-test` slot. Transfer, readback and activation passed; the device reported the candidate version, its hub link returned, the previous `v0.1.21.5-lost-reply-624a4c` slot remained selected for recovery, and settings matched a pre-deployment copy byte for byte. This used the command-line deployer; it did not install the new shared boot supervisor or test a failed-slot rollback, power loss or the Windows update button. Windows installer workflow 50467558752 built both installers but failed its connection-settings interaction check; the test used an outdated navigation ID and was corrected for a subsequent run.

The normal ONE v6 Ethernet gadget was exported temporarily from the Linux hub over USB/IP and attached on the Windows PC using its installed client. Windows reported the device attached at full speed; it was then detached, the export and temporary firewall rule removed, and the TomTom responded again on its normal hub connection with the same active and previous slots. This checks virtual attachment and restoration only; it does not validate the experimental raw gadget, Windows application traffic, media, or physical unplug/replug.

The development boot supervisor now attempts the existing guarded previous-slot rollback when the `current` marker is missing or malformed; if the previous marker is unsafe or its executable is unavailable, it falls back to the preserved OpenTom startup. Six temporary-filesystem supervisor tests passed, including missing and malformed markers and an unsafe previous marker; ten deploy staging tests also passed. This change has not been deployed to the TomTom. These fixtures do not simulate FAT power-loss behavior or prove physical rollback.

On the current development tree, Go formatting, vet and host race tests passed; Linux and Windows x64 and ARM64 cross-builds passed; the device build and version consistency check passed. With temporary mtools and Unicorn dependencies, all 59 Python device/boot fixture tests passed, as did 11 USB fixture tests. The preview comparison passed nine cases with zero differing pixels. These are development checks, not a release candidate or evidence of the untested physical, signing, installer and publication gates below.

# Development hardware follow-up — 2026-12-18

The TomTom was observed running the `v0.1.21.5-raw-audio-test` development slot with `v0.1.21.5-raw-mirror-test` as its previous slot. A private Windows x64 test opened the experimental raw USB connection, started the TomTom audio sink, authenticated it and sent 30 generated PCM frames. The test returned success, and the owner confirmed hearing the short tone. The normal USB modules were restored, the audio listener stopped, and temporary test files were removed. This does not validate the unsigned Windows virtual audio driver, sustained audio quality, desktop capture or release-ready USB recovery.

A later temporary raw USB reconnect experiment passed two concurrent status commands before a physical unplug/replug. Its first command attempt after reconnection failed with a closed pipe, and a later attempt passed. The cause is not established. The timed launcher restored Ethernet; the same development slot and application status responded afterward, and temporary device and Windows test files were removed. Automatic application reconnection and safe session reset remain unverified.

A follow-up readiness-check hardware trial failed to establish the initial connection; no reconnect check occurred. The normal device was later attached to Windows using the existing signed USB/IP client and then returned to the Linux hub. A separate USB/IP raw-gadget trial exposed virtual bulk endpoint sizes of 512 bytes and timed out on status commands even after a test-only endpoint adjustment. Original Ethernet and device status returned, pending USB/IP attachment attempts were stopped, and the temporary USB/IP server and firewall rule were removed. USB/IP raw traffic and reconnection are not validated.

An alternative, private Linux libusb bridge with a loopback-bound authenticated SSH tunnel allowed a Windows x64 test to send two raw multiplexer status commands to the physical TomTom while its cable remained on the hub. The bridge has one client and is for testing only; Windows WinUSB and physical replug were not involved. The timed launcher restored Ethernet, the application responded, and temporary test files were removed.

A subsequent bridge test ran status, a full-size synthetic file, 100 silent audio frames and one acknowledged red screen frame concurrently; it passed in 5.97 seconds. After the timed restoration, an independent readback matched the file and settings matched their pre-test backup. Temporary files were removed. This does not establish audible quality, sustained media, desktop capture, direct WinUSB concurrency or reconnect behavior.

A Windows x64 test ran the actual authenticated hub command API against the physical TomTom through the private lab bridge and received status successfully. The original Ethernet modules returned, device status responded, settings matched the pre-test copy and temporary test files were removed. This did not test direct WinUSB, the experimental command-line startup, or physical reconnection.

The portable-image builder now removes a stale previous-slot pointer when it cannot identify a suitable current slot. Eight disposable FAT16 fixture tests passed, including preservation of the source and OpenTom fallback. The generated image has not been booted on hardware.

Release archives now use fresh temporary staging directories so files left in older build folders are not included. A synthetic package fixture covered both operating systems and architectures and preserved the old folders; no actual release package was built by that test.

The deployer now checks the selected previous slot before and after rollback status and requires a stable process distinct from the one it stopped. This avoids treating another slot with the same version as successful recovery. Ten deployment fixture tests passed; a read-only check against the running ONE v6 accepted its current slot and rejected the same process as a restart and a wrong slot. A real failed-slot rollback remains untested.

The deployer now treats a lost reply during slot selection as an attempted activation and tries recovery; if the device remains unreachable, it records recovery as unconfirmed and preserves the original failure. A simulated disconnect test covers this case; power-loss and real-device interruption recovery remain unverified.

A later run with device-side stream-close diagnostics completed two media workloads. Audio sent 500 silent frames in 11.8 and 11.086 seconds, with maximum observed gaps of 91 and 378 ms; 100 screen acknowledgements took 15.011 and 15.028 seconds. A third attempt failed during audio connection with EOF, close to the timed gadget shutdown, so its cause is uncertain. The log recorded a local audio-service close but did not identify whether it was expected cleanup or the failure. Normal USB modules and status returned, settings matched and temporary files were removed. These results do not establish real-time quality or resolve the earlier intermittent failures.

A temporary diagnostic application reproduced audio closure as a 500 ms socket read timeout (`EAGAIN`) while waiting for header sequence 12. The raw-only timeout was increased to two seconds in development source; ordinary network mode remains at 500 ms. A socket-delay fixture passed and the ARM application built. An independently instrumented device build with the same timeout completed three lab-bridge media trials: each sent 500 silent audio frames, 100 acknowledged screen frames and ten status requests. Audio send durations were 10.799, 10.674 and 10.776 seconds, with maximum gaps 47, 28 and 54 ms; screen delivery took 14.767, 13.846 and 14.173 seconds. The prior app slot and rollback pointer were restored, normal USB returned, and settings matched. This does not establish audible quality, long-duration stability or direct Windows WinUSB behavior.

A follow-up lab-bridge trial using smaller 512-byte host chunks still failed at audio frame 49 while the USB session remained open. The maximum preceding send gap was 34 ms; the duration of the failing write was not measured. The unproven chunk-size change was reverted, and the local USB regression suite passed afterward. Original USB modules and device status returned, settings matched and temporary files were removed. Optional test-only stream-close diagnostics were added and cross-compiled for ARM; they were not present in that hardware run.

Three Windows-to-ONE v6 sustained media trials over the private bridge produced two early stream failures (audio closed pipe and an unlocalized EOF with no USB-session error), followed by one completed run of 500 silent PCM frames, 100 acknowledged screen frames and 10 status requests in 17.145 seconds. The intended sleeps alone total approximately ten seconds per media stream, so this does not establish real-time delivery or audio quality. Normal USB modules and status returned after each trial, settings matched, and test files were removed. Direct WinUSB and physical cable behavior were not tested.

A subsequent direct WinUSB media attempt used the separately staged raw-audio timeout test slot. Windows reported the temporary USB device in an error state and the readiness check timed out; no media was sent. The timed gadget expired during the attempt, so the cause is not established. The original USB modules, prior app slot and rollback pointer returned, settings matched and test files were removed.

On 2026-12-19, a private physical Windows 11 x64 WinUSB test started the experimental hub, read TomTom status, then the owner unplugged and reconnected the cable to the same Windows PC. The hub created a fresh reset session and status succeeded again. An earlier attempt after an interruption failed Windows enumeration with Code 10 before the timed gadget restored; its timing overlapped expiry, so its cause is uncertain. The successful run logged an attempted background wallpaper synchronization rejected because the temporary gadget did not expose the file port. Ethernet and status returned, settings matched, and temporary device and Windows files were removed. This is one successful replug, not proof of repeated recovery, simultaneous media, interrupted actions, production installation, or a release USB identity.

A Windows hub test deliberately closed its private lab-bridge transport, established a new reset session through a restarted bridge and successfully queried the physical TomTom again. Normal Ethernet modules and status returned afterward, settings matched, and test files were removed. This is a simulated bridge disconnect, not a physical replug, direct WinUSB test or interrupted user operation.

The experimental USB reset handshake passed a separate physical lab-bridge test: an old file-service stream remained open, reset completed, and a new status stream reused its ID. A later hub reboot interrupted collection of the pre-test settings snapshot. The timed gadget test restored the original Ethernet modules, the application responded afterward, and the remaining temporary device stage was removed. Direct WinUSB reconnection, incomplete-frame recovery and blocked-worker behavior remain untested.

# Development hardware follow-up — 2026-12-13

The development app was deployed and activated in a separate test slot on the owner's ONE v6, reporting version 0.1.21.5. A second test used the native Windows x64 update client to request an update from a temporary authenticated Linux hub on the owner's network. The hub ran the development deployer against an isolated package that selected `v0.1.21.5-hub-e2e`; transfer, progress, verification and activation passed in 165 seconds. That slot responded to status, its recorded predecessor was `v0.1.21.5-beta-test`, and a settings readback matched the pre-test backup. Later, the raw mirror receiver was installed in `v0.1.21.5-raw-mirror-test`, with `v0.1.21.5-hub-e2e` recorded as previous and settings independently matched before and after. The original `v0.1.21.2` slot also remains. The shared supervisor changes have not been installed, so a real rollback with the new supervisor and interrupted power remain untested.

The temporary raw USB prototype bound the Windows 11 inbox WinUSB driver and passed 70 repeated echo checks across seven payload sizes. Later physical tests used the Go and C multiplexers to read TomTom status over two concurrent Telnet streams; the second used the app's shared command handler through a test-only connection adapter without real deadline support. Automatic cleanup in the first stream test left GadgetFS mounted and the patched controller loaded; a separate cleanup restored the original controller and Ethernet. The second test's temporary launcher retried unmount and automatically restored the original controller and Ethernet. The device responded after both tests and temporary files were removed. The Windows device database may retain ordinary records for the private test IDs. Application integration, audio, video, file transfers, reconnect, throughput and a release USB identity remain open; see the [USB test record](../drivers/usb/README.md#echo-prototype).

A subsequent private raw USB test transferred a synthetic 4,608-byte file from Windows to a test-only TomTom `/tmp` path through the new Go sender, C multiplexer and C receiver. The sender verified a readback before commit, and an independent Ethernet readback matched after the automatic restoration of the original USB modules. Temporary files were removed. This does not validate a full wallpaper transfer on hardware, interrupted hardware transfers, or application integration. [Transfer protocol and remaining limits](../drivers/usb/PROTOCOL.md#experimental-file-transfers).

On 2026-12-19 the Windows x64 update client used a temporary Linux hub to install an isolated `v0.1.21.5-lost-reply-624a4c` slot on the ONE v6. The hub deliberately closed the accepted start response; the client recovered the job status without resending start and the update passed in 168.71 seconds. The new slot responded, its previous pointer named `v0.1.21.5-raw-audio-test`, and settings matched their pre-test copy. The temporary hub and Windows test executable were removed. This does not test loss of power, device USB interruption, hub restart or rollback.

The development update client supplies a random job ID so it can query the original job if the start reply is lost. The current hub recognizes repeated requests for the same ID without restarting that job; legacy hubs may not support recovering a lost reply. Simulated lost replies and duplicate IDs passed Linux and Windows x64 tests; hub restart persistence and device-side interruption remain unverified.

The update client now retries a failed read-only progress query up to three times, without resending the update-start request. A failed start or lost progress is reported as an uncertain outcome. Simulated request failures, cancellation and successful status reconnection passed on Linux and Windows x64; a real network interruption during a device update has not been tested.

The development Windows dashboard has an **Update TomTom** action for the device package matching the Windows app, with transfer and verification progress. Its layout and cancelable confirmation were inspected under Wine with an offline configuration; the progress parser also passed its focused test on the owner's Windows 11 x64 machine. The standalone transfer tool selected the active local interface and passed a physical TomTom upload/readback. The native Windows client exercised the new hub API in the test above, but the dashboard button itself was not used to start that deployment. Interrupted activation and power-loss recovery have not been tested.

# Development device-update staging — 2026-12-12

The development deployer copies a new release into a unique temporary directory on the device, reads each copied file back and checks SHA-256, then renames the verified directory into place. An existing slot is compared rather than overwritten. Host tests exercised interruptions, corruption, retry, an existing mismatch and a filename containing shell punctuation.

The development boot supervisor can return to a previously verified running slot after three short crashes or a missing executable. It falls back to OpenTom when there is no usable previous slot. Tests use temporary fake slots. A physical ONE v6 also ran the same supervisor and staging logic under an isolated `/tmp` root, with fake releases. It verified three crashes, fallback, preserved settings and the staging retry. The installed slot remained v0.1.21.2 and continued to respond.

On 2026-12-18, a local fake-slot regression exposed and verified a fix for an updater selecting a different slot while the previous process exits: failures from the old slot no longer trigger rollback at that point. Failure counts also reset when the selected slot changes. The revised supervisor also passed the isolated fake-slot rollback and staging test on the ONE v6; its active `v0.1.21.5-raw-audio-test` slot remained unchanged. This does not serialize all concurrent pointer changes or establish power-loss safety; the revised supervisor has not been installed, and a real-slot rollback remains untested.

The new supervisor was not installed. A previously running supervisor continues using its old shell code until restarted. The deployment health check now requires a stable process ID before and after the status query and rejects the previous process ID after a restart. It was checked read-only against the running device. Device-side health monitoring during uninterrupted runtime, user-facing update controls, signed manifests, power-loss recovery on FAT, and a physical update and rollback remain open. An application status response proves the previous slot responded at the moment of inspection. It does not prove long-term health.

# Windows dashboard and extended display development — 2026-12-12

Initial local checks. The Windows app cross-built for x64 and ARM64 with Go 1.27.2, and Windows x64 Go vet passed. Use `-mod=readonly` with Go commands here because `vendor/` holds the archived TomTom kernel. The Linux host suite passed, including a C++ fixture that scales a 640×480 desktop through the driver frame code. The Go reader converted the resulting 320×240 frame into a single changed RGB565 tile accepted by the mirror parser.

The x64 app ran under Wine 9 with a MinGW-built renderer DLL. The first run obtained TomTom v0.1.21.2 status through Linux networking and may have performed normal background clock synchronization. Later checks used an offline loopback configuration. The [clock](images/windows-dev-clock.png), [Settings](images/windows-dev-personalise.png) and [Desk mode](images/windows-dev-profile.png) screenshots are local samples from the running app. Checked the fixed preview while scrolling, theme and face changes, smaller window layout, advanced fields, audio selection page and unavailable driver state. Six focused Windows test cases passed under Wine. No appearance settings were applied to hardware.

`sh tests/preview_drift.sh` passed eight home cases and a Settings sample against native builds of the device drawing code with zero differing pixels. The Settings sample covers the root menu with Display highlighted and no wallpaper. Other menus, user overrides, wallpaper blur, physical backlight intensity and Windows DPI behavior require separate checks. The [driver notes](WINDOWS-DRIVERS.md) describe the later Windows trial and remaining production and device tests. No release was published.

### Apps and USB follow-up

The development companion cross-built again for Windows x64 and ARM64. Windows x64 Go vet and the host suite passed, including app filtering, agenda validation and playback device selection after a change in list order. The Windows installer workflow has additional control checks that still need a Windows run.

On Wine with a loopback-only test hub, the [Apps catalogue](images/windows-dev-apps.png) showed four built-in apps and filtered to the two enabled ones. [Agenda](images/windows-dev-agenda.png) rejected 56 events. Changing the maximum to six retained the existing calendar link and weather settings in the request. Back returned to the filtered list. Checked Music, PC temperature, Refresh outputs and the absent display driver state. This exercise used simulated data and did not test a real calendar, playback device, Windows display driver or a TomTom.

At this earlier point, an offline ARMv4 link check passed for the [GadgetFS probe change](WINDOWS-DRIVERS.md#raw-usb-with-winusb--prototype-investigation); no USB modules had yet been loaded or replaced on hardware. The later physical trials are recorded above.

### Existing virtual display follow-up

The development companion now lists active secondary monitors under **Existing second display**, with a link to the vendor's release page. The user selects a monitor and sharing uses the established display capture path. Windows x64 and ARM64 cross-builds, x64 Go vet, the Linux host suite and the secondary-monitor selection test under Wine passed. No third-party driver was installed or run on Windows and no screen was sent to the physical TomTom.

The x64 driver-only archive from Virtual Display Driver release 26.12.3 matched the release API's SHA-256 digest. Its catalog contains a SignPath Foundation signing certificate. This identifies the certificate in the archive and checks download integrity. Windows signature verification and actual compatibility remain open.

### Native Windows driver trial

On 2026-12-12 the Windows 11 Pro x64 test PC (build 22621, Secure Boot enabled) built both drivers with Visual Studio 2022 and WDK 10.0.26100.6584. Both passed INF verification and catalog generation. The x64 display driver used a temporary local test signature. The [audio driver and its loopback probe](../drivers/audio/README.md) compiled. A separate audio trial followed.

The first two display packages exposed a missing default monitor mode callback and an uninitialized gamma capability. After those fixes PnP reported Started with the companion interface enabled. The [driver guide](WINDOWS-DRIVERS.md) records the build and diagnostic details. The native C++ scaler and EDID assertions passed. Thirteen focused Go tests passed for layout, apps, appearance, audio, frame decoding and timeouts.

An initial PowerShell desktop test timed out before producing results. The subsequent native test ran in the signed-in console session at ordinary user privileges. A fixture displayed changing colours on a new 640×480 secondary desktop. Each run began and ended with one monitor.

| Windows x64 check | Observed result |
| --- | --- |
| Explicit Disable | The probe rejected a second owner and received different 320×240 frames at sequence numbers 22 and 33. It returned zero. |
| Close without Disable | The probe received different frames at 1 and 125. Closing its handle removed the secondary monitor. It returned zero. |
| Go companion | `TestExtendedDisplayOnWindows` passed in 14.51 seconds. It opened the driver, read different RGB565 images, encoded changed tiles and parsed the resulting packet locally. |

Cleanup removed the test adapter, all three test display packages, the temporary tasks, the lab certificate and key, and the Windows lab directory. A separate check found no matching driver packages, tasks or certificate store entries. The original Intel HD Graphics 5500 was still started and Secure Boot was enabled. No reboot was requested.

These sequence numbers do not establish a frame rate. No screen images were saved or sent to a TomTom. Physical reception, lock, sleep and link-loss recovery, ARM64 runtime and production signing remain untested. No release was made.

### Audio driver checks

The 2026-12-12 Windows 11 x64 follow-up exercised the WaveRT playback clock outside the kernel. Its original 32-bit arithmetic failed simulated 30, 600 and 24,000 second gaps. The corrected 64-bit implementation passed ten position checks under GCC and MSVC. A native WDK rebuild completed with zero warnings or errors, including API validation and catalog generation. Both `InfVerif /w` and `InfVerif /h` passed.

Eight Windows audio tests passed. The companion previously retained all 480 input frames after an exact 10 ms, 48 kHz block. The corrected resampler drops consumed frames even at a block boundary. One second of synthetic stereo audio in each of two formats (16-bit PCM and 32-bit float) produced the expected 750 Hz mono samples and fifty 20 ms device packets. Uneven input blocks matched a single contiguous input.

A separate test copy of the driver and its catalog was signed with a temporary local certificate. Windows verified the catalog signature independently of trust. SignTool's kernel policy check rejected the untrusted root. The probe reported no FractureOS audio endpoint (0x80070490), so no live playback or loopback occurred. No driver was installed, no trust or boot settings were changed, and the Windows working directory and test signing key were removed. The local, ignored lab copy contains the public certificate only. [Audio build and runtime checks](../drivers/audio/README.md)

# v0.1.21.5 publication — 2026-12-03

Published as a [prerelease](https://github.com/sepisotoni/FractureOS-v3/releases/tag/v0.1.21.5) from merge commit `cf7e3f9`. All eight manifest entries verified after redownloading the public assets. [Windows workflow 47012970904](https://github.com/sepisotoni/FractureOS-v3/actions/runs/47012970904) passed the public v0.1.21.4-to-v0.1.21.5 in-app update. The Linux installer activated v0.1.21.5 and preserved the hub config byte for byte. The dashboard and its configuration, changelog, integrations, wallpaper and device-status routes returned HTTP 200. The TomTom remained on v0.1.21.2, connected and idle.

# v0.1.21.5 candidate performance — 2026-12-03

Before the version bump, a local Go microbenchmark compared v0.1.21.4 with the candidate source on the same Linux host (Core i5-6500, Go 1.27.2, one Go CPU). It alternated two synthetic 320×240 RGB565 frames through the Chrome frame store with Balanced detail, copied the newest frame, then encoded changed tiles. Median times from five trials per format were 0.527 to 0.505 ms/frame for RGB565 and 0.668 to 0.625 ms/frame for RGB332. The store and encoders are unchanged between versions, so the differences are run variation. The benchmark excludes browser capture, HTTP, USB, and display latency. The separate live observation below used the installed v0.1.21.4 hub.

# Development observation — live Chrome share, 2026-12-02

Read-only samples of the installed v0.1.21.4 hub and v0.1.21.2 TomTom were taken every five seconds over 601 seconds while the owner shared video. The hub confirmed device acknowledgements. An episode transition interrupted the first share and the owner re-shared, so these are two sessions rather than a continuous ten-minute soak. The owner said the player advanced episodes; no browser-side capture metrics or visual inspection were available here.

- First observed share: 435.64 seconds between first and last active samples; 1,863 changed frames acknowledged (4.28/s), 9,400 packets and 99,685,534 bytes. The two-second rolling changed-frame rate was zero in 31 of 88 samples; the episode transition and other low-motion intervals are included.
- Second observed share: 140.30 seconds between active samples; 1,187 changed frames acknowledged (8.46/s), 2,482 packets and 79,217,152 bytes. None of its 29 rolling samples was zero. Acknowledged changed frames are not a direct measurement of capture-to-display latency or visual correctness.
- Hub service process: 5.54% of one CPU core averaged across 600.1 seconds; sampled RSS ranged from 11,872 to 15,332 KiB. Repository builds and tests ran concurrently, so this was not an isolated performance benchmark. Windows/Chrome CPU and capture-to-display latency were not measured.
- Raw counter and process samples are retained locally in `artifacts/stream-observation-20261202/`. The experiment did not record video or modify the installed hub/device.

The unreleased development source subsequently added same-document video-element recovery across episode changes, a popup replacement preflight, capture-generation guards, a Windows layout change, paired-hub rediscovery, and receiver-disconnect error reporting. These are not part of the installed v0.1.21.4 build and require interactive Chrome and Windows validation. Full navigation to a new page still ends a video-element share; first-time device pairing remains open.

# v0.1.21.4 published prerelease validation — 2026-12-02

Status: **published as a prerelease; not promoted to stable.** PR #21 merged
as `8fec8e6ea527b90a0f44615061c55e727ce353e2`.

- Passed: `python3 tools/release.py check`, `gofmt -l host` (no output),
  `go vet ./host`, `go test -race ./host`,
  `go test ./host -run 'Version|Update'`, four Linux/Windows amd64/arm64
  builds, `sh tools/build-device.sh`, JavaScript syntax/manifest checks, and
  all 14 Node tests in `tests/*.test.mjs`.
- Passed: Windows installer workflow
  [46800256322](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46800256322)
  built amd64/arm64 apps, renderer DLLs and Inno installers, and passed the
  forwarding/dashboard and installer/update-helper/uninstall checks on retry.
  Its first attempt failed because the temporary test window was not listed;
  the successful rerun passed the full job.
- Passed: `tools/package-release.py` produced both Windows setup exes and ZIPs,
  both Linux tarballs, the Chrome extension ZIP, `build-info.json`, and
  `SHA256SUMS`. All eight manifest entries passed locally and after downloading
  all public assets. The exact setup exe hashes also passed the Windows
  workflow artifact manifest.
- Passed: public updater workflow
  [46801210555](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46801210555)
  installed the v0.1.21.3 setup, used its Update button to install v0.1.21.4,
  reopened the app, preserved the configured connection fields, and verified
  retrieval of the matching device-tools ZIP. The automated fixture does not
  cover every real-user preference (face, hour-only, timeout, integrations).
- Passed after the owner confirmed the existing stream was idle and authorized
  takeover testing: the published Linux v0.1.21.4 installer upgraded the
  managed hub and restarted its service. A pre-upgrade backup of the config and
  service unit is under
  `~/.local/share/fracture-v3/backups/pre-v0.1.21.4-hub-upgrade-20261202T153541`.
  The first pre-upgrade status query still reported `mirror_active=true`;
  after the authorized service restart the device was idle before the
  controlled test.
  The host config SHA-256 remained
  `99bf39e48eaa98a664dfa9b275731ca701752d56ce927393809ea8a677ebe346`.
  The device itself was not upgraded and remains v0.1.21.2.
- Passed: the local settings page returned HTTP 200. Its authenticated,
  read-only `/config`, `/changelog`, `/integrations`, `/wallpaper` and
  `/command` status routes all returned HTTP 200 through the updated hub; the
  changelog includes v0.1.21.4. No hub 404 was observed. Browser rendering was
  not confirmed: Chrome DevTools could not attach and the headless Chrome
  attempt timed out. The hub API root 404 is expected and is not the dashboard.
- Passed: a synthetic two-source replacement test ran through two independent
  `fracture chrome --no-open` local backends to the actual TomTom. Initial
  device check after the hub restart showed `mirror_active=false`,
  `link_live=true`. First source: 18 synthetic RGB565 frames submitted, 12
  device acknowledgements, 1,850,724 bytes. Second source preflight saw the
  occupied stream; a normal, unconfirmed start was rejected while the first
  source stayed live. Sending the explicit override stopped the first and
  started the replacement: 25 frames submitted, 11 device acknowledgements,
  1,696,482 bytes. The sample's rolling device FPS was 3.50 and average host
  send loop was 33.33 ms. Stopping the replacement returned
  `mirror_active=false`, `link_live=true`.
- Not tested: actual browser `getDisplayMedia` capture, visual inspection of
  frames on the TomTom, interactive confirmation in Chrome/Windows, measured
  capture-to-display lag, real-video FPS, or a 10+ minute share. Synthetic
  transport acknowledgements are not visual or latency evidence.
- v0.1.21.4 remains a prerelease. Interactive browser/Windows capture,
  visual-quality and real-video latency remain unverified.

# v0.1.21.3 release-candidate validation — 2026-12-02

Status: **local verification, Windows installer workflow and release packaging
passed at that time. The candidate was superseded by v0.1.21.4.**

- Passed: `python3 tools/release.py check` (0.1.21.3 consistent in 16 places
  plus changelog), `gofmt -l host` (no output), `go vet ./host`,
  `go test -race ./host`, and `go test ./host -run 'Version|Update'`.
- Passed: Linux and Windows host cross-builds for amd64 and arm64,
  `sh tools/build-device.sh` (ARMv5 device payload), and the 19 Chrome
  extension/capture-core Node tests. JavaScript syntax checks and
  `git diff --check` also pass.
- Passed: [Windows installer workflow 46785705976](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46785705976)
  built amd64/arm64 installers and renderer DLLs, exercised the installer,
  dashboards, settings retention, update helper and uninstaller. The two
  setup artifact checksums passed. `tools/package-release.py` generated the
  four platform packages, both setup executables, extension ZIP and
  `build-info.json`; all eight entries in `build/release/SHA256SUMS` passed.
- Pending after publication: the public previous-app **Update FractureOS**
  workflow, re-download and verification of public setup hashes, and the Linux
  hub update/dashboard check. These cannot be completed before the candidate
  tag and assets are published.
- Not tested: interactive Chrome capture, screen/window picker behavior in
  Chrome, subtitle visibility, protected-video behavior, cursor display,
  capture-to-TomTom latency, or extension reload lifecycle. The available
  Chrome DevTools page is GitHub login, not an interactive browser session.
  The `Extension context invalidated` message remains expected after extension
  reload/disable; the original report does not establish why the context was
  invalidated.

The candidate includes the corrected desktop-capture picker overload,
video-frame cleanup when its runtime port disconnects, and guards so a
rejected second share attempt cannot tear down an active capture. It also adds
an opt-in whole-tab route for video sharing to include website subtitles and
overlays. Video-element capture remains the default. These fixes have
mock/regression coverage but no live Chrome validation.

# v0.1.21.2 published prerelease follow-up — 2026-12-02

Status: **published as a prerelease**, not promoted to stable. PR #19 merged as
`e3d640549f3890e423768b3ba1064e1ae3675d91`.

- The final-source Windows installer workflow
  [46768977753](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46768977753)
  passed. The public v0.1.21.1-to-v0.1.21.2 Windows updater workflow
  [46770038026](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46770038026)
  passed and checked settings retention. All eight public `SHA256SUMS` entries,
  including `build-info.json`, matched the downloaded release assets.
- The Linux hub was upgraded using the public checksum-verifying installer.
  `fracture version` reports 0.1.21.2, `fracture-v3.service` is active, the
  settings UI routes returned HTTP 200, the hub configuration hash is
  unchanged, and the authenticated status route reported `link_live=true`.
- The public v0.1.21.2 device build was installed in TomTom slot
  `v0.1.21.2`. The deployment report confirmed version 0.1.21.2 and saved the
  original startup at `/mnt/sdcard/fracture-v3/stock-start.sh`; the host-side
  rollback evidence is under
  `~/.local/share/fracture-v3/backups/20261201T233229Z-c13f59`. The settings
  file SHA-256 after deployment is
  `7c73078a84cb839a8734aad39a4e32033ab95e85a8b8943d3aac09f904461736`,
  identical to the pre-deployment value. A later hub status read reported
  `link_live=true` and `mirror_active=true`. This session did not start or stop
  that share; it is not controlled video-stream evidence.
- The requested read-only post-release reviews completed. The extension
  lifecycle reviewer found no additional significant issue in the source it
  inspected and noted that interactive browser validation was not performed.
  The compact-stream reviewer identified a medium-severity issue:
  `host/mirror.go` turns sink write failure and acknowledgement-reader EOF into
  `nil` returns in the relay path. A dropped TomTom connection can therefore
  appear to end the HTTP mirror stream successfully. This was a static review
  finding, not a live disconnect reproduction, and is not fixed in v0.1.21.2.
  Track the fix in `TASKS.md`.
- **Still unverified:** interactive unpacked-extension loading and pairing,
  actual video/tab/screen capture, visible subtitle rendering, cursor display,
  Windows streaming, PC CPU use, compact-mode send-loop timing, controlled
  capture-to-display lag, and a 10-minute compact-mode soak. The connected
  Chrome page exposed only GitHub login, and an active mirror session was
  present during the final device status check; no share was interrupted to
  force a test.

After the user reported the screen/window picker exception, the call was traced
to passing a numeric tab ID where `desktopCapture.chooseDesktopMedia` expects
an optional `tabs.Tab` or the callback overload. The unreleased feature branch
now uses the callback overload, appropriate for its extension-origin offscreen
consumer. It also rejects pending video-frame sends on port disconnect and
avoids posting a second error to a closed port. The `Extension context
invalidated` message remains expected if an unpacked extension is reloaded or
disabled while a capture is active; old contexts cannot recover after unload.
The fixes pass mocked API/port tests but have not been exercised in Chrome.

An unreleased optional-subtitles follow-up is being developed on
`feature/optional-video-captions`. It preserves video-element capture as the
default and uses the existing whole-tab capture pipeline only when enabled.
Six background-routing tests, three video-port tests and the eight existing
capture-core tests pass (17/17); JavaScript syntax checks and `git diff --check`
pass. This does not prove Chrome API behavior or that a site's rendered
subtitles appear on the TomTom, and it is not part of v0.1.21.2.

The candidate test details below preserve the pre-publication test state.

# v0.1.21.2 release-candidate validation — 2026-12-02

Status: **implementation and physical protocol test complete; release not yet
published.** This record applies only to `release/v0.1.21.2`.

- Passed: `python3 tools/release.py check` (16 version sites plus changelog),
  `gofmt -l host` (no output), `go vet ./host`, `go test -race ./host`,
  updater/version tests, Linux and Windows amd64/arm64 cross-builds,
  `sh tools/build-device.sh` (ARMv5), native `tests/core_test.c` (passed; host
  compile reports existing `warn_unused_result` and format-truncation warnings),
  extension JavaScript
  syntax, `capture-core.test.mjs` (8/8), and `git diff --check`.
- Host tests cover RGB332 tile encoding, valid/invalid Chrome format requests,
  compact-capability negotiation, and RGB565 fallback. The native C core test
  decodes an FRM2 frame and checks RGB332-to-RGB565 expansion. The physical
  legacy-device test caught a real compatibility issue: the old device returns
  `ERR invalid command` as an error rather than a reply string. The candidate
  now recognizes that unsupported-command response and retries RGB565; the
  v0.1.20.1 TomTom then acknowledged a full-color frame.
- For the compact path, a branch-built v0.1.21.2 hub and ARMv5 app ran in
  suffixed slot `v0.1.21.2-rgb332-test`. At a 15 FPS synthetic full-screen
  change interval, each mode ran for 20.05 seconds: RGB565 delivered 106
  device-acknowledged frames at 5.29 FPS and 16,345,836 bytes total
  (154,206 bytes/frame); RGB332 delivered 164 frames at 8.18 FPS and
  12,694,584 bytes total (77,406 bytes/frame). This is a 55% full-interval FPS
  increase and approximately half the per-frame payload, but still below the
  15 FPS target. The test image was a full-screen changing solid color, not
  real video.
- The test slot was removed from the active path and the device returned to
  `v0.1.20.1`; `link_live=true`, `mirror_active=false`, and the settings
  SHA-256 remained
  `7c73078a84cb839a8734aad39a4e32033ab95e85a8b8943d3aac09f904461736`.
  The installed v0.1.21.1 Linux hub was restarted and verified active after
  stopping the branch-built v0.1.21.2 test hub.
- **Not tested:** interactive unpacked-extension loading/capture (the available
  browser exposed only a GitHub login page), real video quality, Windows
  capture, cursor visibility, audio, PC CPU use, a compact-mode "Send loop to
  hub" timing, capture-to-display latency, and a 10-minute soak of the new
  compact mode. The earlier 10m56.5s
  synthetic soak in this document's Chrome prototype history predates FRM2 and
  does not establish compact-mode stability.
- **Passed after the initial candidate tests:** final-source Windows installer
  workflow [46768977753](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46768977753)
  built both setup executables and renderer DLLs, passed Windows capture,
  dashboard, renderer, installer, update-helper and uninstall checks, and
  uploaded the artifacts. The downloaded installers matched the CI hashes.
  `python3 tools/package-release.py` generated the six platform packages plus
  the extension ZIP; all eight `SHA256SUMS` entries, including
  `build-info.json`, passed `sha256sum -c`.
- At the time this candidate record was written, PR/merge, tag/publication,
  public update from v0.1.21.1, and the Linux hub upgrade had not yet run. See
  the published-prerelease follow-up above for their results.

# v0.1.21.1 published prerelease validation — 2026-12-01

Status: **published as a prerelease** on merge commit
`5c0789f09306910da463d74948a5adfc5b67a062`; not promoted to stable.

- Passed locally: `python3 tools/release.py check` (16 version sites plus
  changelog), `gofmt -l host` (no output), `go vet ./host`,
  `go test -race ./host`, and `go test ./host -run 'Version|Update'`.
- CGO-disabled host builds passed for Windows amd64/arm64 and Linux
  amd64/arm64. `sh tools/build-device.sh` passed; the generated ARMv5 device
  binary SHA-256 is
  `f88c6770b0c45f62edc5bf88098e77f50bcd430a9c05d44a5a71e19661bbd56d`.
- Chrome capture-core tests passed 8/8. JavaScript syntax, manifest version
  and icon files, and `git diff --check` passed.
- Pairing endpoint tests cover short-code formatting/normalization, successful
  single-use redemption, expiry, five-attempt lockout, origin restrictions,
  and revocation. A test failure caught and fixed the generator hashing a
  formatted code while redemption normalized it.
- Windows installer workflow
  [46751417249](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46751417249)
  passed: it built both installers and renderer DLLs, installed v0.1.21 then
  upgraded it to the candidate, exercised the native dashboard, pairing-code
  generation/revocation, settings retention, update helper, and uninstall.
  Windows CI idle dashboard working sets were 55,504,896 bytes (v0.1.21) and
  55,193,600 bytes (candidate); this is not a streaming CPU or memory
  measurement. The first two acceptance attempts exposed test-fixture issues:
  the test reused the extension's fixed 47832 port, then tried to read a
  cross-process edit control with `GetWindowText`. The fixture now uses 47833
  and reads the control with `WM_GETTEXT`; the successful run covers both.
- Interactive Chrome pairing/capture could not be completed. Isolated Chrome
  158 did not load the unpacked extension page (`ERR_FILE_NOT_FOUND`), and a
  pre-existing Python listener occupied `127.0.0.1:47832`; it was left
  untouched. The Windows CI check validates app-side code generation and
  revocation, not browser redemption or streaming. No current-candidate
  tab/video/screen capture was measured.
- Published
  [v0.1.21.1](https://github.com/sepisotoni/FractureOS-v3/releases/tag/v0.1.21.1)
  with all nine assets. Downloaded the public release; all seven package files
  listed in `SHA256SUMS`, including both setup EXEs and the extension ZIP,
  passed `sha256sum -c`.
- The public v0.1.21 Windows Update app upgraded to v0.1.21.1, reopened the
  unified dashboard/tray, and preserved connection settings in
  [workflow run 46752807744](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46752807744).
- Updated the Linux hub from v0.1.21 using the public checksum-verifying
  installer. The v0.1.21.1 user service is active, the settings page returned
  HTTP 200, and the authenticated status reported `link_live=true` and
  `mirror_active=false`. The saved hub/device addresses, certificate
  fingerprint, and enabled integrations were preserved. The TomTom remains
  on v0.1.20.1; no device payload was deployed.
- Current-candidate FPS, send-loop duration, capture-to-display lag and PC CPU
  use are **not measured**. Earlier v0.1.20.4 synthetic-stream figures
  (about 10 FPS, 33.339 ms average send loop, 10.867 ms average host frame
  age) are historical and are not measurements of this candidate or
  capture-to-display latency. The earlier Chrome 156 mock result (746 frames,
  11.6 FPS over one 10-second interval) also predates these UI/pairing changes.
- The candidate-specific dashboard checklist is in
  [`E2E-CHECKLIST.md`](E2E-CHECKLIST.md); remaining browser/runtime risks and
  actionable failure modes are in
  [`CHROME-EXTENSION-PLAN.md`](CHROME-EXTENSION-PLAN.md).

# v0.1.21 release-candidate checks — 2026-12-01

Status: **published as a prerelease**, installed on the Linux hub, not deployed
to the TomTom. The release is based on `origin/main` at `v0.1.20.4` and merges
`feature/chrome-forwarding`, including commit `e147b71`.

- `python3 tools/release.py check`, `gofmt -l host`, `go vet ./host`,
  `go test -race -count=1 ./host`, and `go test ./host -run 'Version|Update'`
  passed.
- CGO-disabled host builds passed for Windows amd64/arm64 and Linux amd64/arm64.
- `sh tools/build-device.sh` passed.
- Chrome capture tests passed 8/8; JavaScript syntax, manifest JSON,
  `tools/package-release.py` syntax, extension-archive layout, and
  `git diff --check` passed.
- Cross-built the v0.1.21 Windows host executables with workflow-pinned Go
  1.27.3 and embedded version resources. Reused renderer DLLs from the
  published v0.1.20.4 Windows ZIPs after verifying their checksums and
  confirming `device/src/preview.c` is unchanged since that tag.
- Both v0.1.21 setup EXEs compiled locally from `install/fracture.iss` with
  Inno Setup 6.7.4 under Wine. The required Windows installer workflow then
  passed at
  [run 46736077491](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46736077491),
  compiling both installers and renderer DLLs and exercising installer,
  dashboard, update-helper, settings-retention, and uninstall behavior. The
  workflow used v0.1.19 as its previous-installer baseline, not v0.1.20.4.
  Workflow-built installers and renderer DLLs were used to regenerate the
  release package with Go 1.27.3; all four packaged host binaries report
  Go 1.27.3 and all seven `SHA256SUMS` entries passed. The Windows CI
  dashboard working set was 55,152,640 bytes for v0.1.19 and 54,935,552 bytes
  for the candidate; this is not a screen-capture resource measurement.
- PR #15 merged as `7f1bbc3`; the prerelease tag and GitHub release point to
  that merge commit. The published-upgrade workflow, Linux hub update and
  public asset checksums are recorded below. No device payload was deployed.
  GitHub operations used the active `gh` CLI session; no token was printed,
  stored in the repository, or committed. `innoextract` 1.9 cannot inspect
  this compiler's loader revision, so that local inspection failure is not
  evidence of an installer failure.
- Real Chrome-to-device cursor rendering and PC CPU use remain unmeasured.
  Windows cursor code has cross-build coverage only; the static-tab resend path
  has unit coverage, not an interactive browser check.
- An isolated Chrome 158 attempt showed that Developer mode is managed by the
  administrator; the unpacked extension options page returned
  `ERR_BLOCKED_BY_CLIENT`. No live capture or CPU measurement was obtained.

# v0.1.21 published prerelease validation — 2026-12-01

- Published [v0.1.21 as a prerelease](https://github.com/sepisotoni/FractureOS-v3/releases/tag/v0.1.21)
  on merge commit `7f1bbc3a0cfe8c49e9cd7855f44fd67af4c06a58`. Downloaded all
  nine assets from GitHub; all seven package files listed in the public
  `SHA256SUMS` passed `sha256sum -c`. The uploaded amd64 and arm64 setup
  installers and renderer DLLs came from successful Windows workflow
  [46736077491](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46736077491).
- The public v0.1.20.4 Windows Update app upgraded to v0.1.21, reopened the
  unified app, and preserved its hub/device connection settings. The workflow
  also verified and extracted the matching portable ZIP and invoked the device
  deployment script, stopping at its expected loopback USB connection refusal
  on the hosted runner:
  [run 46738423519](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46738423519).
- The Linux hub was updated from the public checksum-verifying v0.1.21
  installer. `fracture version` reports 0.1.21; the user service is active;
  the settings page and favicon returned HTTP 200; and `fracture status`
  reported `link_live=true`. The existing hub configuration was unchanged.
  The connected TomTom still reports v0.1.20.1. No device payload was
  deployed. At the latest status check, `mirror_active=true`; this session did
  not start a forwarding share and left that state undisturbed.
- Windows CI measured dashboard working set at 55,152,640 bytes for v0.1.19
  and 54,935,552 bytes for v0.1.21, a 217,088-byte (212 KiB) reduction for the
  dashboard process. This does not measure CPU, screen capture, or active
  forwarding resource use.
- Browser automation could not connect to the interactive Chrome session, and
  a prior isolated Chrome 158 attempt was blocked by managed browser policy.
  Real tab/video/screen capture, cursor visibility on the TomTom, audio
  behavior, crop/Fit/Fill, 10+ minute live capture lag, and PC CPU/resource use
  therefore remain **NOT TESTED**. Keep the release prerelease until the
  hardware/browser acceptance gates are completed.

# v0.1.20.4 prerelease validation — 2026-12-01

- Published tag `v0.1.20.4` contains only the bounded mirror-upload send queue fix and release metadata; the Chrome extension remains isolated on its feature branch.
- Local checks passed: release version consistency, `gofmt -l host` (no output), `go vet ./host`, `go test -race ./host`, updater tests, Linux/Windows amd64/arm64 builds, and `sh tools/build-device.sh`. `TestMirrorUploadQueueIsBounded` passed: the non-reading peer accepted 4,140 KB with the default dialer and 268 KB with the capped dialer.
- Windows installer, native dashboard/capture checks, shared renderer builds, Inno Setup amd64/arm64 compilation, and installer upgrade/uninstall tests passed in [run 46686843044](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46686843044). Both setup checksums in the artifact passed. `tools/package-release.py` produced all four platform archives plus both setup executables; all six entries passed `sha256sum -c build/release/SHA256SUMS`.
- A separate 656.5-second synthetic Chrome-prototype stream on the same host send path reached the physical TomTom at about 10 FPS without a rising send-loop/frame-age trend. This was not a v0.1.20.4 release-binary test or a native Windows video capture test; its 33.339 ms average send loop and 10.867 ms average host frame age are not capture-to-display latency.
- Live Windows screen capture to the physical TomTom and capture-to-display latency remain **NOT TESTABLE** without an interactive Windows capture session. No device payload was deployed for this prerelease.
- After publication, all six public package assets passed `sha256sum -c SHA256SUMS`. The previous v0.1.20.3 Windows app updated to v0.1.20.4 and preserved pairing settings in [run 46688212548](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46688212548); the workflow also verified and invoked the matching portable device tools.
- The Linux host was installed from the public v0.1.20.4 package. Its service is active; the local settings page and authenticated status request returned HTTP 200 with `link_live=true`. The TomTom remains on v0.1.20.1 with `mirror_active=false`; no device payload was installed. v0.1.20.4 remains a prerelease until live Windows-to-device capture and latency can be checked.

# v0.1.20.3 stable release validation — 2026-12-01

- The release was promoted from prerelease after verifying the public asset manifest, the previous-version update, and the Linux hub. `sha256sum -c SHA256SUMS` passed for both Linux archives, both Windows ZIPs, and both Windows setup executables.
- Local release checks passed: `python3 tools/release.py check`, `gofmt -l host` (no output), `go vet ./host`, `go test -race ./host`, `go test ./host -run 'Version|Update'`, Linux/Windows amd64/arm64 cross-builds, and `sh tools/build-device.sh`.
- The Windows installer workflow passed at [run 46338030460](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46338030460). The public v0.1.20.2 Update button installed v0.1.20.3, reopened the app and preserved pairing settings at [run 46678134723](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46678134723). The setup-asset workflow also passed at [run 46343542552](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46343542552).
- The Linux host was updated using the published checksum-verifying installer. The v0.1.20.3 service is active; the local settings page returned HTTP 200, and its authenticated status request returned HTTP 200 with `link_live=true`. The connected TomTom remains on v0.1.20.1 with `mirror_active=false`; no device payload was deployed. The hub API root itself returns 404 by design; the settings dashboard is a separate loopback page.
- E2E checklist results relevant to this host/USB change: local settings page and authenticated device-status route **PASS**; Linux hub-to-TomTom status link **PASS**; live Windows capture displayed on the physical TomTom and capture-to-display latency **NOT TESTABLE** in this environment because no interactive Windows capture session was available. The task-board gate remains open; no live Windows latency claim is made.

## v0.1.20.3 development evidence

- A simulated slow receiver confirmed that the relay consumes dependent tile updates while waiting for a display acknowledgement, then reconstructs the latest image without pixel loss. The active TomTom mirroring session was left undisturbed; live Windows-to-device latency remains to be measured.

# v0.1.20.2 screen forwarding release validation

- A temporary hub targeting 30 FPS delivered 120 synthetic frames per scene to the physical TomTom over USB. The device acknowledged every displayed frame. Median steady rates were 6.5 FPS for full-screen changes and 29.5 FPS for four changing tiles. The test restored the earlier device slot and settings. The optional recording now stops at 100 MB per session.
- Go vet, race and updater tests, four host cross-builds, device C checks and Windows installer and capture checks passed. Both public installer checksums matched. The v0.1.20.1 Windows Update button installed the release and preserved connection settings, and the installed Linux settings dashboard loaded. Windows audio playback through a physical or virtual endpoint remains unverified. [Windows build](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46321656799) · [Public upgrade](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46322031431)

# v0.1.20.1 screen forwarding release validation

- The v0.1.20.1 Windows installers and shared renderer built successfully. Go vet, race and updater tests, four host cross-builds, ARMv5 and native C checks passed. Public Windows installer checksums matched. The v0.1.20 Update button installed the prerelease and preserved settings. The Linux hub was updated and the dashboard reached the TomTom. [Windows installer run](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46306275118) · [Public update run](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46306594228)
- The physical TomTom accepted forwarding from its Home screen without a menu action. With 64 synthetic RGB565 frames per scene, it acknowledged every frame. Median steady rates were 6 FPS with every tile changing and 8 FPS when four tiles changed. The USB measurements were saved in `artifacts/v0.1.20.1-forwarding/usb-frame-rate.csv`. The previous device slot and shared preferences were restored after testing.
- Native C checks covered the framebuffer acknowledgement, fragmented packets, disconnect and stopping from Power. Go tests covered remote session startup, confirmed frame statistics and the recorded image and timestamp index. Linux and Windows builds, Go vet and race tests, and all eight shared Home renderer comparisons passed.
- Windows exercised display, region and app-window capture in a live desktop session, and opened the native Forwarding panel. With the saved Keep sharing preference, a native dashboard closed while the tray continued to deliver frames to a simulated TomTom. Stopping the tray session ended the stream. Windows playback on a physical or virtual audio endpoint still needs live validation. [Windows capture and close run](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46305761090)

# v0.1.20 release validation

- The final source passed version consistency, Go formatting, vet and race tests, updater tests, Linux and Windows cross-builds and the ARMv5 build. Both Inno installers and renderer DLLs built on Windows. Native notification and quiet-hours controls, staged update, restart, and uninstall passed. [Windows installer run](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46275371721)
- The physical TomTom kept its shared settings across activation, opened its bundled apps and fetched the wallpaper gallery. Applying a different preset changed the wallpaper hash. The hub-backed settings, persisted face and widget layout, both quiet schedules, cold and cached notification icons, synthetic timed lyrics, and an authenticated synthetic mirror frame passed over USB. The GPS helper started and stopped, and a synthetic RMC fix rendered on the device. An outdoor satellite fix, real Windows toast capture, live Spotify and Windows desktop capture remain to be checked.
- Browser tests covered staged settings, notifications, wallpaper selection and the face studio. The shared C renderer matched the device pixel for pixel in eight cases. The browser Canvas uses browser fonts, so the comparison images differed by 15.07–17.66% of pixels in three fixtures.
- All six public payloads matched `SHA256SUMS`. The v0.1.19 Windows Update button installed v0.1.20 from the public release, relaunched its tray and dashboard and retained settings. The Setup-installed app also verified the portable ZIP by checksum and invoked the device deployment tool. The upgraded Linux hub served the local web dashboard, paired TomTom status, integrations and wallpaper gallery. Pairing and integration settings matched the pre-update configuration. [Published release](https://github.com/sepisotoni/FractureOS-v3/releases/tag/v0.1.20) · [Windows public update and tools run](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46275782357)

# Dashboard and notification development for planned v0.1.20

- Browser tests and headless Chrome verified the Notifications section, app-filter editor focus and collapse, and disabled schedule fields that keep their saved values. The browser test also verified that disabling TomTom quiet hours retains the selected behavior, times and Bedside brightness.
- Go loopback tests verified that a disabled Windows schedule retains its times, a cache hit sends only the notification command, and a miss accepts the text and fills the cache afterward. Native C tests covered cache hit, eviction, cleanup and quiet preferences across settings reload. Eight existing Home preview comparisons remained pixel-identical.
- Linux and Windows amd64/arm64 Go builds and the ARMv5 device build passed. The native Windows UI and live USB notification delivery remain unverified.

# PC mirroring prototype development

- A pinned-TLS loopback test confirmed that capture waits for an authenticated receiver on the Mirror page and stops when that receiver closes. Go tests covered full frames, single-tile changes, heartbeats, and invalid tile indices. The native C check rendered fragmented full and delta packets and released frame buffers on disconnect.
- Linux and Windows amd64/arm64 builds, ARMv5 compilation, Go vet and race tests, and native C and preview checks passed. Windows desktop capture and USB display behavior still need a live session. Device frame rate, bandwidth, latency, and memory usage remain unmeasured.

# Face studio, GPS and hub settings development for planned v0.1.20

- Native tests covered atomic layout saving, reload and active-face checking. Eight Home preview scenarios matched pixel for pixel, including a modified Neon layout with widgets and the GPS placeholder. Browser tests covered lazy loading, keyboard movement and the Windows shortcut. Headless Chrome exercised real pointer dragging, staged JSON import and one Apply command.
- Native tests covered fragmented and invalid GPS sentences, duplicate fixes, cache expiry and exclusion of fix data from the exported Home model. Hub settings tests covered device requests and acknowledgements, independent preference writes, immediate wallpaper restyling and lyrics cleanup when lookup is disabled.
- The Linux host and Windows amd64/arm64 Go builds, x64 preview DLL build, ARMv5 firmware build, and Go vet and race tests passed. The build has not been installed on the TomTom. Satellite acquisition, handheld interaction with the new pages and native Windows runtime checks remain open.

# Preview and appearance development for planned v0.1.20

- Native C checks covered gallery pixels, preview cancellation, unsaved appearance choices, and release of the gallery buffer. All 40 bundled face/theme combinations rendered through the shared C renderer. Six existing home preview comparisons matched the device drawing path pixel for pixel.
- Go vet and race tests, Linux and Windows amd64/arm64 builds, the ARMv5 build, the browser UI suite, and a headless Chrome gallery smoke test passed. Windows window rendering and physical TomTom interaction still require checks.

# Local lyrics and wallpaper test for planned v0.1.20

- The USB TomTom booted `v0.1.19-lyrics-wallpaper` after platform self-test and SHA-256 readback of 27 payloads. The device still reports 0.1.19. Its settings file matched the pre-deployment copy byte for byte and the wallpaper hash matched.
- The Linux hub is running the matching local build through the runtime user service drop-in `90-lyrics-wallpaper-test.conf`. The previous `v0.1.19-notifyfast` device slot and hub override remain available for rollback. The test hub override clears on Linux reboot.
- The TomTom opened Lyrics, received a 12-line timed window and advanced from index 1 to 3 during the live check. Audio alignment and the physical wallpaper picker still need owner checks. Private evidence is in `artifacts/lyrics-wallpaper-live-20261129`.

# v0.1.19 prerelease

- Candidate Windows binaries and renderers were built from commit `83aab08` in [Windows CI 46175218986](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46175218986). Both Inno Setup installers built. The x64 runner downloaded and verified the public v0.1.18.1 installer, then upgraded while the earlier app was running. It opened every new page, saved connection settings, maximized and restored the dashboard, closed and reopened it in the same tray process, verified the staged updater, and uninstalled. The [Weather screenshot](images/windows-weather-v019.png) shows the original problem columns on the new layout.
- Working set on that runner was 22.3 MiB for the previous dashboard process, 51.2 MiB for the combined app with the dashboard open, and 63.9 MiB two seconds after closing the dashboard. These snapshots have different timings and the previous tray was a separate process. They do not establish a memory reduction or a long-term idle value.
- Version consistency, Go formatting, vet, the race suite, updater tests, Linux and Windows amd64/arm64 builds, the ARMv5 device build, C core and face checks, and 24 browser wallpaper UI assertions passed. Six native preview cases matched the device drawing path pixel for pixel. The browser renderer remains approximate (15.1–17.7% differing pixels in the three recorded cases).
- Local checks loaded a previous settings file and confirmed the old brightness, timeout and offset survive switching clock formats. The early notification card rejected artwork intended for a different card and respected mute. An isolated Linux hub served the web dashboard, integrations, and wallpaper routes. Fake-device tests cover transfer, reconnect, restore, agenda, weather, lyrics, and USB hub settings flows.
- The old bundled apps, face assets and deployment scripts remain in the source and release payloads. Device deployment still preserves shared settings and overrides outside release slots. The installed Windows app retrieves the matching portable tools when needed.
- Windows ARM64 execution, primary monitor wallpaper on the owner's PC, real Windows toast latency, live ICS reminders, and physical Windows USB and TomTom appearance still need owner-device checks.

## Live notification experiment after v0.1.19

The Linux package and the TomTom were both running v0.1.18. The host was updated to the published v0.1.19 package before the matching device slot was installed. Payload readback hashes and platform checks passed. The existing profile, face, theme, brightness, offset, menu timeout, and wallpaper were retained.

On USB, the published v0.1.19 text-only webhook acknowledged in 6.883 seconds. Two fresh-artwork cards took 9.667 and 9.847 seconds. Running its five device control commands directly in an open Telnet shell took 5.794 seconds. These are samples of the Linux-to-TomTom path, including the HTTPS response for the webhook samples.

In the local `v0.1.19-notifyfast` device slot a single validated command applies the whole card and checks notification enablement and mute. The hub sends it independently of the background preview and telemetry queue. Text confirmed in 1.820 seconds. Fresh-artwork card text confirmed in 1.580, 1.664 and 3.887 seconds. An isolated artwork card subsequently reported a nonzero artwork hash while still visible. A rapid series can drop artwork while a transfer is busy. Real Windows toast capture and end-to-end latency still need checking on the owner's PC.

The experimental ARM build, Go race tests and vet, Windows x64 cross-build, six native preview checks, and local full-size card, malformed input, mute and disabled-state checks passed. The hub uses the local test binary through the runtime user service drop-in `80-notifyfast.conf`; the published v0.1.19 host and device slots are retained. The runtime drop-in clears when the Linux host reboots.

# v0.1.18.1 candidate status

- The release branch builds on the device/web agent's test coverage and the performance agent's worker and TLS changes. The directory test fixes keep wallpaper fixtures in disposable local folders.
- The ARMv5 release build and native clock/menu checks passed. The home preview matched all six native C cases pixel for pixel. The browser clock preview still approximates the layout. Overview's **View TomTom screen** requests a real 320×240 image using the device capture command.
- The published v0.1.18 x64 and ARM64 installers both matched their published SHA-256 entries. v0.1.18.1 has a fresh manifest gate that requires both installers along with the four platform archives.
- A read-only configuration check found the owner's active slot was `v0.1.18-v19test`, with `hour_only=0` on Neon and `menu_timeout=0`. That slot returned a real 320×240 capture. The new code defaults Neon to hour-only, exposes the setting on the device and in Windows, and preserves saved face overrides. A configured timeout now dismisses ordinary menus even after a touch has already registered as a hold.
- The Windows wallpaper action sends the local image through a remote Linux hub as a saved wallpaper. Direct USB continues to follow the Windows desktop automatically. Weather location search uses Open-Meteo/GeoNames in both dashboards.
- Windows runner [46095389079](https://github.com/sepisotoni/FractureOS-v3/actions/runs/46095389079), source `2762313`, built the x64 and ARM64 installers and renderer DLLs. On x64, Setup upgraded the published v0.1.18 installation while its dashboard was open. The native dashboard opened every tab and maximized, the staged updater kept the connection settings and reopened the dashboard and tray, and both exited before uninstallation passed. The screenshot shows this runner with no physical TomTom attached.
- Windows dashboard working-set samples were 20.0 MiB on v0.1.18 and 21.4 MiB on the candidate. The two samples cover offline dashboard startup, not the combined tray and worker footprint. Local hub benchmarks after transport reuse measured about 8.8 KB allocated per warmed request versus 101 KB when forcing a fresh TLS connection. The reported memory increase after 0.1.15 was not reproduced on the owner's PC.
- Linux Go vet and race tests, updater and cancellation regressions, Linux and Windows amd64/arm64 builds, the weather search for Johannesburg, browser wallpaper tests, and release version checks passed. Setup was exercised with staged release files. Public in-app download of this candidate, physical Windows USB, WinRT notification capture, and Windows ARM64 runtime still require checks on their respective targets.

# v0.1.15 Beta candidate status

The `release/v0.1.15-beta` branch is based on the v0.1.14 published prerelease and integrates the requested host/device work. Source builds and focused tests passed; the four Linux/Windows amd64/arm64 archives were generated locally and checksummed, but no v0.1.15 release tag or GitHub release is published. Earlier validation records below refer to their named commits/branches only and do not validate the combined candidate. No new Store installation, Windows runtime, personal agenda feed or TomTom deployment is claimed.

- Chrome rendered the v0.1.15 web dashboard against an isolated static server and mocked status/integration responses; no hub or TomTom was contacted. The desktop screenshot at `docs/images/web-dashboard-v015-beta.png` shows the current layout without a top-right Connected badge. The audio gain control was exercised in the mock UI and serialized the selected volume.
- `go test ./host`, `go test -race ./host`, `go vet ./host`, `go mod verify`, Linux/Windows amd64/arm64 Go cross-builds, the ARMv5 legacy-SDK device build, native C core/face tests, Python protocol/syntax checks and embedded JavaScript syntax checks passed after integration. Windows resources were regenerated as 0.1.15.0; current x64 and arm64 preview DLLs compiled, and the package script generated all four archives with verified SHA-256 checksums. A broad `go test ./...` is not usable in this workspace because the ignored legacy Go toolchain source under `build/toolchain/go` is discovered as project packages; the scoped `./host` tests pass. Windows-native visual/runtime acceptance and physical-device validation remain open.

## v0.1.12 Beta notification settings — 2026-11-25

- Added Windows-local quiet hours, app-ID/display-name allow/block filters, delivery-status timestamps and a synthetic test-forward action. Quiet-period notifications are not replayed later. The installer offers an unchecked tray-at-login task.
- Added four web Appearance quick presets. Chrome confirmed the preset controls render; their device commands were not exercised to avoid changing the connected TomTom during validation.
- `go test -count=1 -race ./host`, `go vet ./host`, Windows amd64/arm64 cross-builds and `git diff --check` passed. Chrome visually inspected the desktop Integrations view; no mobile-specific layout is supported.
- No Windows runtime, user-consent or WhatsApp end-to-end check was performed. These gates remain open.

## v0.1.14 prerelease record — 2026-11-11

- GitHub release `v0.1.14` is confirmed published as a prerelease on 2026-11-11 from the separate `release/v0.1.14-combined` branch. It is not the source of this older local `main` worktree.
- The prior session record reports Linux/Windows packages and installers were published, checksums and the Windows installer workflow passed, and the Linux host and TomTom were updated to v0.1.14. Audio forwarding was left off. This session did not repeat those runtime or package checks; Windows app runtime was not demonstrated.

## v0.1.12 Beta web dashboard — 2026-11-25

- The configurable read-only Today agenda is implemented and covered by Go tests for local-day filtering, daily recurrence, RDATE/EXDATE, moved recurrence instances, all-day entries, optional locations, URL validation and payload bounds. The device core test also checks the appended Apps → Today page, status field, bounded item decoder and clear command. Linux amd64 and Windows amd64/ARM64 host builds and an ARMv5 target compile with the legacy SDK passed.
- No personal feed URL was entered, no live calendar provider was contacted, and no new binary was installed on the TomTom. The agenda remains off by default; live feed behavior and physical rendering still need owner configuration/acceptance. The feed URL is stored only in local host configuration, fetched on demand while Today is open, and not logged or cached as event data.
- Chrome navigation was checked across Overview, Device, Appearance, Integrations and System. Mobile emulation at 390×844 had no horizontal overflow. The 1440×760 capture is published at `docs/images/web-dashboard-v012-beta.png` and embedded in the README.
- Device-status polling is limited to the visible Overview view. The native preview unload lifecycle was previously checked for v0.1.11; it was not re-tested as part of this web dashboard pass.
- The localhost settings process measured **13,060 KiB RSS** after about 74 seconds. This is a single process sample, not an idle baseline, peak, or soak measurement.
- `go test ./host`, `go test -race ./host`, Linux host build, Windows amd64/arm64 cross-builds, `sh tools/build-device.sh`, and native C core tests passed. The native C run omitted `-Werror` because the existing code reports compact-code and unused-variable warnings. The ASCII fallback benchmark measured approximately **313.5 ns/op, 96 B/op, 2 allocs/op**.
- No Windows runtime, notification consent, or end-to-end notification test was performed. These remain owner gates below.

## v0.1.13 Beta native dashboard — implementation check

- The Win32 dashboard now lays out its navigation and controls from the current client width, sizes the overview cards to the available space, and enforces a 760×710 minimum tracking size. Layout unit tests cover widths 760, 906, 1200 and 1600 pixels.
- `go test ./host`, `go test -race ./host`, and Windows amd64/arm64 cross-builds passed.
- This is compile/layout-helper evidence only. Native Windows visual, interaction and resize acceptance has not been run; the dashboard redesign remains open pending that check.
- A shared Go release-note list powers the web **What's new** view and native Updates panel. The browser displayed the stable and unpublished Beta entries at 390×844 with no horizontal overflow. Beta entries explicitly show their unpublished status.

## v0.1.13 Beta device presets — implementation check

- Added four TomTom Settings presets that apply a supplied face, theme and layout. The C core test exercises navigation and applies/persists all four presets.
- Native C core and face tests passed, and `sh tools/build-device.sh` produced the ARMv5 device binary with the legacy SDK.
- No binary was deployed to the TomTom; physical rendering and persistence acceptance remain unverified. The battery driver/app path exposes charge state only, not a trustworthy capacity or low-charge threshold, so no low-battery warning is inferred.

- The nine supplied non-Nunito faces now default to a date above the digits and seconds at lower right. Nunito retains its existing presentation. Quick settings now use a compact two-by-two icon-led tile layout and abbreviated battery/hub status.
- `sh tools/build-device.sh`, the C core/face tests, and `go test ./host` passed. The face test loads all ten supplied faces and exercises Quick settings navigation.
- Deployed on 2026-11-01 to the TomTom at `.115` as v0.1.12. The device platform self-test passed, the deployment script verified host/device readback hashes for all payloads, and status confirmed version 0.1.12 with existing settings preserved. Quick settings was opened and confirmed active by status; owner visual acceptance remains pending. Private evidence: `artifacts/deploy-v012-20261101`.
- Refined the Quick settings layout to move battery/link status icons to the upper-right and center the four tiles. Installed the updated binary under `/mnt/sdcard/fracture-v3/releases/v0.1.12-quicksettings`, preserving the original v0.1.12 slot; the app still reports version 0.1.12. Repeat platform self-test and payload readback/hash checks passed, settings remained unchanged, and Quick settings was opened and confirmed active (`menu=24`). Owner visual acceptance remains pending. Private evidence: `artifacts/deploy-v012-quicksettings-20261101`.
- Earlier handoff note (superseded by the agenda implementation above): the owner selected a read-only ICS feed as the proposed Today agenda source. Quiet hours, opt-in Windows login startup, notification diagnostics/test forwarding, clearer per-app controls and web face presets were still planned at that point. The battery signal check now confirms there is no trustworthy level or low-charge threshold to support a warning.
- Windows notification capture still requires a packaged build, user consent, and Windows runtime testing; see the gate below.

# Windows notification listener — validation gate (2026-11-01)

Windows is installed and updated with the Inno Setup `.exe` installer. The in-app **Update FractureOS** button downloads `fracture-<version>-windows-<arch>-setup.exe` from the GitHub release, verifies it against the release `SHA256SUMS`, and runs it; release notes are compiled into the app, so they arrive with the update. Windows toast capture needs the notification-listener capability, which Windows only grants to packaged apps, so it stays unavailable with this installer until a packaged build exists.

# v0.1.11 validation — 2026-10-27

After the v0.1.11 release, the owner reported that PawnIO works on their Windows PC. This is owner-reported acceptance; the specific CPU and authorization path were not independently inspected.

- Final device slot `/mnt/sdcard/fracture-v3/releases/v0.1.11` activated, with every payload and the corrected root icon SHA-256 verified. The C binary is **81,104 bytes**, hash `bb3ce1eaa817e024703d643b7957e0af0cc0f9cb4e80eca2324f4a73f9c2e5b7`. Original startup/icon and firmware backups were retained; firmware/kernel/bootloader were not written. Private deployment evidence: `artifacts/deploy-v0111-final`.
- Manual on-device input checks covered Home touch → Quick settings, Home Power → Apps, Clock → Timer/Stopwatch/Alarm and Back, Media → Spotify, and title-based Lyrics. Existing owner settings were retained; the owner's newer telemetry-off preference was preserved rather than restoring an earlier snapshot.
- An original timed-line fixture advanced across 500/1500 ms boundaries, held on pause, followed forward/backward seeks and released its buffer on leaving Lyrics. A separate end-to-end check used the real Windows song position with an original temporary LRC override: Windows → hub scheduler → advancing C lyric indices passed. The override was removed. This verifies scheduling/transport; provider timing and alternate song editions can still differ. Install the v0.1.11 Windows app for fractional position samples.
- One telemetry bundle remained complete through a five-second gap and expired together after seven seconds (two-second normal interval plus five-second grace). The temporary telemetry enablement was restored to the owner's off setting. No fake reading remains visible. Brief supervisor-status failures now receive grace instead of immediately restarting the collector.
- The shared C home renderer matched **every pixel** of one actual-device validation capture after accounting for elapsed clock time. The normal preview path exports only a small FPR1 model and content-addressed selected assets, never repeated screenshots. Authenticated atlas/font export passed byte-count and hash checks; missing authentication returned 401 and an arbitrary-path kind was rejected. Private font bytes remain local.
- [Windows run 40499752919](https://github.com/sepisotoni/FractureOS-v3/actions/runs/40499752919), source `27eb8a3fa2e5c0fcd41b122373cbde69f8e9263c`, built x64/ARM64 executables, shared C renderer DLLs and Inno installers. The x64 renderer loaded real public face/font assets, rendered valid pixels and advanced the clock. Native settings/tab navigation, staged self-update/reopen, preserved configuration, close and uninstall passed. Offline dashboard working set was **22,032,384 bytes (21.0 MiB)**. The live connected Windows preview was not visually inspected on the owner's PC; ARM64 runtime is untested. The DLL imports only KERNEL32 and needs no extra VC redistributable.
- The curved purple/blue F was visually inspected after correcting an SVG raster-export problem. Actual application animation captures show Fracture → FractureOS, followed by Home. Animation is procedural, silent and about 1.4 seconds at 12 fps. Earlier bootloader/kernel graphics remain unchanged; no cold reboot or firmware-logo replacement was performed.
- The final device app measured **952 KiB RSS**, with about 15.5 MiB free RAM plus filesystem cache. The rolling lyric window adds about 1 KiB only while Lyrics is open, with a second temporary window during replacement. The Windows preview releases its DLL/frame/assets on tab change, minimize or close. These are bounded lifecycle checks and point measurements, not a long soak test.
- USB reattachment exposed a follow-up rename event clearing the old add-only service request. The host-specific rule now retains it on add/move and uses the final interface name. A controlled host CDC Ethernet driver detach/reattach automatically restored the service and `.114`, while the device stayed running. No firmware/power cycle was involved.
- Existing C core/face checks, Go tests/race checks and Linux vet passed. No Python test files or recurring validation jobs were added. Six platform packages include matching Windows renderer DLLs and verified checksums; build-info records the accepted source/run. W06 actual owner-PC PawnIO/UAC temperature acceptance, power/suspend wake and long-duration operation remain open.

## Earlier validation

# v0.1.10 build validation — 2026-10-27

**Final v0.1.10 activation completed after the owner reconnected and authorized continuation on 2026-10-27.** Every payload and the root `tomtom.ico` passed SHA-256 readback checks. Fresh settings were saved before deployment and remained byte-for-byte identical after the UI checks (Amber/Nunito, brightness 100, UTC+120, menu timeout 15 seconds). Original startup/icon backups were retained. Private evidence: `artifacts/deploy-v0110-reconnected` and `artifacts/reconnect-v0110`.

- Actual device captures: compact four-stat dock beside current media/weather; timer/stopwatch/alarm on one strip; Spotify/transport icons and player clock; cached Weather overview, 24-hour and 7-day lists; rounded notification card with a FractureOS artwork thumbnail; supplied synchronized lyrics. Evidence is in ignored `artifacts/manual-v0110`. Screenshots containing real listening metadata are retained privately rather than published.
- Open-Meteo supplied real current/hourly/daily data. After reconnecting, the Weather overview, hourly and weekly views rendered the five-hour-old SD cache while both hub services were stopped; cache age was visible. Fresh provider data resumed with the production hub.
- Notification artwork endpoint accepted delivery; ten-second default card expiry was observed. On the final build, player and lyrics pages stayed open beyond a temporary two-second menu timeout, ordinary menus returned home, and the owner's 15-second timeout was restored. The rounded artwork card was captured over the player; notifications also overlay Weather and dismiss by tap.
- The authenticated lyrics webhook accepted original preview LRC, and the device rendered the changing lines. Its supplied override was cleared afterward. The LRCLIB endpoint returned valid synchronized data during a separate connectivity check; this does not establish coverage for every song.
- Windows x64/ARM64 binaries and Inno installers built with embedded FractureOS icon/manifest. [Windows run 40456618712](https://github.com/sepisotoni/FractureOS-v3/actions/runs/40456618712) passed installation, native settings persistence, all six tabs, staged self-update, automatic dashboard/tray reopen, retained settings, close and uninstallation. Dashboard working set was **22,212,608 bytes (21.2 MiB)** in the offline runner. ARM64 runtime remains untested.
- PawnIO now distinguishes access denial from a missing driver and offers an explicitly approved separate sensor helper. Module hashes are pinned and only temperature data is returned to its authenticated loopback receiver. Actual sensor access/UAC on the owner's installed driver still requires Windows hardware acceptance.
- All six platform payloads were SHA-256 checked. The public version-pinned Linux installer first passed in an isolated prefix, then installed into the production per-user prefix after reconnection. One production hub listener is active at `.105:47831`; the preview service remains inactive. Pinned TLS authenticated device status succeeded and missing authentication returned 401.
- Web logo/favicon hashes match the exported FractureOS asset; authenticated update checking returned the correct current version without attempting a downgrade. JavaScript syntax and existing Go/C checks passed. No Python test files or scheduled validation jobs were added.
- The final stripped ARM binary is 70,624 bytes; one selected digit atlas remains 170,000 bytes. Notification artwork is allocated only for the card's lifetime; the forecast struct is allocated only in Weather. The actual final app measured **940 KiB RSS** after weather/player/notification navigation, with about 15 MiB free RAM plus filesystem cache. This is a point sample, not a soak-test maximum.
- The interrupted deploy exposed a cleanup-reporting gap: cleanup errors after USB loss could hide the transfer error. The deployer now records deferred cleanup and activation status; the reconnect deployment completed and wrote its success report. The previously interrupted staging directory was cleaned by explicit payload names.
- Reconnection changed the USB gadget's MAC/interface name, exposing an old hardcoded forwarding rule. Host-only routing now uses a per-interface service selected by the known USB port/vendor/product. Udev rule evaluation selected the new interface, the service started, and `.114` Telnet reached the TomTom. Another physical replug is not claimed by this rule evaluation; see NETWORK.md.

## Previous release records

# v0.1.9 validation — 2026-10-26

- Built with the existing ARMv5 GCC 3.3.4/glibc 2.3.2 SDK and pinned Go 1.27.3. The stripped device binary is **60,168 bytes**. Exactly one 170,000-byte face atlas remains selected; weather uses small numeric state and drawn symbols, with no new bitmap pack.
- Deployed the final `v0.1.9` slot to the actual TomTom, read back and SHA-256 verified every uploaded payload, preserved settings/stock startup, and observed version 0.1.9 healthy. Device primitive checks passed. Evidence: ignored `artifacts/deploy-v019-final`.
- Manual device checks: ten preview faces loaded; Back cancelled face/theme previews; normal weather hidden in unusual-only mode; thunderstorm and always-visible weather rendered; day/night rendering captured; telemetry/weather disabling reaped their hub processes and hid readings; re-enabling restored them. Actual CPU temperature **36–37°C**, from Linux `coretemp` package sensor. Traffic uses the larger direction. No fake sensor or battery percentage.
- Device measured **932 KiB RSS**, 1,788 KiB virtual memory, one thread while live metrics were displayed. SD had 437,732 KiB free during preview validation; final release adds another small rollback slot. No long-duration soak or power-loss test is claimed.
- Authenticated notification delivered; excluded app suppressed; device notification switch rejected delivery. Original notification settings restored. No sound was emitted. Full Windows toast capture/sounds remain pending.
- Linux hub weather fetched real Open-Meteo conditions (27.1°C/cloudy during checks), cached them, and kept them hidden in unusual-only mode. Location is the editable Johannesburg default. Weather data is not an emergency alert feed.
- Web dashboard HTML/JavaScript syntax, redacted settings API and remote integration settings were checked against the running hub. A local headless-Chrome screenshot attempt timed out; web browser visual acceptance is not claimed.
- Existing Go tests, race detector and Linux vet passed. Existing C core/face checks passed; the colon-only check now explicitly disables seconds, since the Nunito face displays seconds. No new Python test scripts or scheduled validation jobs were created.
- Windows x64/ARM64 compiled. Inno Setup x64 installation, native window opening/tab navigation/closing and uninstallation passed on Windows runners. Screenshot review exposed blank custom button captions, fixed by correcting GetWindowTextW argument order. Native settings persistence is checked separately using cross-process WM_SETTEXT. Final run [40366486090](https://github.com/sepisotoni/FractureOS-v3/actions/runs/40366486090) passed native settings persistence, all five tabs, opening/closing, installation and uninstallation. Dashboard working set was **20,848,640 bytes (19.9 MiB)** in the offline Windows runner. Both x64 and ARM64 installers were produced; only x64 was executed.
- Optional PawnIO signed module download verified against upstream SHA-256; extracted IntelMSR (5,324 bytes) and AMDFamily17 (10,652 bytes) only. The driver is never installed automatically. **Actual Intel/AMD PawnIO readings on Windows hardware remain unverified**, as do real Spotify playback/control and ARM64 runtime.
- Host LAN mapping corrected: Linux `.105`, TomTom LAN alias `.114` → internal `.115`; local `.114` reached the ARM TomTom and HTTPS continued at `.105`. Owner-PC access and USB unplug/replug still need physical acceptance. See NETWORK.md.

The published version-pinned Linux installer was downloaded, compared with the local source, and run successfully against the public v0.1.9 release. All six platform payloads (including two Inno installers), SHA256SUMS and build provenance are published. The installed hub is active on `.105:47831`; final `.114` Telnet reached FractureOS 0.1.9 with real CPU temperature and normal weather suppressed.

## Previous release records

# v0.1.8 validation — 2026-10-26

- Hierarchical menu paths, custom timer editing, stopwatch pause/resume/reset, navigation back/home, player selection and an explicit volume editor were manually exercised on the real TomTom. The owner confirmed the physical colored indicator and 1.5s Back / 3s Home gestures. Longer suspend, reboot and shutdown actions were deliberately not executed; wake/recovery remains unverified.
- Date and seconds now render at final size, digits default to one pixel thicker, and compact clocks reserve date space. Actual framebuffer captures were inspected for the clock, timer presets/custom editor, stopwatch, media and an expanded status area. All nine faces were exercised with additional status data in this revision.
- Live hub metrics showed CPU 3%, RAM 54%, root filesystem 39%, and download/upload 4/13 KiB/s in one capture. These are illustrative live samples, not fixed values. The optional collector was present while enabled/Desk-visible and absent four seconds after opening the menu. The user's prior enablement was restored after the check; hub metrics were then enabled for the requested live Desk display.
- The device app measured **936 KiB RSS** after manual navigation/media checks. The 18,432-byte artwork buffer became resident in the player and was freed on exit. No persistent second framebuffer or device font engine was introduced.
- `/api/media` returned 401 without authentication and 400 for invalid artwork or timeline bounds. An authenticated, explicitly labeled local fixture traversed the real TLS hub → USB → device path, including artwork. Play and volume requests were queued/acknowledged correctly; selecting volume 35 and incrementing produced a request for 40. This verifies transport and UI, **not Windows Spotify playback**.
- Settings JavaScript parsed successfully; the settings endpoint rejected a missing session token and redacted saved credentials. Existing Go unit checks and Linux vet passed. The existing C core check was adjusted to the new menu semantics and passed. No new test files or recurring test jobs were created.
- Linux amd64/arm64 and Windows amd64/arm64 binaries cross-compiled. Windows media uses native WinRT/Core Audio and no Spotify developer API. Four Windows vet diagnostics flag intentional foreign COM/HSTRING/buffer pointer conversions; ownership/bounds were reviewed, but a real Windows session is still needed to validate the ABI, artwork, controls, worker shutdown and volume behavior.
- Final device deployment verified payloads by SHA-256 readback and preserved the user's current face, theme, brightness and offset. The bootloader/kernel remained unchanged. The Linux v0.1.8 host service was installed and reported active. The version-pinned public GitHub installer completed successfully, reported FractureOS 0.1.8 and left the hub service active.

## Earlier v0.1.7 evidence

# v0.1.7 release validation — 2026-10-26

This is an initial application release on the owner's ONE (v6), not a new kernel or a completed implementation of all planned modules. Evidence backups and raw captures remain in the ignored `artifacts/` directory and the host's private backup directory. Only selected UI screenshots and summaries are published.

## Device evidence

- Compiled with the validated GCC 3.3.4/glibc 2.3.2 ARMv5 legacy SDK. The final stripped C app is approximately 38 KB; dynamically linked against the device's libc.
- Every deployed payload was uploaded to temporary storage, exported back through the diagnostic helper and compared with the local SHA-256. Startup, `/etc/rc` and the original firmware file were backed up; firmware was not changed.
- All nine face assets selected and rendered on the real framebuffer. The selected asset loaded successfully. Earlier C core/face checks ran both natively and as ARM executables on the actual device, including parsing bounds, settings persistence and reset behavior.
- The larger Nunito variant was initially activated, then the owner requested restoration of the original sizing, date and seconds. That original presentation is now selected with the pure-black Midnight theme. Rendered transition checks show stacked/horizontal layouts, hour-only display for minute 00, full time returning at minute 01, and blinking versus steady colon. The same C face behavior checks ran on the ARM device before the request to stop adding test scripts. Later style changes were checked manually with the actual device.
- Subsequent UI/theme changes were checked manually. The iOS-inspired revision adds mixed-case SF Compact text locally, original geometric symbols and rounded menu selection. A selection change added four frames over a 180 ms transition, then settled. [All nine actual device screenshots with a running timer](images/faces-with-timer.png) show the composition above the separate information band. Custom theme fields, save-as, optional face recoloring and returning to the original palette were exercised. [The themed menu](images/custom-theme-menu.png) was captured from the framebuffer.
- Menu actions, profile changes, timer completion and visual-alarm configuration were exercised through synthetic control events. This is not full physical cracked-panel or power-button acceptance.
- Before the UI font change, the v0.1.5 device app measured **992 KiB RSS**. The final v0.1.7 build with the SF Compact text atlas measured **904 KiB RSS** after removal of the redundant shadow framebuffer. A final timer screenshot from the running display owner agreed with framebuffer readback for the clock area. This is a point measurement, not a long-duration maximum. The clock has a fixed 50 ms button poll; it is not a zero-wakeup design.
- Restore/reinstall was rehearsed without reboot. The first live restoration exposed zombie processes retained by the stopped original startup shells: BusyBox `pidof` counted them and suppressed Nano-X startup. The restore utility now resumes the preserved chain so it can reap its children, while pausing the extra fallback supervisor. A live, non-zombie Nano-X process was then observed. Reinstallation returned to the healthy v0.1.7 clock with user face/theme settings intact.

The boot entry and supervisor are installed for future boots, but a cold reboot/USB reconnect and 24-hour soak were not performed. Small stopped legacy supervisors may remain until a planned reboot. RTC retention, suspend wakeup, physical long-press shutdown, audio and GPS use are not established by this release. The PWM device admits one opener: a second probe while the app owns it reports unavailable, so independent effective-brightness verification remains open.

## Host evidence

Linux x86-64 host installation, CLI, uninstall/reinstall and user-service startup were exercised. A fixture archive was verified against its release checksum before installation. The hub successfully reads and controls the real TomTom via pinned TLS → bounded broker → USB Telnet → local C socket. An unauthenticated hub request returned 401. Settings returned redacted saved credentials, rejected a missing session token with 401, and served face/layout/theme controls. JavaScript syntax was checked.

The optional Linux metrics worker was observed while Desk mode was visible (9,024 KiB RSS) and was absent five seconds after returning to Minimal mode. The hub measured 12,912–14,104 KiB RSS during these samples. Resource readings are current process samples, not performance guarantees. Configuration credentials were kept out of repository files and command output. The hub is bound to the requested private host address `192.168.101.114:47831`.

Go validation performed during development included race-enabled unit checks and vet; C checks used address/undefined-behavior sanitizers before the later preference for manual UI verification. No recurring tests or monitoring jobs were installed. The newly introduced Python release-test harness was removed at the owner's request; existing platform diagnostic utilities remain available.

Release host binaries are built with the verified official Go toolchain recorded in `HOST-TOOLCHAIN.json`. Linux ARM64, Windows x64 and Windows ARM64 cross-builds completed. **Only Linux x86-64 was run here.** Windows installer/tray behavior, certificate pairing from a real Windows session and Windows resource usage still require Windows acceptance. Windows metrics, media, audio, virtual display drivers and automatic activity switching are not implemented.

## Release integrity and limits

The release contains four host archives, a checksum list and build metadata. The Linux archives include the compatible TomTom payload and deployment utility. No boot firmware, map files, user settings, pairing credentials or private backups are published. SHA-256 detects corrupted downloads; signed release manifests and a complete interrupted-update journal are not implemented.
