#!/usr/bin/env python3
"""Install or update an offline, mounted ONE v6 volume. Never access boot flash."""

import argparse
import hashlib
import importlib.util
import ipaddress
import os
from pathlib import Path
import re
import shutil
import stat
import sys
import tempfile

ROOT = Path(__file__).resolve().parent.parent
spec = importlib.util.spec_from_file_location(
    "images", ROOT / "tools/make-portable-image.py"
)
images = importlib.util.module_from_spec(spec)
spec.loader.exec_module(images)
VERSION = images.deploy.VERSION
SLOT = re.compile(r"v(\d+\.\d+\.\d+(?:\.\d+)?)(?:-[A-Za-z0-9._-]{1,32})?")


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def regular_tree(root):
    # Refuse symlinks, junctions and device nodes, including within backups.
    for base, dirs, files in os.walk(root, onerror=raise_io):
        for name in dirs + files:
            item = Path(base) / name
            info = item.lstat()
            if getattr(
                info, "st_file_attributes", 0
            ) & stat.FILE_ATTRIBUTE_REPARSE_POINT or not (
                stat.S_ISREG(info.st_mode) or stat.S_ISDIR(info.st_mode)
            ):
                raise ValueError("Unsafe entry: " + str(item))
            if stat.S_ISREG(info.st_mode):
                yield item.relative_to(root)


def raise_io(exc):
    raise exc


def copy_verified(src, dst):
    src, dst = Path(src), Path(dst)
    dst.parent.mkdir(parents=True, exist_ok=True)
    with src.open("rb") as source, dst.open("xb") as target:
        shutil.copyfileobj(source, target)
        target.flush()
        os.fsync(target.fileno())
    if digest(src) != digest(dst):
        raise OSError("Readback failed for " + str(dst))
    return str(dst)


def checked_kernel(path):
    sections, _ = images.ttbl.parse(path.read_bytes())
    if [s[0] for s in sections] != [0x31000000, 0x31700000] or not all(
        s[1] for s in sections
    ):
        raise ValueError("Expected the two-section ONE v6 OpenTom image")


def number(version):
    parts = [int(x) for x in SLOT.fullmatch(version)[1].split(".")]
    return tuple(parts + [0] * (4 - len(parts)))


def inspect(root):
    if (
        not root.is_dir()
        or not (root / "ttsystem").is_file()
        or not (root / "ttsystem").stat().st_size
    ):
        raise ValueError("Choose the root of the ONE v6 volume containing ttsystem")
    names = {p.name.casefold(): p for p in root.iterdir()}
    bif = names.get("ttgo.bif")
    if not bif or not re.search(
        r"^DeviceVersionHW=ONE \(v6\)\s*$", bif.read_text("latin1"), re.M
    ):
        raise ValueError(
            "Missing or unsupported ttgo.bif hardware identity. ONE (v6) only"
        )
    app = root / "fracture-v3"
    startup = root / "opentom/start.sh"
    if "opentom" not in names and "fracture-v3" not in names:
        return "install", ""
    checked_kernel(root / "ttsystem")
    start = startup.read_bytes()
    if not start.strip():
        raise ValueError("OpenTom startup is empty")
    if b"FRACTURE_V3_BOOT_ENTRY" not in start:
        if "fracture-v3" in names:
            raise ValueError(
                "Unrecognized existing installation. Inspect the saved startup first"
            )
        return "install-opentom", ""
    current = (app / "current").read_text("ascii").strip()
    if (
        not SLOT.fullmatch(current)
        or not (app / "releases" / current / "fracture-device").is_file()
        or not (app / "stock-start.sh").read_bytes().strip()
        or (app / "disabled").exists()
    ):
        raise ValueError(
            "Incomplete or disabled FractureOS installation. Restore it before updating"
        )
    ipaddress.IPv4Address((app / "device-ip").read_text().strip())
    return ("update" if number(current) < number(VERSION) else "current"), current


