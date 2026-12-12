#!/usr/bin/env python3
"""Exercise the old updater's model-graphic copy routine entirely in memory.

Requires Pillow and Unicorn. The matching updater model class is inferred from
the private flash graphic IDs. The ARM selector and copy routine both run in
emulation. Hardware detection, signature checking, flash writes and a full boot
are not emulated. No installable image or device output is produced.
"""
import argparse
import gzip
import hashlib
import importlib.util
import struct
from pathlib import Path

from unicorn import Uc, UC_ARCH_ARM, UC_MODE_ARM
from unicorn.arm_const import UC_ARM_REG_LR, UC_ARM_REG_PC, UC_ARM_REG_R0
from unicorn.arm_const import UC_ARM_REG_R1, UC_ARM_REG_R2, UC_ARM_REG_SP

UPDATER_HASH = '84f950cd5a1bfd9fe0807a3e8b4360769fd6209c0466ea8628b4917f09036785'
MODEL_TABLE_OFFSET = 0x13924
MODEL_TABLE_ADDRESS = 0x30000244
MODEL_STRIDE = 816
MODEL_COUNT = 9
CASABLANCA_INITIALIZERS = ((0xb080, 0xb0ec), (0xb4d8, 0xb548), (0xb938, 0xb9a8))


def compare_versions(code, installed, candidate):
    """Run the updater's version comparator without invoking the updater."""
    if hashlib.sha256(code).hexdigest() != UPDATER_HASH:
        raise ValueError('updater code differs from investigated 5.5001 build')
    versions = []
    for version in (installed, candidate):
        encoded = version.encode('ascii')
        if not encoded or len(encoded) > 7 or b'\0' in encoded:
            raise ValueError('version must be 1 to 7 ASCII bytes')
        versions.append(encoded + b'\0')
    machine = Uc(UC_ARCH_ARM, UC_MODE_ARM)
    machine.mem_map(0x30000000, 0x200000)
    machine.mem_map(0x31700000, 0x20000)
    machine.mem_write(0x31700000, code)
    machine.mem_write(0x30010000, versions[0])
    machine.mem_write(0x30010100, versions[1])
    machine.reg_write(UC_ARM_REG_R0, 0x30010000)
    machine.reg_write(UC_ARM_REG_R1, 0x30010100)
    machine.reg_write(UC_ARM_REG_SP, 0x301e0000)
    machine.reg_write(UC_ARM_REG_LR, 0x3171f000)
    machine.emu_start(0x31705f90, 0x3171f000, count=10000)
    if machine.reg_read(UC_ARM_REG_PC) != 0x3171f000:
        raise ValueError('version comparator did not return')
    return machine.reg_read(UC_ARM_REG_R0)


def decompress_graphics(code, compressed, expected_size):
    """Run updater gzip/DEFLATE code with its observed RAM heap setup.

    This checks returned bytes only; it does not run the image loader,
    integrity checks, update decision, flash operations or full device boot.
    """
    if hashlib.sha256(code).hexdigest() != UPDATER_HASH:
        raise ValueError('updater code differs from investigated 5.5001 build')
    if not 0 < len(compressed) <= 0x100000 or not 0 < expected_size <= 0x80000:
        raise ValueError('compressed input or expected output exceeds emulator limits')
    machine = Uc(UC_ARCH_ARM, UC_MODE_ARM)
    machine.mem_map(0x30000000, 0x1000000)
    machine.mem_map(0x31000000, 0x100000)
    machine.mem_map(0x31200000, 0x100000)
    machine.mem_map(0x31700000, 0x20000)
    machine.mem_write(0x31700000, code)
    machine.mem_write(0x31200000, compressed)

    def call(address, r0=0, r1=0, limit=100000):
        machine.reg_write(UC_ARM_REG_R0, r0)
        machine.reg_write(UC_ARM_REG_R1, r1)
        machine.reg_write(UC_ARM_REG_SP, 0x30fe0000)
        machine.reg_write(UC_ARM_REG_LR, 0x3171f000)
        machine.emu_start(address, 0x3171f000, count=limit)
        if machine.reg_read(UC_ARM_REG_PC) != 0x3171f000:
            raise ValueError('updater routine exceeded instruction limit')
        return machine.reg_read(UC_ARM_REG_R0)

    call(0x31700c3c)  # initialized data and BSS
    call(0x317062e8, 0x30880000, 0x30afffff)  # heap bounds used by startup
    if call(0x31704fa4, 0x31200000, 0x31080000, limit=150000000) != 1:
        raise ValueError('updater decompressor rejected the input')
    output_end = struct.unpack('<I', machine.mem_read(0x3000a990, 4))[0]
    if output_end != 0x31080000 + expected_size:
        raise ValueError('updater decompressor output length differs from expected')
    return bytes(machine.mem_read(0x31080000, expected_size))


