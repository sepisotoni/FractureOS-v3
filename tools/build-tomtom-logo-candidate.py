#!/usr/bin/env python3
"""Build a private, experimental 5.5001 logo-update candidate for review.

This prepares a TTBL file offline and never accesses a TomTom. It is pinned to
the investigated device snapshot and original system image. The candidate has
a synthetic newer version and is NOT a tested or approved installation method.
It can trigger a broad bootloader flash rewrite if placed on boot media.
"""
import argparse
import gzip
import hashlib
import importlib.util
import os
from pathlib import Path
import struct
import tempfile

import tomtom_gzip

SYSTEM_SHA256 = '8433d22f4a01fcb4a339170f9e3af03327a5de8ae7de8e513b0fe5b1d0da0999'
FLASH_SHA256 = 'e5422e45307f9ee60d5ab8b277dc025f984eb7f5ba9824922402416f6971394e'
VERSION = b'5.5002\0'


def load(name, filename):
    spec = importlib.util.spec_from_file_location(name, Path(__file__).with_name(filename))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def build(system, flash, record, signer):
    """Build and independently check a candidate in memory."""
    if hashlib.sha256(system).hexdigest() != SYSTEM_SHA256 or hashlib.sha256(flash).hexdigest() != FLASH_SHA256:
        raise ValueError('system or flash snapshot differs from the investigated device')
    parser = load('candidate_parser', 'inspect-ttbl.py')
    extractor = load('candidate_extractor', 'extract-tomtom-boot-logo.py')
    updater = load('candidate_updater', 'emulate-tomtom-updater-graphics.py')
    loader = load('candidate_loader', 'emulate-tomtom-ttbl-loader.py')
    simulator = load('candidate_simulator', 'emulate-tomtom-update-path.py')
    sections, trailer = parser.parse(system)
    if len(sections) != 8 or sections[0][0] != 0x31000000 or sections[1][0] != 0x31700000 or sections[2][0] != 0x31200000:
        raise ValueError('unexpected TTBL section layout')
    if len(record) != 4694 or record[:16] != flash[0x28201:0x28211]:
        raise ValueError('logo record does not match the installed layout')
    image = bytearray(sections[0][1])
    if len(image) != 0x40000 or image[0x3fff0:0x3fff7] != b'5.5001\0':
        raise ValueError('unexpected original bootloader version')
    image[0x3fff0:0x3fff7] = VERSION
    compressed = sections[2][1]
    graphics = gzip.decompress(compressed)
    if graphics[:512] != flash[0x28000:0x28200] or graphics[512:512 + len(record)] != flash[0x28201:0x28201 + len(record)]:
        raise ValueError('system logo or palette differs from flash snapshot')
    edited_graphics = graphics[:512] + record + graphics[512 + len(record):]
    extractor.decode(graphics[:512] + record, 0)
    edited_compressed = tomtom_gzip.recompress(compressed, edited_graphics)
    with tempfile.TemporaryDirectory(prefix='ttbl-candidate-') as tmp:
        directory = Path(tmp)
        for _, payload, sig in sections:
            if parser.legacy_signature(signer, payload, directory) != sig:
                raise ValueError('original section integrity mismatch')
        result = list(sections)
        result[0] = (sections[0][0], bytes(image), parser.legacy_signature(signer, image, directory))
        result[2] = (sections[2][0], edited_compressed, parser.legacy_signature(signer, edited_compressed, directory))
        candidate = b'TTBL' + b''.join(struct.pack('<II', len(payload), address) + payload + sig
                                       for address, payload, sig in result) + trailer
        parsed, parsed_trailer = parser.parse(candidate)
        if parsed != result or parsed_trailer != trailer:
            raise ValueError('candidate TTBL round trip failed')
        for _, payload, sig in parsed:
            if parser.legacy_signature(signer, payload, directory) != sig:
                raise ValueError('candidate section integrity mismatch')
    if loader.verify(flash, candidate) != (True, len(candidate), 8):
        raise ValueError('emulated bootloader parser rejected candidate')
    code = sections[1][1]
    if updater.decompress_graphics(code, edited_compressed, len(edited_graphics)) != edited_graphics:
        raise ValueError('emulated ARM decompression differs')
    modified_flash, erases, calls, updated = simulator.simulate(code, bytes(image), edited_compressed, flash, '5.5002')
    if not updated or erases != [0x8000, 0x10000, 0x20000, 0x30000] or calls != 114688:
        raise ValueError('unexpected emulated update path')
    expected = bytearray(flash)
    expected[0x28201:0x28201 + len(record)] = record
    expected[0x3fff0:0x3fff7] = VERSION
    if modified_flash != expected:
        raise ValueError('emulated flash differs outside expected logo and version')
    return candidate


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('system', type=Path)
    parser.add_argument('flash', type=Path)
    parser.add_argument('record', type=Path)
    parser.add_argument('signer', type=Path)
    parser.add_argument('output', type=Path)
    args = parser.parse_args()
    inputs = (args.system, args.flash, args.record, args.signer)
    if args.output.resolve() in [path.resolve() for path in inputs] or args.output.name.casefold() == 'system':
        parser.error('output must differ from inputs and must not be named system')
    candidate = build(args.system.read_bytes(), args.flash.read_bytes(), args.record.read_bytes(), args.signer.resolve())
    # Write and sync in the target directory, then atomically create the final
    # name without overwriting an existing candidate. A crash cannot expose a
    # partially written file under the requested name.
    fd, temporary = tempfile.mkstemp(prefix='.ttbl-candidate-', dir=args.output.parent)
    try:
        with os.fdopen(fd, 'wb') as file:
            file.write(candidate)
            file.flush()
            os.fsync(file.fileno())
        os.link(temporary, args.output)
    finally:
        os.unlink(temporary)
    print(f'Private experimental candidate: {args.output}; {len(candidate)} bytes; '
          f'sha256 {hashlib.sha256(candidate).hexdigest()}')
    print('Offline checks only. Do not put this file on boot media; it can rewrite the bootloader.')


if __name__ == '__main__':
    main()
