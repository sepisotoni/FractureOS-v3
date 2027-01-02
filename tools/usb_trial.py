#!/usr/bin/env python3
"""Stage a three-minute WinUSB trial on the ONE v6 over trusted USB Ethernet."""

import argparse
import hashlib
import ipaddress
import json
from pathlib import Path
import re
import secrets
import tempfile

from tomtom import TomTom

ROOT = Path(__file__).resolve().parent.parent


def usb_id(value):
    if not re.fullmatch(r"0x[0-9a-fA-F]{4}", value) or not int(value, 16):
        raise argparse.ArgumentTypeError("Supply your nonzero USB ID in 0xhhhh form")
    return value


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("vendor", type=usb_id)
    parser.add_argument("product", type=usb_id)
    parser.add_argument("--host", type=ipaddress.IPv4Address, default="192.168.101.115")
    parser.add_argument("--arm-device-menu", action="store_true",
                        help="Prepare the trial and wait for Start WinUSB trial in TomTom Settings")
    args = parser.parse_args()
    host = str(args.host)
    if not args.host.is_private or args.host.is_loopback:
        parser.error("Use the local USB Ethernet device address")
    folder = ROOT / "build/usb-beta"
    app = "/mnt/sdcard/fracture-v3"
    with tempfile.TemporaryDirectory() as directory, TomTom(host, timeout=30) as device:
        temp = Path(directory)
        identity = device.checked("uname -r; cat /proc/barcelona/usbname")
        if "2.6.13-LeddaZ" not in identity or "ONE (v6)" not in identity:
            parser.error("Requires a ONE v6 running the matching OpenTom kernel")
        status = json.loads(device.checked("/bin/sh " + app + "/control.sh status"))
        if status.get("mirror_active", True) or status.get("audio_active", True):
            parser.error(
                "Use the beta device app and stop audio and screen sharing first"
            )
        menu_ready = status.get("usb_menu_supported", False) and device.checked(
            "cat /mnt/sdcard/fracture-dev.enable 2>/dev/null || :"
        ).strip() == "FRACTURE-DEV-V1"
        if args.arm_device_menu and not menu_ready:
            parser.error("Install the device build with Developer settings and add its card marker first")
        slot = device.checked("cat " + app + "/current").strip()
        if not re.fullmatch(r"v[0-9]+[.0-9a-zA-Z_-]*", slot):
            parser.error("Invalid release slot")
        probe = app + "/releases/" + slot + "/platform-probe"
        address = temp / "device-ip"
        address.write_text(host + "\n", encoding="ascii")
        paths = {
            "device-ip": address,
            "run.sh": ROOT / "drivers/usb/run-test-gadget.sh",
        }
        paths.update(
            {name: folder / name for name in ("echo", "controller.ko", "gadgetfs.ko")}
        )
        for path in paths.values():
            if not path.is_file():
                parser.error("Missing trial file " + str(path))
        print(
            "This briefly removes USB Ethernet. A failed restore can require a reset."
        )
        prompt = "Type USB to switch for up to three minutes"
        if menu_ready and not args.arm_device_menu:
            prompt += ", or MENU to start later from the TomTom"
        choice = input(prompt + ": ").strip()
        if choice == "MENU" and menu_ready:
            args.arm_device_menu = True
        elif choice != "USB":
            return
        stage = "/tmp/fracture-mux-" + secrets.token_hex(6)
        device.checked("mkdir -m 700 " + stage)
        for name, path in paths.items():
            remote = stage + "/" + name
            device.upload(path, remote)
            if (
                device.download(remote, temp / (name + ".check"), probe)
                != hashlib.sha256(path.read_bytes()).hexdigest()
            ):
                raise RuntimeError("Readback failed before USB switch")
        device.checked("chmod 700 " + stage + "/echo")
        # The launcher owns cleanup after Ethernet goes away.
        wait_flag = " --wait-for-menu" if args.arm_device_menu else ""
        device.checked(
            f"( trap '' HUP; /bin/sh {stage}/run.sh {stage} {args.vendor} {args.product}{wait_flag} </dev/null >{stage}/startlog 2>&1 ) & echo $!"
        )
        if args.arm_device_menu:
            print("Select Settings → System → Developer → Start WinUSB trial on the TomTom within five minutes.")
        else:
            print("Switch scheduled in ten seconds.")
        print("Device log", stage + "/log")


if __name__ == "__main__":
    main()