def trace_version_gate(code, section0, flash):
    """Run updater data initialization and its version gate with supplied images.

    Maps the updater's initial flash alias to snapshot bytes. Does not emulate
    physical detection, loading, subsequent update code or any flash writes.
    """
    if hashlib.sha256(code).hexdigest() != UPDATER_HASH or len(section0) != 0x40000 or len(flash) != 0x80000:
        raise ValueError('unexpected updater or image size')
    from unicorn import UC_HOOK_CODE
    machine = Uc(UC_ARCH_ARM, UC_MODE_ARM)
    machine.mem_map(0x04000000, 0x80000)
    machine.mem_write(0x04000000, flash)
    machine.mem_map(0x30000000, 0x200000)
    machine.mem_map(0x31000000, 0x40000)
    machine.mem_write(0x31000000, section0)
    machine.mem_map(0x31700000, 0x20000)
    machine.mem_write(0x31700000, code)
    machine.reg_write(UC_ARM_REG_SP, 0x301e0000)
    machine.reg_write(UC_ARM_REG_LR, 0x3171f000)
    machine.emu_start(0x31700c3c, 0x3171f000, count=100000)
    if machine.reg_read(UC_ARM_REG_PC) != 0x3171f000:
        raise ValueError('data initialization did not return')
    arguments, branches = [], []

    def capture(uc, address, size, context):
        if address == 0x31700088:
            arguments.append((uc.reg_read(UC_ARM_REG_R0), uc.reg_read(UC_ARM_REG_R1)))
        else:
            branches.append(address)
            uc.emu_stop()

    for address in (0x31700088, 0x31700094, 0x3170009c):
        machine.hook_add(UC_HOOK_CODE, capture, begin=address, end=address)
    machine.emu_start(0x3170007c, 0x3171f000, count=10000)
    if len(arguments) != 1 or len(branches) != 1:
        raise ValueError('version gate did not reach an expected branch')
    return arguments[0], branches[0] == 0x3170009c


def casablanca_cases(code):
    """Run the initializer prefixes that set model and case IDs, not GPIO detection."""
    machine = Uc(UC_ARCH_ARM, UC_MODE_ARM)
    machine.mem_map(0x30000000, 0x200000)
    machine.mem_map(0x31700000, 0x20000)
    machine.mem_write(0x31700000, code)
    cases = []
    for start, stop in CASABLANCA_INITIALIZERS:
        machine.mem_write(0x3000a000, bytes(4096))
        machine.reg_write(UC_ARM_REG_SP, 0x301e0000)
        machine.emu_start(0x31700000 + start, 0x31700000 + stop, count=1000)
        if machine.reg_read(UC_ARM_REG_PC) != 0x31700000 + stop:
            raise ValueError('model initializer did not finish its identification prefix')
        model = struct.unpack('<I', machine.mem_read(0x3000a9f8, 4))[0]
        case = struct.unpack('<H', machine.mem_read(0x3000a9fc, 2))[0]
        cases.append((model, case))
    return cases


