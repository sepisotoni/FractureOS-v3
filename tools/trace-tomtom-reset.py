#!/usr/bin/env python3
"""Compare reset-vector execution until the first unmodelled hardware access.

Requires Unicorn. This is not a board emulator: the watchdog register is a
write sink only, and no GPIO value is invented. It does not access a device.
"""
import argparse
from pathlib import Path

from unicorn import (Uc, UcError, UC_ARCH_ARM, UC_MODE_ARM, UC_HOOK_CODE,
                     UC_HOOK_MEM_INVALID, UC_HOOK_MEM_WRITE)
from unicorn.arm_const import UC_ARM_REG_PC


def trace(flash):
    if len(flash) != 0x80000:
        raise ValueError('expected 512 KiB flash')
    machine = Uc(UC_ARCH_ARM, UC_MODE_ARM)
    machine.mem_map(0, len(flash))
    machine.mem_write(0, flash)
    # Only the write is modelled; this does not emulate a watchdog.
    machine.mem_map(0x53000000, 0x1000)
    instructions, writes, invalid = [], [], []
    machine.hook_add(UC_HOOK_CODE, lambda uc, address, size, data: instructions.append(address))
    machine.hook_add(UC_HOOK_MEM_WRITE,
                     lambda uc, access, address, size, value, data: writes.append((address, size, value)),
                     begin=0x53000000, end=0x53000fff)

    def stop_on_hardware(uc, access, address, size, value, data):
        invalid.append((uc.reg_read(UC_ARM_REG_PC), access, address, size))
        return False

    machine.hook_add(UC_HOOK_MEM_INVALID, stop_on_hardware)
    try:
        machine.emu_start(0, 0xffffffff, count=10000)
    except UcError:
        if len(invalid) != 1:
            raise
    if len(invalid) != 1:
        raise ValueError('execution did not stop on an unmapped hardware access')
    return instructions, writes, invalid[0]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('flash', type=Path)
    parser.add_argument('record', type=Path)
    args = parser.parse_args()
    original = args.flash.read_bytes()
    record = args.record.read_bytes()
    offset, length = 0x28201, 4694
    if len(record) != length or record[:16] != original[offset:offset + 16]:
        raise ValueError('unexpected replacement record')
    edited = original[:offset] + record + original[offset + length:]
    baseline, candidate = trace(original), trace(edited)
    if baseline != candidate:
        raise ValueError('reset execution traces differ')
    instructions, writes, (pc, access, address, size) = baseline
    print(f'Both traces match for {len(instructions)} instructions: '
          + ', '.join(hex(item) for item in instructions))
    print(f'Watchdog-page writes: {writes}')
    print(f'Stopped at PC {pc:#x}, unmodelled access {access} to {address:#x} ({size} bytes)')
    print('Only the reset prefix was executed; no full boot, flash model or device write.')


if __name__ == '__main__':
    main()
