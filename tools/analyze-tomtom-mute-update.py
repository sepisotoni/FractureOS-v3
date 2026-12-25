#!/usr/bin/env python3
"""Simulate a startup mute offline. Optionally save a device-pinned review copy.

Never contacts a device. An exported candidate can rewrite boot flash if
activated as a system image. It has no proven physical recovery path.
"""
import argparse
import gzip
import hashlib
import importlib.util
import os
from pathlib import Path
import tempfile
import zlib

import tomtom_gzip

HERE = Path(__file__).resolve().parent
EXPECTED_CODE_SHA = '30a3a0f84e8264d2a86fa8bdfae6eef912aded28f019b3ea527302a4e692fd0d'
INSTALLED_SYSTEM_SHA = 'f8464046a8eaf3c3c18d41923d00ada22e7baf3b1286fd27d68fb97afcfca111'
INSTALLED_FLASH_SHA = '6581aa122557085bfa66c02eddc70f417c7d44296c1d7f2b2d80cd487e4a9ee3'
VERSION = '5.5003'


def load(name, file):
    spec = importlib.util.spec_from_file_location(name, HERE / file)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def check_boot_unpack(flash, expected):
    """Run the first-stage data init, heap setup, inflate and jump in RAM."""
    from unicorn import Uc, UC_ARCH_ARM, UC_MODE_ARM
    from unicorn.arm_const import UC_ARM_REG_LR, UC_ARM_REG_PC, UC_ARM_REG_R0, UC_ARM_REG_R4, UC_ARM_REG_SP

    machine = Uc(UC_ARCH_ARM, UC_MODE_ARM)
    machine.mem_map(0, 0x80000)
    machine.mem_write(0, flash)
    machine.mem_map(0x30000000, 0x1000000)
    base = 0x30b00000
    machine.reg_write(UC_ARM_REG_SP, 0x303f0000)
    # Return from data init immediately after the board helper at 0x8fb8.
    # Restore the destination register set by the prologue at 0x80dc.
    machine.reg_write(UC_ARM_REG_LR, 0x80e4)
    machine.reg_write(UC_ARM_REG_R4, base)
    machine.emu_start(0x8aa4, base, count=90000000)
    end = int.from_bytes(machine.mem_read(0x30010190, 4), 'little')
    if (machine.reg_read(UC_ARM_REG_PC) != base or machine.reg_read(UC_ARM_REG_R0) != 1 or
            end != base + len(expected) or machine.mem_read(base, len(expected)) != expected):
        raise ValueError('first-stage ARM decompression or handoff mismatch')


def simulate_mute(system, flash):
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
    image[0x3fff0:0x3fff7] = VERSION.encode() + b'\0'
    result, erases, writes, changed = simulator.simulate(sections[1][1], image, packed_graphics, flash, VERSION)
    expected = bytearray(flash)
    expected[0xb000:0x28000] = image[0xb000:0x28000]
    expected[0x3fff0:0x3fff7] = image[0x3fff0:0x3fff7]
    if not changed or result != expected or erases != list(simulator.GEOMETRY) or writes != 114688:
        raise ValueError('simulated update differs outside mute stream and version')
    if hashlib.sha256(flash).hexdigest() != INSTALLED_FLASH_SHA:
        raise ValueError('unexpected 5.5002 flash readback')
    check_boot_unpack(flash, code)
    check_boot_unpack(result, muted)
    print(f'Original gzip {len(original)} bytes, edited gzip {len(compressed)} bytes, capacity {len(region)} bytes')
    print(f'RAM-only updater simulation: {len(erases)} erase blocks and {writes} program calls')
    print('Decoded instruction change: one ARM call replaced by a no-op. Installed graphics preserved in simulated flash.')
    print('Original and muted ARM decompression and entry jump matched. Physical boot and recovery remain unverified.')
    return bytes(image), result


def analyze(system, flash):
    simulate_mute(system, flash)
    print('No firmware file written.')


def candidate(system, flash, signer):
    if hashlib.sha256(system).hexdigest() != INSTALLED_SYSTEM_SHA:
        raise ValueError('review export requires the exact installed logo system image')
    image, simulated = simulate_mute(system, flash)
    parser = load('mute_parser', 'inspect-ttbl.py')
    sections, trailer = parser.parse(system)
    with tempfile.TemporaryDirectory(prefix='mute-review-') as tmp:
        signature = parser.legacy_signature(signer, image, Path(tmp))
    # Preserve the installed updater, graphics and all remaining sections verbatim.
    output = system[:12] + image + signature + system[12 + len(image) + 16:]
    parsed, tail = parser.parse(output)
    if (tail != trailer or parsed[1:] != sections[1:] or
            parsed[0] != (sections[0][0], image, signature)):
        raise ValueError('unexpected candidate layout')
    loader = load('mute_loader', 'emulate-tomtom-ttbl-loader.py')
    if loader.verify(flash, output) != (True, len(output), len(parsed)):
        raise ValueError('emulated installed loader rejected the candidate')
    simulator = load('mute_updater', 'emulate-tomtom-update-path.py')
    for before, expect_update in ((flash, True), (simulated, False)):
        after, _, _, changed = simulator.simulate(parsed[1][1], parsed[0][1], parsed[2][1], before, VERSION)
        if after != simulated or changed != expect_update:
            raise ValueError('unexpected candidate update or repeat-boot behavior')
    return output


def save_private(output, data):
    if output.name.casefold().rstrip(' .') == 'system' or output.suffix.lower() != '.ttbl':
        raise ValueError('review output must have a .ttbl extension')
    with tempfile.NamedTemporaryFile(dir=output.parent) as f:
        f.write(data)
        f.flush()
        os.fsync(f.fileno())
        os.link(f.name, output)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('system', type=Path)
    parser.add_argument('flash', type=Path)
    parser.add_argument('--review-copy', type=Path, help='private offline .ttbl output, never overwritten')
    parser.add_argument('--signer', type=Path, help='local OpenTom mkttimage for review export only')
    args = parser.parse_args()
    if bool(args.review_copy) != bool(args.signer):
        parser.error('--review-copy and --signer must be supplied together')
    if args.review_copy:
        data = candidate(args.system.read_bytes(), args.flash.read_bytes(), args.signer.resolve())
        save_private(args.review_copy, data)
        print(f'Private offline review copy {args.review_copy}, SHA256 {hashlib.sha256(data).hexdigest()}')
    else:
        analyze(args.system.read_bytes(), args.flash.read_bytes())


if __name__ == '__main__':
    main()
