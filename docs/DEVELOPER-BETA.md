# FractureOS Developer Beta

This opt-in edition uses a separate GitHub tag prefixed with `dev-`. Published clients only offer numeric version tags. The Windows installer uses its own folder and Start menu group. Quit the normal tray before opening the beta because both use the same tray instance and companion settings. Back up your existing configuration before testing. To go back, quit the beta and reopen the normal companion. The beta does not change Secure Boot or install a driver.

## Windows

[Download the manual prerelease](https://github.com/sepisotoni/FractureOS-v3/releases/tag/dev-v0.1.22). On Windows x64, quit the tray app and run the following in PowerShell.

```powershell
$setup = Join-Path $env:TEMP 'fracture-v0.1.22-windows-amd64-setup.exe'
Invoke-WebRequest -UseBasicParsing 'https://github.com/sepisotoni/FractureOS-v3/releases/download/dev-v0.1.22/fracture-v0.1.22-windows-amd64-setup.exe' -OutFile $setup -ErrorAction Stop
if ((Get-FileHash -Algorithm SHA256 -LiteralPath $setup).Hash -ne '5f37d1cd7e3e81686485ffe6ceb962dd03d7f2ab215c7a0c16e2150f45d31965') { throw 'Installer checksum mismatch' }
Start-Process -FilePath $setup -Wait
```

On ARM64 use the ARM64 installer and its own entry in `SHA256SUMS`.

Windows setup contains the dashboard, renderer, Horizon assets, ONE v6 wizard launcher and the console program `fracture-hub.exe`. TomTom installation and updates require Python 3.11+. The installed companion downloads the matching portable ZIP on demand and verifies its published SHA-256. Extract the portable ZIP instead for offline use. The dashboard's Update button cannot install this edition.

Choose **Home → Quick settings** or shrink the window to see brightness, automatic light, alerts and profiles. Enlarge the window to return to the editor. Win + Shift + Right Arrow can move the small window to an extended desktop. The driver exposes a 640×480 monitor scaled to the TomTom panel. Automatic light uses the Horizon scene and treats the brightness setting as a ceiling.

## Optional Windows hub

From the installed folder, run these commands in PowerShell. Use the device's actual USB Ethernet address in the first command.

```powershell
.\fracture-hub.exe init 192.168.101.115 127.0.0.1:47841
.\fracture-hub.exe serve
```

This is a foreground Go server. Ctrl+C stops it. Running the executable without arguments also starts the server. Its settings and keys live in `%APPDATA%\fracture-v3-hub`. In a second terminal run `.\fracture-hub.exe pair-info` privately. Use Connection → Windows or Linux hub and the advanced settings to enter its URL, fingerprint and token. Never post that output. For another machine, bind to a specific private LAN address instead of loopback, restrict access to trusted peers and keep the device's Telnet port private. Start only one device hub. Interactive desktop and audio capture still need an appropriate Windows session. Windows Server has not been tested.

## Raw USB trial

The [ONE v6 module archive](https://github.com/sepisotoni/FractureOS-v3/releases/download/dev-v0.1.22/fracture-v0.1.22-one-v6-usb-modules.zip) includes the kernel sources and build notes. Verify its hash against `SHA256SUMS` and extract its `build/usb-beta` directory into the matching portable package. Keep the portable package’s `echo` executable.

This is an explicit developer transport. Normal Direct USB still expects the Ethernet gadget. The driver source ZIP contains both Windows driver projects, build instructions, GadgetFS patches and transport sources. The portable packages contain the ARM multiplexer and staging tool. They require separate matching `controller.ko` and `gadgetfs.ko` in `build/usb-beta` for the ONE v6's 2.6.13-LeddaZ kernel. Use only modules you have verified against that kernel. No private test ID, driver certificate, bootloader or full OpenTom image is installed.

1. Stop audio and screen sharing. Have a recovery plan for USB Ethernet. Use only an allocated pair of IDs in hexadecimal form with a 0x prefix. Keep both ends on the same pair.
2. On Windows run `fracture-hub.exe serve-usb-experimental VID PID` instead of the ordinary serve command. Pair the dashboard to that hub. WinUSB and the optional extended display adapter are separate.
3. From the extracted package on the trusted Ethernet host, run `python3 tools/usb_trial.py VID PID` with the beta device app running. Confirm only when ready to lose Ethernet. The device stages files in RAM, waits ten seconds and attempts to restore Ethernet after at most three minutes of test time. Move the cable to Windows for the trial. Return it to the original host afterward and check status. A failed restoration may require a reset.
4. The session carries commands, preview, files, screen and audio. Firmware and application updates over raw USB remain disabled. Reconnect, audio timing and sustained transfer are experimental. Use the Ethernet path for ordinary use and updates.

## ONE v6 storage setup

Use a spare copy of the storage, mounted offline. Run **ONE v6 storage setup** or `python3 tools/card_setup.py --wizard` from the portable package. Passing just the volume path to the Python command inspects it without writing. A stock conversion requires your own working ONE v6 OpenTom build with `build/ttsystem` and `opentom_dist`. This replaces the storage boot image on the target. The original device's separate boot flash is never written. Keep the original card, a full private backup and independent recovery media. A pending root `system` file blocks setup. Do not boot a candidate with that file present.

The wizard checks the hardware marker, offers the bundled version only when newer, asks for a new backup location outside the device and verifies the copies before activation. Existing FractureOS settings, device IP and previous application remain available. It cannot identify arbitrary older forks. Cancel if the detected installation is unexpected. If preparation fails, restore the original backup to the spare media before trying to boot. A successful readback does not establish physical boot or power-loss recovery. For a raw FAT image of an existing OpenTom installation, see PORTABLE-IMAGE.md.

For a running FractureOS device use **Updates → Update TomTom** with the matching hub. The host and device are separate updates. The companion installer never automatically converts a stock TomTom.
