# FractureOS Developer Beta

This opt-in edition uses a separate GitHub tag prefixed with `dev-`. Published clients only offer numeric version tags. The Windows installer uses its own folder and Start menu group. Quit the normal tray before opening the beta because both use the same tray instance and companion settings. Back up your existing configuration before testing. To go back, quit the beta and reopen the normal companion. The companion installer includes optional drivers. Windows asks for administrator consent when you install one from Forwarding.

## Windows

Quit the current FractureOS tray, then run this in PowerShell to download and run the developer installer for your architecture.

```powershell
& {
    $env:FRACTURE_CHANNEL = 'developer'
    $env:FRACTURE_VERSION = 'v0.1.22.5'
    $script = Join-Path $env:TEMP 'fracture-dev-install.ps1'
    Invoke-WebRequest -UseBasicParsing 'https://raw.githubusercontent.com/sepisotoni/FractureOS-v3/dev-v0.1.22.5/install/install.ps1' -OutFile $script -ErrorAction Stop
    & ([scriptblock]::Create([IO.File]::ReadAllText($script)))
}
```

The dashboard opens one section at a time on the virtual 640×480 display. Use the fixed back button to return to the section list and scroll vertically within longer pages and **Win + Shift + Right Arrow** to move the window between displays. **Forwarding** contains Screen, Audio and Browser pairing. From Screen select **Existing second display** and choose **Install Virtual Display Driver…** to add the bundled vendor driver. After installing, use Windows Display settings to extend the desktop and refresh the source list. The existing FractureOS adapter has its own sharing mode when detected.

