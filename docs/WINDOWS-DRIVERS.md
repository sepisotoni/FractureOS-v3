# Windows driver development

| Component | Current development state |
| --- | --- |
| TomTom extended desktop | Windows 11 x64 and ARM64 UMDF/IddCx source, WDK project, local frame interface, and a Windows probe. Interactive extension ran on a physical ONE v6 through the Linux hub and a separate [direct WinUSB preview](../drivers/usb/README.md#direct-desktop-preview-on-windows). ARM64 runtime, sustained performance and production signing remain open. |
| Virtual audio endpoint | The companion can capture the default playback endpoint or an installed output through WASAPI. A separate [x64 virtual speaker driver](../drivers/audio/README.md) passed native build and timing checks. The FractureAudio test signature failed the kernel policy check. Its installation and playback are untested. A signed virtual cable can also provide an app-specific route. |
| Direct USB | The normal device link uses CDC ECM at `0525:a4a1`. The experimental WinUSB path supports interactive desktop trials. Dashboard integration and release USB identity remain open. |

## Bundled Windows drivers in the dashboard follow-up

**Forwarding → Screen → Existing second display** offers the bundled signed Virtual Display Driver from VirtualDrivers. Use Display settings to enter Extend mode, then refresh the list. The companion's own Fracture display adapter remains available when Windows detects it. **Forwarding → Audio** includes the original VB-CABLE Pack 46 installer from VB-Audio Software. VB-CABLE is donationware and contributions are welcome. Both installers request administrator consent separately from the companion. The test FractureAudio build stays in development. [Virtual Display Driver](https://github.com/VirtualDrivers/Virtual-Display-Driver/releases/tag/26.12.3) · [VB-Audio](https://www.vb-cable.com/)

The developer edition can select **WinUSB (experimental)** under Connection. The TomTom must first run the matching timed gadget trial. The Microsoft descriptors let Windows select the inbox WinUSB driver. The Windows companion and portable kit use the same USB IDs explicitly. [Developer beta setup](DEVELOPER-BETA.md#raw-usb-trial)

## Extended desktop

The adapter starts without an attached monitor. A client in the active local console session opens the device interface and requests monitor arrival. Windows then sees a `TomTom ONE v6` target with a single advertised mode of 640×480 at 60 Hz. In **Settings → System → Display**, choose **Extend desktop to this display** for the TomTom target if Windows has selected a different topology. Try 100% scale and landscape orientation for the initial test. Windows owns the choice of primary display and placement. The 320×240 panel resolution is the frame handoff size. Windows support for a native 320×240 desktop mode has yet to be validated. [Microsoft IddCx model](https://learn.microsoft.com/en-us/windows-hardware/drivers/display/indirect-display-driver-model-overview)

IddCx assigns a swap chain when a display path is active. The driver takes one Direct3D 11 staging texture through a CPU readback, reduces each 2×2 BGRA block to one pixel, and exposes the latest frame through a buffered IOCTL. It skips hardware-protected surfaces and clears its latest frame when the swap chain is withdrawn. It keeps the image in memory and leaves the transport and frame pacing to the companion. Disable, owner handle cleanup, or D0 exit withdraws the monitor. IddCx owns adapter lifetime beyond monitor withdrawal. [Microsoft IddCx object lifetime](https://learn.microsoft.com/en-us/windows-hardware/drivers/display/iddcx-objects)

### Local frame interface

The present device interface is `{E6455143-9857-451F-859A-A7F72DA34545}`. Enumerate it with SetupAPI and open its path with `CreateFileW` using `GENERIC_READ | GENERIC_WRITE`, `FILE_SHARE_READ | FILE_SHARE_WRITE`, `OPEN_EXISTING`, and flags `FILE_ATTRIBUTE_NORMAL | SECURITY_SQOS_PRESENT | SECURITY_IDENTIFICATION` (`0x00110080`). The driver checks the request token's session against the active console session and restricts frames to the enabling handle and process. The companion should close its handle when sharing stops, on console lock or logoff, and when its display stream fails. The console session ID alone cannot distinguish the lock screen. [Microsoft UMDF client impersonation](https://learn.microsoft.com/en-us/windows-hardware/drivers/wdf/handling-client-impersonation-in-umdf-drivers)

| Request | `DeviceIoControl` code | Input and output |
| --- | --- | --- |
| Enable | `0x222000` | Empty input and output. The same handle can repeat Enable. `ERROR_NOT_READY` indicates adapter startup. `ERROR_SHARING_VIOLATION` indicates another owner. |
| Read latest frame | `0x222004` | Empty input. Supply a 307,224-byte output buffer. `ERROR_NOT_READY` indicates that no frame is available. Successful reads can repeat the same sequence. |
| Disable | `0x222008` | Empty input and output. Closing the owner handle also withdraws the monitor. |

A successful frame begins with little-endian `uint32` fields for version (`1`), width (`320`), height (`240`), and stride (`1280`), then a `uint64` sequence at byte 16. The remaining 307,200 bytes begin at byte 24 and are top-down BGRA with alpha set to 255. Sequences advance within a monitor lifetime. Treat a new enable as a new stream. [Frame ABI](../drivers/display/frame.h)

### Build and install on a Windows test system

Use a Windows 11 x64 Native Tools Command Prompt for Visual Studio 2022 with Desktop development with C++, WDK integration, and matching 26100 SDK and WDK. Install the x64 and ARM64 C++ toolsets and corresponding Spectre-mitigated libraries for the driver architectures you build. The WDK 26100.6584 release supports Visual Studio 2022. [Microsoft WDK installation](https://learn.microsoft.com/en-us/windows-hardware/drivers/download-the-wdk)

```bat
cd drivers\display
set "BUILD=%VSINSTALLDIR%MSBuild\Current\Bin\amd64\MSBuild.exe"
"%BUILD%" FractureDisplay.vcxproj /m /restore /p:Configuration=Release /p:Platform=x64 /p:SignMode=Off /p:EnableInf2cat=true
"%BUILD%" FractureDisplay.vcxproj /m /restore /p:Configuration=Release /p:Platform=ARM64 /p:SignMode=Off /p:EnableInf2cat=true
```

Use the x64 MSBuild executable even when targeting ARM64. With the tested WDK installation, 32-bit MSBuild failed to load the x86 InfVerif library. The 64-bit build completed INF verification and generated the catalog.

For a first lab run, use a spare Windows 11 x64 PC with local administrator access and a data-capable USB cable. The commands above generate unsigned builds. For a local test signature, select **Test Sign** and **Run Inf2Cat → Yes** in the WDK project, or override the project settings with the following command. Check the resulting catalog and the target machine’s certificate trust and driver policy before installing. Keep private keys off the repository.

```bat
"%BUILD%" FractureDisplay.vcxproj /m /restore /p:Configuration=Release /p:Platform=x64 /p:SignMode=TestSign /p:EnableInf2Cat=true
```

Visual Studio can create a local test certificate at no cost. Microsoft attestation for testing requires a Hardware Developer account in Partner Center and an EV certificate. Retail Windows Update distribution goes through the Windows Hardware Compatibility Program with hardware test results. [Development signing](https://learn.microsoft.com/en-us/windows-hardware/drivers/develop/signing-a-driver-during-development-and-testing) · [Microsoft submission options](https://learn.microsoft.com/en-us/windows-hardware/drivers/dashboard/driver-signing-offerings)

Outputs go under `out\x64` and `out\ARM64`. Check the WDK build log for INF verification and catalog generation, and identify the package directory containing the stamped `FractureDisplay.inf`, DLL, and catalog. Use a package signed for the test system's current trust policy. Production needs a supported Microsoft signing route and validation on each shipped architecture. The usual companion installer has no display driver setup. [Microsoft driver signing options](https://learn.microsoft.com/en-us/windows-hardware/drivers/dashboard/driver-signing-offerings)

Run these commands only on a Windows test system authorized for driver installation. From an elevated prompt, use the signed package and the matching WDK's DevGen. Save the instance ID DevGen reports and the published `oemNN.inf` name that PnPUtil reports. DevGen is a lab tool. [Microsoft DevGen commands](https://learn.microsoft.com/en-us/windows-hardware/drivers/devtest/devgen-command-syntax), [Microsoft PnPUtil commands](https://learn.microsoft.com/en-us/windows-hardware/drivers/devtest/pnputil-command-syntax)

```bat
DevGen.exe /add /bus ROOT /hardwareid Root\FractureOSDisplay
pnputil /add-driver "<signed-package-path>\FractureDisplay.inf" /install
pnputil /enum-devices /instanceid "<DevGen-instance-id>" /drivers /interfaces
```

Build the probe from the corresponding native-tools prompt, then run it as the regular user at the local console. Use the standard run for explicit Disable and `--close-only` for cleanup on handle close. In both cases, select Extend in Display settings and move a window onto the TomTom target during the 30-second sampling window. The probe verifies an exclusive owner, byte layout, and two distinct images without saving pixels. [Windows frame probe](../drivers/display/probe.cpp)

```bat
cd drivers\display
cl /nologo /std:c++17 /EHsc /W4 probe.cpp setupapi.lib /Fe:FractureDisplayProbe.exe
FractureDisplayProbe.exe
FractureDisplayProbe.exe --close-only
```

Record each result separately on Windows 11 x64 and ARM64.

1. Before the probe runs, verify there is no added monitor. Start the probe and confirm `TomTom ONE v6` at 640×480. Confirm a window can be moved independently between the desktop and the TomTom target, including across the configured screen boundary.
2. Verify both probe runs read changing 320×240 images. Check that the monitor disappears from Windows Display settings when each run ends. End the owning process while sharing and verify that Windows also removes the monitor and returns windows to an available desktop.
3. Close the probe and use **Share screen → Desktop → Extend desktop → Start sharing** in the development companion. The Go client waits up to ten seconds for the first frame before starting the mirror stream. Check channel order, orientation, scaling, visible frame changes, start, stop, and link loss. Measure frame rate and latency separately from the local probe.
4. Repeat over lock and unlock, sign-out and sign-in, sleep and wake, and a display topology change. Confirm Windows never supplies another user's desktop to the sharing session and the monitor can be enabled again. Confirm capture buffers release and check `DriverFrameworks-UserMode/Operational` and Device Manager for failures.
5. Remove the test device with `pnputil /remove-device "<DevGen-instance-id>"`, then remove its package with `pnputil /delete-driver oemNN.inf`. Verify that both the monitor and its driver interface are gone and that the other displays still work.

### Companion integration

[The Windows client](../host/extended_display_windows.go) opens the adapter on demand. [The frame reader](../host/extended_display.go) validates the reply and reuses the previous RGB565 image for an unchanged sequence. [The Windows mirror source](../host/mirror_windows.go) feeds the same changed-tile encoder used for ordinary screen sharing. The PC handles scaling and conversion. The TomTom receives its existing mirror protocol and needs no virtual monitor code. The **Display settings** button in Extend mode opens the Windows topology controls. Use **Refresh list** after installing the driver. The driver is optional. An absent interface disables Start for Extend while leaving ordinary capture available.

Run `go test -mod=readonly ./host -run 'TestDisplayDriverToMirror|TestDisplayFrameContract|TestWaitDisplayStops' -v` on Linux with G++ for the synthetic handoff and reader tests. The fixture checks the C++ scaler, Go reader and mirror tile parser. It bypasses Windows graphics and USB.

### Checks performed in development

- The portable C++ fixture passed using GCC with AddressSanitizer and UndefinedBehaviorSanitizer. It covers padded readback rows, BGRA channel order, corner pixels, alpha, and EDID timing and checksum.
- Linux-hosted Clang 18 compiled the driver into x64 and ARM64 Windows objects using official 26100.6584 SDK/WDK and MSVC 14.44 headers. LLD linked both PE DLLs with the official UMDF and IddCx stubs, and both DLLs exported `FxDriverEntryUm`. MinGW compiled and linked the x64 Windows frame probe.
- On Windows 11 Pro x64 build 22621, Visual Studio 2022 x64 MSBuild and WDK 10.0.26100.6584 compiled the display driver and verified its INF. MSVC also built the frame test and probe. The frame and EDID assertions passed. For this local trial the DLL was test-signed, Inf2Cat regenerated its catalog and SignTool signed the catalog. SignTool verified both catalog members under temporary machine trust.
- The original driver produced Code 31. A short UMDF trace showed the DLL loaded and initialization failed with 0xD000000D. Supplying the default-mode callback made device creation succeed. The subsequent Code 10 disappeared after explicitly setting GammaSupport to IDDCX_FEATURE_IMPLEMENTATION_NONE. PnP then reported Started with the companion interface enabled under Secure Boot. This test did not change boot policy.
- In an unlocked, ordinary user session on this PC, the x64 probe accepted changing frames and rejected a second owner. Both explicit Disable and closing the handle returned the display count to one. The opt-in Go client test also received changing images, converted them to RGB565 and passed the packet through the mirror parser. Neither test contacted the TomTom. See [Windows validation](RELEASE-VALIDATION.md#native-windows-driver-trial).
- For a live Go client check from an unlocked Windows console with the test driver installed, set `FRACTURE_TEST_EXTENDED_DISPLAY=1` for the test process and run `go test -mod=readonly ./host -count=1 -run '^TestExtendedDisplayOnWindows$' -v`. Move a window onto the new display during the test. It reads two different RGB565 images, encodes the change and parses the packet in memory. No pixels are saved or transmitted.

### Testing extended desktop over raw USB

[The hardware test](../host/extended_display_usb_windows_test.go) requires the FractureOS display adapter, an unlocked Windows console and one active primary monitor. It creates a temporary second desktop and checks every pixel against each expected solid color before sending. It never sends an unmatched desktop frame. The [hardware results](RELEASE-VALIDATION.md#extended-display-over-raw-usb) cover the test client and device receiver. The companion’s Fracture adapter used by this test still needs its own trusted driver package.

Set `FRACTURE_TEST_DISPLAY_USB` for the test process and run `go test -mod=readonly ./host -count=1 -run '^TestExtendedDisplayUSB$' -v`. Use `local` for the Windows fixture only, `direct` for the private WinUSB gadget, or `bridge` with the authenticated [lab bridge](../drivers/usb/lab_bridge.py) on loopback port 34719 and its 32-byte token hex-encoded in `FRACTURE_USB_BRIDGE_TOKEN`. The two USB modes require a timed test gadget with the mirror port enabled. The [private launcher](../drivers/usb/run-test-gadget.sh) accepts `--display` after its staging directory to select loopback port 18747 in place of audio port 18745. Normal startup does not expose this interface.

### Using an existing virtual display

[Virtual Display Driver](https://github.com/VirtualDrivers/Virtual-Display-Driver) publishes signed Windows x64 and ARM64 packages under the MIT licence. Its project recommends Virtual Driver Control for x64. Release 26.12.3 lists a signed driver and Control app. The x64 driver archive matched the published SHA-256 digest and its catalog contains a SignPath Foundation certificate. Verify the publisher and compatibility before installation. Installing the driver requires administrator rights.

In the development companion choose **Share screen → Existing second display**. The **Get virtual display driver…** button opens the vendor release page. Install and enable a virtual display using its vendor's instructions, select **Extend** in Windows Display settings, return to the companion and choose **Refresh list**. Select the display explicitly and start sharing. Physical secondary displays appear in the same list, so check the Windows arrangement before sharing. Stop sharing in the companion and use the vendor's controls to remove the virtual display when finished. This path uses the ordinary display capture code. It does not create or remove a display automatically.

The integration has been cross-compiled. This vendor driver, its signature on the owner's PC, real display capture and TomTom reception have not yet been tested together. The existing FractureOS display driver has its own separate **Extend desktop** option.

## Virtual audio endpoint

A playback endpoint gives Windows an output that users can choose for individual applications under **Settings → System → Sound → Volume mixer**. Install a signed virtual cable separately, route the application to the cable's playback endpoint, and select that endpoint under **Audio** in the development app or **Integrations → Forwarding** in v0.1.21.5. The companion consumes Windows WASAPI loopback and sends the existing audio stream to the TomTom. The selected endpoint must expose working loopback under the installed Windows audio stack. [Microsoft WASAPI loopback](https://learn.microsoft.com/en-us/windows/win32/coreaudio/loopback-recording)

On the Windows 11 x64 test PC with Secure Boot enabled, SignTool verified the [VB-CABLE Pack 46](https://vb-audio.com/Cable/) x64 SYS and INF against the Microsoft-signed catalog under kernel policy. This was a signature check only. No cable was installed or routed. The custom kernel driver needs its own accepted package. [Microsoft attestation signing](https://learn.microsoft.com/en-us/windows-hardware/drivers/dashboard/driver-signing-offerings) is an option for testing.

**Refresh outputs** re-enumerates playback endpoints in the native app. Selection follows the Windows endpoint ID when list order changes. A missing output stays marked unavailable until you reconnect it or choose another. The app checks a named endpoint again when enabling Windows capture. Saving Linux audio preserves the Windows selection.

The [FractureOS TomTom Audio candidate](../drivers/audio/README.md) uses the Windows Driver Samples SimpleAudioSample with only a WaveRT playback endpoint. The Windows shared audio engine supplies loopback samples to the existing companion. There is no new microphone device. The audio driver has its own kernel-mode signing and validation requirements. The display driver's test signature does not establish that Windows will load this driver. [WASAPI loopback](https://learn.microsoft.com/en-us/windows/win32/coreaudio/loopback-recording)

## Direct USB networking

The OpenTom USB link exposes CDC Ethernet ECM at `0525:a4a1`; the TomTom address is `192.168.101.115`. The Windows companion's Direct USB mode requires a working Windows network interface and a route to that address. Microsoft's supported USB class list documents an inbox USB NCM network driver. NCM and ECM have different USB control and data contracts, so an INF mapping of the existing ECM ID to NCM would not supply compatibility. [FractureOS USB link](NETWORK.md), [Microsoft USB class driver list](https://learn.microsoft.com/en-us/windows-hardware/drivers/usbcon/supported-usb-classes)

A Windows-side ECM solution needs a trusted compatible driver or a signed NDIS/NetAdapterCx network driver that implements the gadget's ECM interfaces. A device-side alternative needs an OpenTom kernel/gadget build that can actually enumerate in a Windows-supported network class, tested with a separate recoverable SD card and the Linux hub. Before either path can be used, verify the USB class and compatible IDs, adapter enumeration, a local address, the route to `192.168.101.115`, application traffic, disconnect and reconnect, and return to the Linux hub. Display frames use the existing host transport.


### Choosing a USB transport for the ONE v6

Prefer the working ECM link through Linux for now. It carries existing commands, audio and screen frames without adding a conversion task to the device. For direct Windows use, test a trusted ECM driver first. The [archived configuration](../third_party/tomtom-kernel/kernel.config#L981) selects the full-speed controller, Ethernet, gadget filesystem, mass storage and serial modules. It disables RNDIS. The configuration alone cannot establish which modules are available on the running device.

| Option | Fit for this device |
| --- | --- |
| CDC ECM | Existing Ethernet transport. Direct Windows use still needs a compatible network driver. |
| CDC NCM | Windows 11 includes a driver. A compatible gadget implementation would need to be ported and measured on this kernel. |
| RNDIS | The archived source has support. Rebuilding and testing the gadget requires recovery media and host compatibility checks. [Microsoft recommends NCM for new devices](https://learn.microsoft.com/en-us/windows-hardware/drivers/usbcon/supported-usb-classes). |
| Custom USB bulk with WinUSB | Could remove some network processing. Requires a new device protocol and Windows transport, including reconnect and flow control. |
| USB serial | Useful for logs and low-volume commands. USB serial is distinct from a physical UART, and it would need a new framing protocol for the current app. |
| Mass storage | Useful for offline file transfer. Keep the card under one system’s control at a time. |

For scale, a 320×240 RGB565 frame is 153,600 bytes. Eight complete frames per second would need 1,228,800 bytes/s of payload before framing. Sending changed tiles and doing image processing on the PC are the first optimizations to keep. Compare device CPU, dropped frames and end-to-end latency under the same workload before ranking transport costs. These alternatives have no comparative CPU measurements on the ONE v6 yet.

### Raw USB with WinUSB — prototype investigation

The proposed test uses a vendor-specific bulk interface and Microsoft's inbox WinUSB driver. For automatic binding, firmware must supply the Microsoft OS descriptors with the `WINUSB` compatible ID and a discoverable device interface GUID. The PC would open that interface and exchange framed messages directly. This could avoid a separate Windows network driver. It requires a different USB personality and both ends of a transport. [Microsoft WinUSB installation](https://learn.microsoft.com/en-us/windows-hardware/drivers/usbcon/automatic-installation-of-winusb)

On 2026-12-13 an experimental RAM-only gadget on the owner's ONE v6 bound automatically to Microsoft's inbox WinUSB driver on Windows 11. A Windows x64 probe exchanged seven echo sizes from 1 to 256 bytes, then repeated the set ten times successfully. It used a shared private-test USB ID. The production transport, permanent USB identity, reconnection and application traffic remain unfinished. See the [test record](../drivers/usb/README.md#echo-prototype).

A later test sent actual status commands on two simultaneous streams over the experimental Go/C multiplexers. The normal connection and original controller were restored after an additional cleanup step. The Windows application does not yet use this transport; video, audio and file transfers remain untested. [Protocol and limitations](../drivers/usb/PROTOCOL.md)

Source references below are relative to `drivers/usb/gadget/` in [the archived kernel](../third_party/tomtom-kernel/). The relevant source files matched the local OpenTom build tree. The local initramfs loads `s3c24xx_udc.ko` and `g_ether.ko` and includes `gadgetfs.ko`. The contents of the running system were not checked in this experiment.

- `s3c24xx_udc.c` lines 345–360 and 1747–1775 reject a second gadget driver and require full speed. The data endpoints are OUT `0x01` and IN `0x82`, each with 64-byte packets. A raw session would displace the current Ethernet connection and its management route.
- `inode.c` lines 1756–1766 and 2016–2020 probe for a controller at high speed. Registration fails before the probe can record its name. The [experimental patch](../drivers/usb/gadgetfs-s3c-probe.patch) makes the probe use full speed on this controller. The normal GadgetFS driver already uses full speed in this configuration.
- A second risk remains. With USB host detection asserted, registration waits for SET_CONFIGURATION (`s3c24xx_udc.c` lines 385–391 and 1542–1547). GadgetFS enables userspace setup handling on an ep0 read after registration returns (`inode.c` lines 1026, 1407, 1480, 1878–1894). An earlier Windows descriptor request could stall or block enumeration. Capture the control traffic before relying on userspace descriptors. A small kernel gadget responding directly on ep0 is another option.

The original offline layout fixture checks the proposed bulk endpoints and configuration sizes using placeholder IDs. The later echo prototype includes Microsoft OS descriptors, also checked by compiled descriptor tests.

The original probe patch applied to the matching kernel source and compiled with ARM GCC 3.3.4 using its existing module metadata. The later physical echo experiment also required additional experimental registration and control-request patches. Throughput and CPU cost remain unmeasured.

For direct Windows use, try raw bulk first because WinUSB can provide the PC-side driver. The priority is reliable setup. The [USB bandwidth analysis](https://www.usb.org/sites/default/files/bwpaper2.pdf#page=7) gives an ideal full-speed bulk payload limit of 1,216,000 bytes/s with 64-byte packets. Eight 320×240 RGB565 frames per second already require 1,228,800 bytes/s. The current 16 kHz mono PCM stream adds 32,000 bytes/s before headers. Changing protocols alone cannot deliver eight full frames per second alongside this audio. Keep changed tiles and test both static desktop and high-motion content.

Next, implement the framed transport and verify disconnect and reconnect, then compare the same changed-tile stream over ECM and bulk. Record CPU time, delivered frames, audio interruptions and latency. A full RGB565 frame needs 2,400 full 64-byte payloads. Keep conversion on the PC and measure before changing the default.
