#!/usr/bin/env python3
"""Trace a hypothetical startup-sound call removal in emulator memory only.

The display, delay, audio, and hardware helpers are stubbed. The script does
not create a firmware image, modify a flash snapshot or contact a device.
"""
import hashlib
import zlib
from pathlib import Path
import argparse

from unicorn import Uc, UC_ARCH_ARM, UC_MODE_ARM, UC_HOOK_CODE
from unicorn.arm_const import UC_ARM_REG_LR, UC_ARM_REG_PC, UC_ARM_REG_R0, UC_ARM_REG_SP

HASH = '30a3a0f84e8264d2a86fa8bdfae6eef912aded28f019b3ea527302a4e692fd0d'
BASE, END = 0x30b00000, 0x30b3f000
CALL_OFFSET = 0x16c


def trace(flash, muted=False):
    if len(flash) != 0x80000:
        raise ValueError('expected the investigated 512 KiB flash')
    stream = zlib.decompressobj(31)
    code = bytearray(stream.decompress(flash[0xb000:0x28000]))
    if not stream.eof or hashlib.sha256(code).hexdigest() != HASH:
        raise ValueError('unexpected bootloader code')
    if code[CALL_OFFSET:CALL_OFFSET + 4] != bytes.fromhex('761300eb'):
        raise ValueError('unexpected startup sound call')
    if muted:
        code[CALL_OFFSET:CALL_OFFSET + 4] = bytes.fromhex('0000a0e1')  # ARM nop
    machine = Uc(UC_ARCH_ARM, UC_MODE_ARM)
    machine.mem_map(0x30000000, 0x1000000)
    machine.mem_write(BASE, bytes(code))
    machine.reg_write(UC_ARM_REG_SP, 0x30fe0000)
    machine.reg_write(UC_ARM_REG_LR, END)
    calls = []

    def helper(uc, address, size, context):
        calls.append(address - BASE)
        uc.reg_write(UC_ARM_REG_R0, 0)  # supplied hardware-check outcome
        uc.reg_write(UC_ARM_REG_PC, uc.reg_read(UC_ARM_REG_LR))

    for offset in (0xd0, 0x46b0, 0x6a4c, 0x1128, 0x4f4c, 0x4c48, 0x5138):
        machine.hook_add(UC_HOOK_CODE, helper, begin=BASE + offset, end=BASE + offset)
    machine.emu_start(BASE + 0x120, END, count=10000)
    if machine.reg_read(UC_ARM_REG_PC) != END:
        raise ValueError('startup path did not return')
    return calls


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('flash', type=Path)
    args = parser.parse_args()
    flash = args.flash.read_bytes()
    for muted in (False, True):
        calls = trace(flash, muted)
        print(('muted' if muted else 'original') + ':',
              ' '.join(hex(offset) for offset in calls))
    print('Hypothetical one-instruction change in RAM only; hardware and other boot paths not tested.')


if __name__ == '__main__':
    main()
