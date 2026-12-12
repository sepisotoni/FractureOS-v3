#!/usr/bin/env python3
"""Extract a graphic from an old TomTom TTBL image; never modifies its input.

Requires Pillow. Defaults identify the logo found in the owner's system image;
section numbers and image IDs are not guaranteed to match other versions.
"""
import argparse
import gzip
import struct
from pathlib import Path

from PIL import Image


def section(data, number):
    if data[:4] != b'TTBL':
        raise ValueError('not a TTBL image')
    pos = 4
    for index in range(number + 1):
        if pos + 8 > len(data):
            raise ValueError('truncated section header')
        size, address = struct.unpack_from('<II', data, pos)
        if size == 0 or size > len(data) - pos - 24:
            raise ValueError('missing or truncated section')
        payload = data[pos + 8:pos + 8 + size]
        pos += 8 + size + 16
    return address, payload


def decode(bundle, image_id):
    if len(bundle) < 512:
        raise ValueError('missing palette')
    palette = []
    for value, in struct.iter_unpack('<H', bundle[:512]):
        palette.extend((((value >> 11) & 31) * 255 // 31,
                        ((value >> 5) & 63) * 255 // 63,
                        (value & 31) * 255 // 31))
    pos = 512
    while pos + 8 <= len(bundle):
        size, ident = struct.unpack_from('>II', bundle, pos)
        if not size:
            break
        if size < 8 or size > len(bundle) - pos - 8:
            raise ValueError('invalid graphic record')
        record = bundle[pos + 8:pos + 8 + size]
        pos += 8 + size
        if ident != image_id:
            continue
        width, height = struct.unpack_from('>II', record)
        if not width or not height or width * height > 1000000:
            raise ValueError('invalid graphic dimensions')
        pixels = bytearray()
        cursor = 8
        while len(pixels) < width * height:
            if cursor >= len(record):
                raise ValueError('truncated RLE data')
            count = struct.unpack_from('b', record, cursor)[0]
            cursor += 1
            if count > 0:
                if cursor >= len(record):
                    raise ValueError('truncated RLE run')
                pixels.extend(record[cursor:cursor + 1] * count)
                cursor += 1
            elif count < 0:
                length = -count
                if cursor + length > len(record):
                    raise ValueError('truncated RLE literal')
                pixels.extend(record[cursor:cursor + length])
                cursor += length
            if len(pixels) > width * height:
                raise ValueError('RLE exceeds graphic dimensions')
        image = Image.frombytes('P', (width, height), bytes(pixels))
        image.putpalette(palette)
        return image.convert('RGB')
    raise ValueError(f'graphic ID {image_id} not found')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('system', type=Path)
    parser.add_argument('output', type=Path)
    parser.add_argument('--section', type=int, default=2)
    parser.add_argument('--image-id', type=lambda s: int(s, 0), default=0)
    args = parser.parse_args()
    if args.section < 0:
        parser.error('section must be nonnegative')
    if args.system.resolve() == args.output.resolve():
        parser.error('output must not overwrite input')
    address, payload = section(args.system.read_bytes(), args.section)
    if payload.startswith(b'\x1f\x8b'):
        payload = gzip.decompress(payload)
    image = decode(payload, args.image_id)
    image.save(args.output)
    print(f'section {args.section} at 0x{address:08x}, '
          f'image {args.image_id:#x}: {image.width}x{image.height} -> {args.output}')


if __name__ == '__main__':
    main()
