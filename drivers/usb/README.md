# Experimental raw USB investigation

For the [manual developer beta](../../docs/DEVELOPER-BETA.md#raw-usb-trial), extract the matching ONE v6 modules into the portable archive’s `build/usb-beta` directory. Use [usb_trial.py](../../tools/usb_trial.py) with explicit vendor and product IDs. It checks the model, kernel and media state, reads back the temporary files and passes the directory and both IDs to the launcher. Keep USB Ethernet for updates.

This directory contains experimental GadgetFS patches, a raw USB echo prototype, a multiplexed stream prototype and offline tests. The development host includes an explicitly invoked experimental Windows hub path and a broker for multiplexed application traffic. It is not the normal application startup or a production-installed device service. Keep the existing Linux Ethernet recovery path available for any future hardware experiment. See [protocol and physical test limits](PROTOCOL.md).

## Direct desktop preview on Windows

The development command `fracture extend-usb-experimental VENDOR_ID PRODUCT_ID` shares a new desktop using the [Fracture display adapter](../../docs/WINDOWS-DRIVERS.md). Supply the two IDs of the private fixture explicitly. The command requires one active Windows monitor, an unlocked desktop and the temporary GadgetFS multiplexer with the display port enabled. Stop any existing dashboard share or experimental USB hub first.

RGB565 is the default and matches the normal Windows extension through the Linux hub. Append `--compact` to use RGB332. It cuts the pixel payload in half and reduces the palette from 65,536 to 256 colors. Both modes use 320×240 pixels and skip unchanged tiles.

The command waits up to 30 seconds for USB readiness. It checks for a single secondary 640×480 monitor and sends only the virtual adapter's frames. Move a window with **Win + Shift + Right Arrow** if the desktop is on the right. Press **Ctrl+C** to stop. A disconnect ends the share. Starting it again requires another explicit invocation.

This mode bypasses the Linux hub and does not install a driver or switch the TomTom out of USB Ethernet. The normal dashboard can use the same adapter through the Linux hub. See [physical test results](../../docs/RELEASE-VALIDATION.md#screen-transfer-timing).

## Local checks

Run these from the repository root on Linux with Python 3, Go and a C compiler. They exercise the frame codecs, simulated endpoints, shutdown, file staging and concurrent traffic without swapping USB drivers.

```sh
python3 -m unittest discover -s drivers/usb
go test -mod=readonly -race ./host -run RawUSB
```

## Descriptors and controller

The [descriptor test](test_descriptors.py) checks the GadgetFS initialization layout: native-order zero tag,
32-byte full-speed configuration, one vendor-specific interface, bulk OUT
`0x01` and IN `0x82` at 64 bytes, and an 18-byte device descriptor with an
8-byte control endpoint. It deliberately uses placeholder VID/PID 0000:0000;
it must not be used to enumerate hardware. Negative cases check malformed
lengths, tag, endpoint direction/type and control packet size. This is a
fixture consistency check, not a kernel parser, USB compliance test, Microsoft
OS descriptor implementation, binding test, or evidence of Windows operation.

Source observations below refer to `drivers/usb/gadget/` in the archived
`third_party/tomtom-kernel/linux-cc70c3ea.tar.gz`, also inspected in the matching
local OpenTom source tree. They do not establish runtime behavior.

- `inode.c:1756` requests a high-speed probe, but `s3c24xx_udc.c:345`
  accepts only full speed. `gadgetfs-s3c-probe.patch` changes only this probe;
  it does not solve enumeration or create an application.
- `inode.c:1878` registers the normal driver inside the ep0 descriptor write;
  its file operations switch to event I/O only after registration returns.
  With host detect asserted, `s3c24xx_udc.c:385` waits in registration for
  SET_CONFIGURATION. GadgetFS handles device and configuration descriptors in
  kernel, but routes string descriptors and unrecognized vendor requests to
  userspace only after an ep0 event read sets `usermode_setup` (`inode.c:1026`,
  `1407`, `1480`). Earlier requests therefore stall. SET_CONFIGURATION signals
  the completion after the setup call (`s3c24xx_udc.c:1542`), even if that
  setup failed. The completion is allocated after the controller and IRQ are
  enabled, so timing and reconnect handling need review. These source observations alone do not establish the Windows request order or recovery from an early stall.
- The filesystem's endpoint files default to uid 0, gid 0, mode 0600;
  `default_uid`, `default_gid` and `default_perm` are module parameters
  (`inode.c:1945`). Access must be deliberately restricted to the gadget
  service; this does not establish Windows device-interface permissions.
- The controller defines `ep1out-bulk` and `ep2in-bulk` (`s3c24xx_udc.c:1744`)
  and FIFO sizes 8 for ep0 and 64 for data (`s3c24xx_udc.h:44`). GadgetFS
  endpoint setup uses a native-order tag 1 followed by the endpoint descriptor
  (`inode.c:750`). Its OUT reads can complete at short packets and the UDC
  discards excess bytes on overflow (`s3c24xx_udc.c:510`); a future protocol
  must handle partial transfers and bounded reassembly explicitly. Endpoint
  setup, flow control, zero-length packets and reconnect require separate runtime verification.

The experimental [Microsoft OS 1.0 descriptor model](ms_os_descriptors.py)
provides a WinUSB compatible ID and an interface GUID. Run
`python3 drivers/usb/test_ms_os_descriptors.py` for the offline request and
length checks. Corresponding descriptors are present in the experimental echo gadget below; later physical tests observed WinUSB binding. The fixture uses no device
VID/PID and does not install or bind a driver.

The descriptor request fields and WinUSB binding follow the
[Microsoft WinUSB device guidance](https://learn.microsoft.com/en-us/windows-hardware/drivers/usbcon/automatic-installation-of-winusb).

The experimental [framed transport](PROTOCOL.md) has Go and ARM C implementations connected to a temporary gadget and explicitly invoked experimental host path. The protocol guide records subsequent application traffic and reconnect trials.

## Echo prototype

The observations below describe individual experiments in order; limits stated for one trial do not preclude later tests.

The original echo mode exchanges small test packets between GadgetFS and a Windows WinUSB probe. The later multiplexed mode in the same program forwards application traffic.

- [echo_descriptors.c](echo_descriptors.c) supplies the full-speed interface and Microsoft OS 1.0 descriptors. The device and interface property requests accept device and interface recipients. A test compares the compiled C responses with the independently parsed Python model.
- [echo_gadget.c](echo_gadget.c) waits for connection before configuring the endpoints. The archived GadgetFS returns zero on a successful endpoint-configuration write, and its deferred configuration path leaves the original file operations in place. The prototype accounts for those behaviors. Its 64-byte worker echoes one transfer at a time. It exits on disconnect and must be restarted for a new session.
- [winusb_echo.c](winusb_echo.c) selects only the experimental interface GUID, requires an explicit matching VID/PID, sets a three-second pipe timeout, and checks payloads of 1–256 bytes. It writes and reads in 64-byte chunks to avoid deadlock with the single-worker device prototype.
- [gadgetfs-s3c-probe.patch](gadgetfs-s3c-probe.patch) changes the GadgetFS probe to full speed. [gadgetfs-s3c-registration.patch](gadgetfs-s3c-registration.patch) skips the controller's enumeration wait only for GadgetFS. [gadgetfs-early-setup.patch](gadgetfs-early-setup.patch) enables queuing of setup requests before registration returns. Other gadget drivers retain the original registration path.

The patched GadgetFS and controller modules compiled and linked offline using the prepared Linux 2.6.13-LeddaZ ARMv4 build metadata. The echo device compiled with the project's ARM compiler and the Windows probe cross-compiled for x64. Host tests exercised control descriptors, byte-stream echo and invalid requests.

An owner-authorized, temporary RAM-only test on the ONE v6 loaded the experimental modules. The Linux hub repeatedly detected a full-speed `1209:0001` device and its `FractureOS USB test` product string, but setting configuration 1 failed with error `-71` and the device disconnected. No bulk echo or Windows binding succeeded in this attempt. The experimental identity is for private testing only.

The timed restoration reloaded the original Ethernet gadget and controller, and the TomTom became reachable again. The device log repeatedly reported `read gadget events: Level 2 halted`. Source inspection suggests that a read for the next event can race an asynchronous control-IN reply and be interpreted as a request to stall it. [gadgetfs-ep0-completion.patch](gadgetfs-ep0-completion.patch) is an experimental attempt to wait for that reply to complete before reading again.

In a second temporary test with that patch, the Linux hub enumerated the full-speed device and no configuration error appeared in its kernel log before the cable was moved. Windows 11 detected `FractureOS USB test`, but reported device problem 28 (no driver installed); no WinUSB interface was present. Windows recorded `osvc=0000` for the test identity. No bulk transfers were tested in that attempt.

A third temporary test used the separately reserved private test identity `1209:0002`, for which the Windows USB flags key was absent beforehand. Windows recognized `USB\MS_COMP_WINUSB`, loaded Microsoft's inbox `winusb.inf` with problem code 0, and recorded the expected interface GUID. The x64 WinUSB probe successfully echoed payloads of 1, 31, 63, 64, 65, 128 and 256 bytes, then repeated all seven sizes ten times (70 successful checks in 473 ms). This confirms basic Windows-to-device transfers with the experimental gadget and driver. It is not FractureOS application traffic, a throughput benchmark, a reconnect or soak test, or a distributable USB identity. The earlier `1209:0001` Windows entry had a cached `osvc=0000`; this explains why it did not result in the same binding but does not establish how the cache entry arose.

A further temporary test exercised the new [Go WinUSB adapter](../../host/raw_usb_windows.go) on the same Windows x64 PC against the physical echo gadget. Nine runs each passed all seven payload sizes and closed a pending read. An initial attempt found that PnP reported the device before its interface was available; a later attempt succeeded, and the adapter now includes a bounded wait for interface registration. The Go multiplexer and application streams were not part of this echo test.

A subsequent test used the Go and C multiplexers to open two concurrent Telnet streams from the same Windows PC and read status from the running TomTom over each. It used temporary modules and the private test identity. The first attempt exposed a missing OpenTom library path; after fixing it, both streams passed. Automatic cleanup restored Ethernet but left GadgetFS mounted and the patched controller loaded. They were subsequently removed and the original controller restored, with normal device status confirmed. The launcher needs reliable cleanup before product use. Audio, video, file transfer, reconnect and the application UI were not tested over this transport. See [protocol and current limitations](PROTOCOL.md).

The later test used the shared app command handler and retried unmount during temporary launcher cleanup; it restored the original controller and Ethernet automatically. [run-test-gadget.sh](run-test-gadget.sh) preserves the test launcher's approach for development: it expects a private `/tmp/fracture-mux-<hex>` directory containing verified `controller.ko`, `gadgetfs.ko`, an `echo` binary built with multiplexing, and a `device-ip` file matching the current `usb0` IPv4 address. It switches away from Ethernet for up to three minutes and writes a `log` in that directory. Run detached with the existing device diagnostic launcher and restore/check the original modules and status afterward. On 2026-12-18 the generalized script ran a private physical reconnect test and restored Ethernet afterward; one immediate command attempt after reconnect failed before a later attempt passed. It is not an installer, production service, or independently verified recovery mechanism; abrupt termination of the launcher can prevent cleanup.

```sh
python3 drivers/usb/test_ms_os_descriptors.py
python3 drivers/usb/test_echo_descriptors.py
python3 drivers/usb/test_echo_gadget.py
```

Choose an appropriate authorized VID/PID for a controlled test. The code deliberately requires an explicit identity and does not reuse the existing CDC ECM identity. The existing Ethernet gadget and this prototype both need the single controller and cannot operate simultaneously on the current kernel.

For a private, in-house experiment, [pid.codes reserves `1209:0001` for testing](https://pid.codes/1209/0001/). This ID is shared and is not universally unique; it must not be used in distributed, sold or manufactured devices. A release needs its own appropriate USB identity.