def run(root, sdk=None, backup=None, confirm=input, package=ROOT):
    root = root.resolve(strict=True)
    files = list(regular_tree(root))
    mode, current = inspect(root)
    print("ONE v6 ·", mode, current, "· bundled release", VERSION)
    if mode == "current":
        print("Already current or newer. No changes.")
        return
    if backup is None:
        print(
            "Inspection only. Supply --backup with a new folder outside the device to continue."
        )
        return
    backup = backup.resolve()
    if (
        backup.exists()
        or backup.is_relative_to(root)
        or package.resolve().is_relative_to(root)
    ):
        raise ValueError("Use a new backup path and a package outside the TomTom")
    if any(p.name.casefold() == "system" for p in root.iterdir()):
        raise ValueError(
            "Pending bootloader file system. Archive it separately and remove it from the working copy before setup"
        )
    payload = images.assets(package)
    scripts = package / "device/scripts"
    if not all(
        (scripts / name).is_file() for name in ["boot.sh", "control.sh", "entry.sh"]
    ):
        raise ValueError("Missing startup scripts")
    app = root / "fracture-v3"
    destination = app / "releases" / VERSION
    if destination.exists():
        raise ValueError("Destination slot already exists. Inspect it before retrying")
    required = sum(p.stat().st_size for p in payload.values()) + 2 * 1024 * 1024
    if mode == "install":
        if sdk is None:
            raise ValueError(
                "Stock ONE v6 requires --opentom with your compatible built OpenTom directory"
            )
        sdk = sdk.resolve(strict=True)
        if sdk.is_relative_to(root):
            raise ValueError("Use an OpenTom source outside the TomTom")
        kernel = sdk / "build/ttsystem"
        checked_kernel(kernel)
        dist = sdk / "opentom_dist"
        if (
            not (dist / "start.sh").read_bytes().strip()
            or not (dist / "lib/libc.so.6").is_file()
        ):
            raise ValueError("Incomplete OpenTom distribution")
        required += kernel.stat().st_size + sum(
            (dist / f).stat().st_size for f in regular_tree(dist)
        )
        print(
            "Stock conversion replaces the SD ttsystem and adds OpenTom. Boot and physical recovery are unverified."
        )
    if shutil.disk_usage(root).free < required:
        raise ValueError("Insufficient staging space on device")
    if (
        confirm("Type " + mode.upper() + " to back up and continue: ").strip()
        != mode.upper()
    ):
        print("Cancelled")
        return
    backup.mkdir(mode=0o700, parents=True)
    print("Saving verified private backup to", backup)
    shutil.copytree(root, backup / "original", copy_function=copy_verified)
    if any(
        digest(root / f) != digest(backup / "original" / f) for f in files
    ) or inspect(root) != (mode, current):
        raise ValueError("Source changed during backup")
    with tempfile.TemporaryDirectory(dir=root, prefix="fracture-stage-") as temp:
        stage = Path(temp)
        for name, src in payload.items():
            copy_verified(src, stage / "slot" / name)
        for name in ("boot.sh", "control.sh", "entry.sh"):
            copy_verified(scripts / name, stage / name)
        if mode == "install":
            shutil.copytree(dist, stage / "opentom", copy_function=copy_verified)
            copy_verified(kernel, stage / "ttsystem")
            checked_kernel(stage / "ttsystem")
        (app / "releases").mkdir(parents=True, exist_ok=True)
        if not current:
            original = (stage if mode == "install" else root) / "opentom/start.sh"
            copy_verified(original, app / "stock-start.sh")
        (stage / "slot").rename(destination)
        for name in ("control.sh", "boot.sh"):
            os.replace(stage / name, app / name)

        def marker(name, value):
            with (stage / name).open("xb") as out:
                out.write((value + "\n").encode("ascii"))
                out.flush()
                os.fsync(out.fileno())
            os.replace(stage / name, app / name)

        if current:
            marker("previous", current)
        else:
            marker("device-ip", "192.168.101.115")
        if mode == "install":
            (stage / "opentom").rename(root / "opentom")
        os.replace(stage / "entry.sh", root / "opentom/start.sh")
        marker("current", VERSION)
        # Activate a stock conversion last, after the application is complete.
        if mode == "install":
            os.replace(stage / "ttsystem", root / "ttsystem")
    if inspect(root) != ("current", VERSION):
        raise RuntimeError("Activation readback failed. Restore the backup before boot")
    print(
        "Verified",
        VERSION,
        "on storage. Safely eject before booting. Keep the backup private.",
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("volume", type=Path, nargs="?")
    parser.add_argument("--wizard", action="store_true")
    parser.add_argument(
        "--opentom",
        type=Path,
        help="Owner-supplied build with build/ttsystem and opentom_dist",
    )
    parser.add_argument(
        "--backup",
        type=Path,
        help="New private backup folder. Omit for inspection only",
    )
    args = parser.parse_args()
    try:
        if args.wizard:
            print("Developer beta · ONE v6 mounted storage setup")
            print(
                "Use an offline working copy or spare card. Do not use a live network share."
            )
            volume = (
                input("TomTom root folder or drive (for example E:\\): ")
                .strip()
                .strip('"')
            )
            if not volume:
                return
            args.volume = Path(volume)
            mode, current = inspect(args.volume)
            print("Detected", mode, current, "· package", VERSION)
            if mode == "current":
                print("Already up to date or newer.")
                return
            if mode == "install":
                args.opentom = Path(
                    input("Compatible OpenTom build folder: ").strip().strip('"')
                )
            target = (
                input("New backup folder on this PC (blank cancels): ")
                .strip()
                .strip('"')
            )
            if not target:
                return
            args.backup = Path(target)
        if args.volume is None:
            parser.error("Supply a volume or --wizard")
        run(args.volume, args.opentom, args.backup)
    except (EOFError, OSError, ValueError, RuntimeError) as exc:
        sys.exit("Setup stopped. Check the backup before booting. " + str(exc))


if __name__ == "__main__":
    main()