In Audio, **Install VB-CABLE…** runs the bundled VB-Audio installer. VB-CABLE is donationware and contributions are welcome. Reboot after installing, route an app to **CABLE Input** in Windows Volume Mixer and select it under Forwarding → Audio. [VB-Audio](https://www.vb-cable.com/)

Use **Apps → Browse add-ons…** to install the bundled Focus Timer or Dusk Palette, import a shared package file, or open the interactive preview. Package examples and publishing instructions are in the [Add-ons guide](ADD-ONS.md).

Windows setup contains the dashboard, renderer, Horizon assets, driver kit, ONE v6 wizard launcher and `fracture-hub.exe`. The device tools require Python 3.11+. They verify the matching portable ZIP when first requested. Extract the ZIP instead to work offline.

## Linux hub installer

```sh
curl -fsSL https://raw.githubusercontent.com/sepisotoni/FractureOS-v3/dev-v0.1.22.5/install/install.sh |
  env FRACTURE_CHANNEL=developer FRACTURE_VERSION=v0.1.22.5 sh
```

This runs the per-user installer and restarts an existing managed Linux hub. Stop your share first.

## Optional Windows hub

From the installed folder, run these commands in PowerShell. Use the device's actual USB Ethernet address in the first command.

```powershell
.\fracture-hub.exe init 192.168.101.115 127.0.0.1:47841
.\fracture-hub.exe serve
```

This is a foreground Go server. Ctrl+C stops it. Running the executable without arguments also starts the server. Its settings and keys live in `%APPDATA%\fracture-v3-hub`. In a second terminal run `.\fracture-hub.exe pair-info` privately. Use Connection → Windows or Linux hub and the advanced settings to enter its URL, fingerprint and token. Never post that output. For another machine, bind to a specific private LAN address instead of loopback, restrict access to trusted peers and keep the device's Telnet port private. Start only one device hub. Interactive desktop and audio capture still need an appropriate Windows session. Windows Server has not been tested.

## Raw USB trial

Turn on Developer mode under **Connection → Developer settings** to see WinUSB controls.

The portable developer packages contain the ARM multiplexer, matching ONE v6 `controller.ko` and `gadgetfs.ko` modules, and the staging tool. Use them only with the ONE v6's matching OpenTom kernel. Windows uses its inbox WinUSB driver. The transport still uses an explicit test identity.

1. Stop audio and screen sharing. Keep the original USB Ethernet host available for recovery. Use an allocated VID/PID in hexadecimal form with a `0x` prefix.
2. Under Windows **Connection** select **WinUSB (experimental)** and enter the IDs. If you already have working direct USB Ethernet on that PC, **Prepare USB trial…** opens the staging console. Otherwise use `python3 tools/usb_trial.py VID PID` from the extracted developer package on the Linux host currently connected to the TomTom.
3. Confirm the trial, save the connection in Windows and move the cable if needed. The dashboard shows WinUSB connection status. The device stages files in RAM and attempts to restore Ethernet at the end of the timed test. Bring the cable back to the original host and verify Ethernet. A failed restore may require a reset.
4. Use Forwarding for screen, browser and Windows audio. Device updates require USB Ethernet. Select the original connection mode and save when you finish. A standalone Windows developer hub can still use `fracture-hub.exe serve-usb-experimental VID PID`.

## Device Developer menu prototype

The device build on the app-platform development branch adds **Settings → System → Developer**. Create a file named `fracture-dev.enable` at the root of the TomTom SD card, beside the `fracture-v3` directory, containing just `FRACTURE-DEV-V1`. This file opts in to the menu. Package and firmware trust use their own checks.

With the matching device code and USB trial files, prepare the trial over USB Ethernet in the usual way. Choose `MENU` at the staging prompt or pass `--arm-device-menu` to `tools/usb_trial.py`. When the device menu shows **Start WinUSB trial**, select it using the power button. A staged trial expires after five minutes if you leave it idle. An active trial lasts three minutes. Choose **Return to Ethernet** to end it early. Removing the marker also ends a menu-initiated trial. The watchdog attempts Ethernet restoration, and the menu requests a restart if that check fails.

The menu and launcher state changes have renderer and simulated controller coverage. Module swaps and restoration still need validation on the physical ONE v6.

## ONE v6 storage setup

Use a spare copy of the storage, mounted offline. Run **ONE v6 storage setup** or `python3 tools/card_setup.py --wizard` from the portable package. Passing just the volume path to the Python command inspects it without writing. A stock conversion requires your own working ONE v6 OpenTom build with `build/ttsystem` and `opentom_dist`. This replaces the storage boot image on the target. The original device's separate boot flash is never written. Keep the original card, a full private backup and independent recovery media. A pending root `system` file blocks setup. Do not boot a candidate with that file present.

The wizard checks the hardware marker, offers the bundled version only when newer, asks for a new backup location outside the device and verifies the copies before activation. Existing FractureOS settings, device IP and previous application remain available. It cannot identify arbitrary older forks. Cancel if the detected installation is unexpected. If preparation fails, restore the original backup to the spare media before trying to boot. A successful readback does not establish physical boot or power-loss recovery. For a raw FAT image of an existing OpenTom installation, see PORTABLE-IMAGE.md.

For a running FractureOS device use **Updates → Update TomTom** with the matching hub. The host and device are separate updates. The companion installer never automatically converts a stock TomTom.

## Latest TomTom beta in the .6 development build

Open **Updates → Latest TomTom beta…** in the Windows companion, or **System → Updates → Latest TomTom beta…** in the web dashboard. The button checks the running TomTom version and shows the published beta version. Cancel there to keep the current installation. If the TomTom already runs that version or a newer one, the check ends without downloading a package.

Use direct USB Ethernet or a paired Linux or Windows hub with the new update handler. Stop screen and audio sharing before confirming. The connected host downloads the selected release, verifies its SHA-256, and runs the included TomTom application deployer with the selected version pinned. The deployer verifies the staged files and reports activation. The web dashboard can resume progress after reloading the same tab. The companion's normal app update channel stays separate.

In the published .5 Windows companion, **Updates → Update TomTom** installs the device software matching .5. The latest-beta button is part of the development branch.
