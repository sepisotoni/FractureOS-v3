#!/usr/bin/env python3
"""Inspect TTBL sections and optionally verify their legacy integrity values.

Verification uses the locally supplied OpenTom mkttimage program. This tool
never writes its input or creates an installable image. The old format uses a
publicly known symmetric key; a match does not prove authenticity
or safe installation.
"""
import argparse
import hashlib
import struct
import subprocess
import tempfile
from pathlib import Path


def parse(data):
    if data[:4] != b'TTBL':
        raise ValueError('missing TTBL header')
    pos = 4
    entries = []
    while True:
        if pos + 12 > len(data):
            raise ValueError('missing or truncated trailer')
        size, address = struct.unpack_from('<II', data, pos)
        if not size:
            if len(data) != pos + 12:
                raise ValueError('unexpected bytes after trailer')
            return entries, data[pos:]
        if size > len(data) - pos - 24:
            raise ValueError('truncated section')
        payload = data[pos + 8:pos + 8 + size]
        sig = data[pos + 8 + size:pos + 24 + size]
        entries.append((address, payload, sig))
        pos += size + 24


def legacy_signature(signer, payload, directory):
    first, second = directory / 'payload', directory / 'placeholder'
    first.write_bytes(payload)
    second.write_bytes(b'verification placeholder')
    result = subprocess.run([str(signer), str(first), str(second)],
                            check=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    expected, _ = parse(result.stdout)
    if len(expected) != 2 or expected[0][1] != payload:
        raise ValueError('signer returned an unexpected container')
    return expected[0][2]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('image', type=Path)
    parser.add_argument('--signer', type=Path,
                        help='path to the existing OpenTom mkttimage executable')
    args = parser.parse_args()
    data = args.image.read_bytes()
    entries, trailer = parse(data)
    print(f'{args.image}: {len(entries)} sections; sha256 {hashlib.sha256(data).hexdigest()}')
    valid = True
    with tempfile.TemporaryDirectory(prefix='ttbl-inspect-') as temp:
        for index, (address, payload, signature) in enumerate(entries):
            status = 'not checked'
            if args.signer:
                matches = legacy_signature(args.signer.resolve(), payload, Path(temp)) == signature
                valid &= matches
                status = 'match' if matches else 'MISMATCH'
            print(f'{index}: address 0x{address:08x}; {len(payload)} bytes; integrity {status}')
    print(f'trailer {trailer.hex()}')
    if not valid:
        raise SystemExit(1)


if __name__ == '__main__':
    main()
