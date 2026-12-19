#!/usr/bin/env python3
"""Exercise the saved bootloader's 2412 fallback dispatch in isolated RAM.

Requires Unicorn. The synthetic MMIO values do not model a TomTom board, and
execution stops before either hardware-initialization path. No image is made.
"""
import argparse
import struct
from pathlib import Path

from unicorn import Uc, UcError, UC_ARCH_ARM, UC_MODE_ARM, UC_HOOK_CODE, UC_HOOK_MEM_WRITE

ENTRY = 0x8024
NORMAL = 0x84A8
RESUME = 0x84DC
INFORM0 = 0x4C000070
INFORM1 = 0x4C000074
CPU_ID_OLD = 0x560000B0


def trace(flash: bytes, inform0: int, inform1: int):
    if len(flash) != 0x80000:
        raise ValueError('expected a 512 KiB private flash readback')
    for value in (inform0, inform1):
        if not 0 <= value <= 0xffffffff:
            raise ValueError('synthetic register value is outside uint32')
    machine = Uc(UC_ARCH_ARM, UC_MODE_ARM)
    machine.mem_map(0, len(flash))
    machine.mem_write(0, flash)
    for base in (0x4c000000, 0x53000000, 0x56000000):
        machine.mem_map(base, 0x1000)
    for address, value in ((CPU_ID_OLD, 0), (INFORM0, inform0), (INFORM1, inform1)):
        machine.mem_write(address, struct.pack('<I', value))
    visited, writes = [], []

    def code(uc, address, _size, _data):
        visited.append(address)
        if address in (NORMAL, RESUME):
            uc.emu_stop()

    def written(_uc, _access, address, size, value, _data):
        if address >= 0x40000000:
            writes.append((address, size, value))

    machine.hook_add(UC_HOOK_CODE, code)
    machine.hook_add(UC_HOOK_MEM_WRITE, written)
    try:
        machine.emu_start(ENTRY, 0xffffffff, count=2000)
    except UcError as exc:
        raise ValueError('emulation encountered unmodelled behavior: ' + str(exc)) from exc
    if not visited or visited[-1] not in (NORMAL, RESUME):
        raise ValueError('emulation did not reach an expected dispatch boundary')
    return visited[-1], visited, writes


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('flash', type=Path, help='private 512 KiB flash readback')
    args = parser.parse_args()
    flash = args.flash.read_bytes()
    for name, inform0, inform1, expected in (
        ('synthetic cold', 0, 0, NORMAL),
        ('synthetic running-state values', 1, 0x8024, NORMAL),
        ('synthetic bootloader resume', 3, 0x8024, NORMAL),
        ('synthetic other resume', 3, 0x31000000, RESUME),
    ):
        destination, visited, writes = trace(flash, inform0, inform1)
        if destination != expected:
            raise ValueError(name + ' reached an unexpected path')
        print(f'{name}: stopped at {destination:#x}, {len(visited)} instructions, {len(writes)} synthetic MMIO writes')
    print('Synthetic registers only; no board, wake event, full boot or device write was tested.')


if __name__ == '__main__':
    main()
