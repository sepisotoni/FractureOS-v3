#!/usr/bin/env python3
"""Inspect a private TomTom ONE v6 flash snapshot and optional logo record.

Read-only analysis for the investigated 5.5001 layout. It never writes a flash
image or connects to the device. This is not evidence that flashing is safe.
"""
import argparse
import hashlib
import importlib.util
import struct
from pathlib import Path

FLASH_SIZE = 0x80000
PALETTE = 0x28000
TABLE = 0x28201
TABLE_LIMIT = 0x40000
ERASE_SIZE = 0x10000


def entries(data):
    pos = TABLE
    found = []
    while pos + 8 <= TABLE_LIMIT:
        size, ident = struct.unpack_from('>II', data, pos)
        if not size:
            return found
        if size < 8 or pos + 8 + size > TABLE_LIMIT:
            raise ValueError(f'invalid graphics record at 0x{pos:x}')
        width, height = struct.unpack_from('>II', data, pos + 8)
        if not width or not height or width * height > 1000000:
            raise ValueError(f'invalid dimensions for graphic {ident:#x}')
        found.append((ident, pos, size + 8, width, height))
        pos += size + 8
    raise ValueError('graphics table has no terminator')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('snapshot', type=Path, help='private read-only 512 KiB flash copy')
    parser.add_argument('--record', type=Path, help='optional standalone logo record for comparison')
    args = parser.parse_args()
    data = args.snapshot.read_bytes()
    if len(data) != FLASH_SIZE:
        parser.error(f'expected {FLASH_SIZE} bytes, got {len(data)}')
    records = entries(data)
    if not records or records[0][0] != 0:
        parser.error('expected image ID 0 at the start of the flash table')
    ids = [r[0] for r in records]
    if len(ids) != len(set(ids)):
        parser.error('duplicate image IDs')
    print(f'snapshot: {len(data)} bytes; sha256 {hashlib.sha256(data).hexdigest()}')
    print(f'graphics: {len(records)}; image IDs: ' + ', '.join(hex(i) for i in ids))
    ident, start, size, width, height = records[0]
    print(f'logo: offset 0x{start:x}; {size} bytes; {width}x{height}')
    if args.record:
        replacement = args.record.read_bytes()
        if len(replacement) != size or struct.unpack_from('>II', replacement) != (size - 8, ident):
            parser.error('replacement must preserve logo ID and exact record length')
        if struct.unpack_from('>II', replacement, 8) != (width, height):
            parser.error('replacement dimensions must match installed graphic')
        # Reuse the extractor to check RLE bounds without producing an image.
        spec = importlib.util.spec_from_file_location('boot_logo_extract',
                    Path(__file__).with_name('extract-tomtom-boot-logo.py'))
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        module.decode(data[PALETTE:PALETTE + 512] + replacement, 0)
        original = data[start:start + size]
        changed = sum(a != b for a, b in zip(original, replacement))
        set_bits = sum(bool((~a) & b & 0xff) for a, b in zip(original, replacement))
        print(f'replacement: {changed} changed bytes; {set_bits} require 0-to-1 transitions')
        block = start // ERASE_SIZE * ERASE_SIZE
        print(f'reported 64 KiB erase block: 0x{block:05x}–0x{block + ERASE_SIZE - 1:05x}')
        print('offline comparison only; no erase, write, or recovery has been tested')


if __name__ == '__main__':
    main()
