#!/usr/bin/env python3
"""Examine a hypothetical mute update in emulator RAM, without writing firmware."""
import argparse
import gzip
import hashlib
import importlib.util
from pathlib import Path
import sys
import zlib

import tomtom_gzip

HERE = Path(__file__).resolve().parent
EXPECTED_CODE_SHA = '30a3a0f84e8264d2a86fa8bdfae6eef912aded28f019b3ea527302a4e692fd0d'


def load(name, file):
    spec = importlib.util.spec_from_file_location(name, HERE / file)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def analyze(system, flash):
    if len(flash) != 0x80000:
        raise ValueError('unexpected flash size')
    inspect = load('mute_inspect', 'inspect-ttbl.py')
    sections, _ = inspect.parse(system)
    if len(sections) != 8 or sections[0][0] != 0x31000000 or sections[2][0] != 0x31200000:
        raise ValueError('unexpected system sections')
    image = bytearray(sections[0][1])
    if len(image) != 0x40000 or flash[0x3fff0:0x3fff7] != b'5.5002\0':
        raise ValueError('expected the observed 5.5002 device')
    region = flash[0xb000:0x28000]
    decoder = zlib.decompressobj(31)
    try:
        code = decoder.decompress(region)
    except zlib.error as exc:
        raise ValueError('invalid compressed bootloader') from exc
    if not decoder.eof or hashlib.sha256(code).hexdigest() != EXPECTED_CODE_SHA:
        raise ValueError('unexpected compressed bootloader')
    original = region[:len(region)-len(decoder.unused_data)]
    if any(byte != 0xff for byte in decoder.unused_data):
        raise ValueError('non-erased data follows compressed bootloader')
    if code[0x16c:0x170] != bytes.fromhex('761300eb'):
        raise ValueError('unexpected sound call')
    muted = code[:0x16c] + bytes.fromhex('0000a0e1') + code[0x170:]
    compressed = tomtom_gzip.recompress(original, muted)
    if len(compressed) > len(region):
        raise ValueError('edited bootloader does not fit in original region')
    image[0xb000:0x28000] = compressed + bytes([0xff]) * (len(region)-len(compressed))

    graphics = gzip.decompress(sections[2][1])
    if graphics[:512] != flash[0x28000:0x28200]:
        raise ValueError('palette differs from installed device')
    record_size = 4694
    if flash[0x28201:0x28211] != graphics[512:528]:
        raise ValueError('graphics header differs from installed device')
    edited_graphics = graphics[:512] + flash[0x28201:0x28201+record_size] + graphics[512+record_size:]
    packed_graphics = tomtom_gzip.recompress(sections[2][1], edited_graphics)
    simulator = load('mute_simulator', 'emulate-tomtom-update-path.py')
    result, erases, writes, changed = simulator.simulate(sections[1][1], image, packed_graphics, flash, '5.5003')
    expected = bytearray(flash)
    expected[0xb000:0x28000] = image[0xb000:0x28000]
    expected[0x3fff0:0x3fff7] = b'5.5003\0'
    if not changed or result != expected:
        raise ValueError('simulated update differs outside mute stream and version')
    print(f'Original gzip {len(original)} bytes, edited gzip {len(compressed)} bytes, capacity {len(region)} bytes')
    print(f'RAM-only updater simulation: {len(erases)} erase blocks and {writes} program calls')
    print('Decoded instruction change: one ARM call replaced by a no-op. Installed graphics preserved in simulated flash.')
    print('No firmware file written. Physical update, cold boot and recovery remain unverified.')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('system', type=Path)
    parser.add_argument('flash', type=Path)
    args = parser.parse_args()
    analyze(args.system.read_bytes(), args.flash.read_bytes())


if __name__ == '__main__':
    main()