def load_tool(name, filename):
    spec = importlib.util.spec_from_file_location(name, Path(__file__).with_name(filename))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def exercise(system, flash, replacement=None):
    extract = load_tool('tt_logo_extract', 'extract-tomtom-boot-logo.py')
    inspect = load_tool('tt_flash_inspect', 'inspect-tomtom-boot-flash.py')
    if len(flash) != inspect.FLASH_SIZE:
        raise ValueError('unexpected flash size')
    records = inspect.entries(flash)
    if not records or records[0][0] != 0 or len({r[0] for r in records}) != len(records):
        raise ValueError('unexpected graphics table')
    _, code = extract.section(system, 1)
    if hashlib.sha256(code).hexdigest() != UPDATER_HASH:
        raise ValueError('updater code differs from investigated 5.5001 build')
    _, compressed = extract.section(system, 2)
    general = bytearray(gzip.decompress(compressed))
    start = inspect.TABLE
    size = records[0][2]
    old_record = flash[start:start + size]
    source_record = bytes(general[512:512 + size])
    if (source_record != old_record and
            (replacement is None or source_record != replacement)):
        raise ValueError('source graphics do not match installed or replacement logo')
    if general[:512] != flash[inspect.PALETTE:inspect.PALETTE + 512]:
        raise ValueError('source graphics do not match installed logo and palette')
    end = records[-1][1] + records[-1][2]
    expected = bytearray(flash[start:end + 8])
    if replacement is not None:
        if len(replacement) != size or replacement[:16] != old_record[:16]:
            raise ValueError('replacement ID, dimensions or record length do not match')
        extract.decode(general[:512] + replacement, 0)
        general[512:512 + size] = replacement
        expected[:size] = replacement

    ids = [record[0] for record in records]
    matches = []
    for index in range(MODEL_COUNT):
        offset = MODEL_TABLE_OFFSET + index * MODEL_STRIDE
        words = struct.unpack_from('<' + 'I' * (MODEL_STRIDE // 4), code, offset)
        try:
            end_id = words.index(0xffffffff, 1)
        except ValueError as exc:
            raise ValueError('updater model list has no terminator') from exc
        if list(words[1:end_id]) == ids:
            matches.append((index, words[0]))
    if len(matches) != 1:
        raise ValueError('installed graphics do not uniquely match an updater model class')
    index, model_class = matches[0]
    if casablanca_cases(code) != [(19, model_class)] * 3:
        raise ValueError('model initializer prefixes disagree with the installed graphics class')
    emu = Uc(UC_ARCH_ARM, UC_MODE_ARM)
    emu.mem_map(0x30000000, 0x200000)
    emu.mem_map(0x31000000, 0x100000)
    emu.mem_map(0x31700000, 0x20000)
    emu.mem_write(0x31700000, code)
    emu.mem_write(0x31080200, bytes(general[512:]))
    emu.mem_write(MODEL_TABLE_ADDRESS,
                  code[MODEL_TABLE_OFFSET:MODEL_TABLE_OFFSET + MODEL_COUNT * MODEL_STRIDE])
    # The updater's selector receives the model class normally obtained from
    # hardware detection. Here it is inferred, not read from the live device.
    emu.reg_write(UC_ARM_REG_R0, model_class)
    emu.reg_write(UC_ARM_REG_SP, 0x301e0000)
    emu.reg_write(UC_ARM_REG_LR, 0x3171f000)
    emu.emu_start(0x317058ac, 0x3171f000, count=10000)
    selection_address = emu.reg_read(UC_ARM_REG_R0)
    if emu.reg_read(UC_ARM_REG_PC) != 0x3171f000 or selection_address != MODEL_TABLE_ADDRESS + index * MODEL_STRIDE:
        raise ValueError('ARM updater did not select the inferred model class')
    emu.reg_write(UC_ARM_REG_R0, 0x30050000)
    emu.reg_write(UC_ARM_REG_R1, 0x31080200)
    emu.reg_write(UC_ARM_REG_R2, selection_address)
    emu.reg_write(UC_ARM_REG_SP, 0x301e0000)
    emu.reg_write(UC_ARM_REG_LR, 0x3171f000)
    emu.emu_start(0x317059b0, 0x3171f000, count=20000000)
    if emu.reg_read(UC_ARM_REG_PC) != 0x3171f000 or emu.reg_read(UC_ARM_REG_R0) != 1:
        raise ValueError('updater copy did not report success')
    actual = bytes(emu.mem_read(0x30050000, len(expected)))
    if actual != expected:
        raise ValueError('emulated graphic table differs from expected bytes')
    return len(records), len(expected)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('system', type=Path)
    parser.add_argument('snapshot', type=Path)
    parser.add_argument('--record', type=Path)
    args = parser.parse_args()
    count, size = exercise(args.system.read_bytes(), args.snapshot.read_bytes(),
                           args.record.read_bytes() if args.record else None)
    print(f'ARM updater selected the matching model class and copied {count} '
          f'graphics ({size} bytes) as expected; '
          'no image written or device accessed')


if __name__ == '__main__':
    main()
