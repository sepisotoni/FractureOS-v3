#!/usr/bin/env python3
"""Prepare pinned, redistributable driver files for Windows packages."""

import hashlib
import io
from pathlib import Path
from urllib.request import Request, urlopen
import zipfile

DISPLAY = "https://github.com/VirtualDrivers/Virtual-Display-Driver/releases/download/26.12.3/"
LICENSE = "https://raw.githubusercontent.com/VirtualDrivers/Virtual-Display-Driver/baae153a41ab5f2fae47a29268456116ecc12599/LICENSE"
AUDIO = "https://download.vb-audio.com/Download_CABLE/VBCABLE_Driver_Pack46.zip"

def fetch(url, checksum):
    with urlopen(Request(url, headers={"User-Agent": "FractureOS build"}), timeout=60) as response:
        data = response.read(4 << 20)
    if hashlib.sha256(data).hexdigest() != checksum:
        raise ValueError(f"Unexpected content from {url}")
    return data


def main():
    audio = fetch(AUDIO, "bc44e8974191a5a2427d6c979e2dab08dbb09925f3f435dfa2f0ba3e45b6eb90")
    licence = fetch(LICENSE, "c2285c867ddc9b88f43b4f8fa2c77a9eec66207166c1217b37353a2ccd62ac03")
    for arch, asset, checksum in (
        ("amd64", "x64", "9238068c6288e05445381e7bfb111d71e1a554d44f5f9293d5156d181c83c066"),
        ("arm64", "ARM64", "7cab01391c58219fd37d04d01114a1f9b55241c321b3b0b074ffbaa3868c2274"),
    ):
        directory = Path(f"build/windows-{arch}/driver-kit")
        display = directory / "display"
        display.mkdir(parents=True, exist_ok=True)
        (directory / "VBCABLE_Driver_Pack46.zip").write_bytes(audio)
        (display / "LICENSE").write_bytes(licence)
        with zipfile.ZipFile(io.BytesIO(fetch(f"{DISPLAY}VirtualDisplayDriver-{asset}.Driver.Only.zip", checksum))) as archive:
            for name in ("MttVDD.inf", "MttVDD.cat", "MttVDD.dll", "vdd_settings.xml"):
                (display / name).write_bytes(archive.read(name))


if __name__ == "__main__":
    main()
