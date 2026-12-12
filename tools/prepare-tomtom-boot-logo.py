#!/usr/bin/env python3
"""Preview an edited boot graphic in the old TomTom palette/RLE format.

Produces a PNG preview and a standalone graphic record for offline research.
It does not modify, package, sign, or install any firmware or flash image.
The input system file must match the device being researched. Requires Pillow.
"""
import argparse
import gzip
import importlib.util
import struct
from pathlib import Path

from PIL import Image


def load_extractor():
    path = Path(__file__).with_name('extract-tomtom-boot-logo.py')
    spec = importlib.util.spec_from_file_location('boot_logo_extractor', path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def encode_rle(pixels):
    """Encode the bootloader's signed-byte repeat/literal format."""
    out = bytearray()
    i = 0
    while i < len(pixels):
        run = 1
        while i + run < len(pixels) and run < 127 and pixels[i + run] == pixels[i]:
            run += 1
        if run >= 3:
            out.extend((run, pixels[i]))
            i += run
            continue
        start = i
        i += run
        while i < len(pixels) and i - start < 127:
            run = 1
            while i + run < len(pixels) and run < 3 and pixels[i + run] == pixels[i]:
                run += 1
            if run >= 3:
                break
            i += min(run, 127 - (i - start))
        count = i - start
        out.append(256 - count)
        out.extend(pixels[start:i])
    return bytes(out)


def record_body_size(bundle, image_id):
    position = 512
    while position + 8 <= len(bundle):
        size, ident = struct.unpack_from('>II', bundle, position)
        if not size:
            break
        if size < 8 or position + 8 + size > len(bundle):
            raise ValueError('invalid graphic record')
        if ident == image_id:
            return size
        position += 8 + size
    raise ValueError(f'graphic ID {image_id} not found')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('system', type=Path)
    parser.add_argument('picture', type=Path)
    parser.add_argument('preview', type=Path, help='output PNG preview')
    parser.add_argument('record', type=Path, help='output standalone record, never a flash image')
    args = parser.parse_args()
    paths = [p.resolve() for p in (args.system, args.picture, args.preview, args.record)]
    if len(set(paths)) != len(paths):
        parser.error('input and output paths must all differ')

    extractor = load_extractor()
    _, compressed = extractor.section(args.system.read_bytes(), 2)
    bundle = gzip.decompress(compressed)
    original = extractor.decode(bundle, 0)
    with Image.open(args.picture) as source:
        picture = source.convert('RGB')
    if picture.size != original.size:
        parser.error(f'picture must be {original.width}x{original.height}, got {picture.size}')
    palette = []
    for value, in struct.iter_unpack('<H', bundle[:512]):
        palette.extend((((value >> 11) & 31) * 255 // 31,
                        ((value >> 5) & 63) * 255 // 63,
                        (value & 31) * 255 // 31))
    palette_image = Image.new('P', (1, 1))
    palette_image.putpalette(palette)
    indexed = picture.quantize(palette=palette_image, dither=Image.Dither.NONE)
    body = struct.pack('>II', *picture.size) + encode_rle(indexed.tobytes())
    original_body_size = record_body_size(bundle, 0)
    if len(body) > original_body_size:
        parser.error(f'encoded graphic needs {len(body) + 8} bytes; '
                     f'original record has only {original_body_size + 8}')
    # The renderer stops when width * height pixels are decoded. Unconsumed
    # bytes keep the next record's position unchanged in an offline layout.
    body += bytes(original_body_size - len(body))
    record = struct.pack('>II', len(body), 0) + body
    # Verify using the independent decoder used for the original readback.
    decoded = extractor.decode(bundle[:512] + record, 0)
    if decoded.tobytes() != indexed.convert('RGB').tobytes():
        raise ValueError('encoded graphic failed its decode round trip')
    decoded.save(args.preview, format='PNG')
    args.record.write_bytes(record)
    print(f'preview {args.preview}; fixed-size standalone record {len(record)} bytes; '
          'no firmware image created')


if __name__ == '__main__':
    main()
