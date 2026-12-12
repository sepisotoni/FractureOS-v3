#!/usr/bin/env python3
"""Extract the investigated bootloader's embedded startup sound offline.

Runs the original ARM decoder in Unicorn. The flash snapshot is read-only;
no firmware or device is modified. Output is stereo PCM WAV at 22,050 Hz.
"""
import argparse
import hashlib
from pathlib import Path
import wave
import zlib

from unicorn import Uc, UC_ARCH_ARM, UC_MODE_ARM
from unicorn.arm_const import UC_ARM_REG_LR, UC_ARM_REG_PC, UC_ARM_REG_R0, UC_ARM_REG_R1, UC_ARM_REG_SP

BOOT_HASH = '30a3a0f84e8264d2a86fa8bdfae6eef912aded28f019b3ea527302a4e692fd0d'
SAMPLES = 50301
RATE = 22050


def decode(flash):
    if len(flash) != 0x80000:
        raise ValueError('expected the investigated 512 KiB flash layout')
    decompress = zlib.decompressobj(31)
    code = decompress.decompress(flash[0xb000:0x28000])
    if not decompress.eof or hashlib.sha256(code).hexdigest() != BOOT_HASH:
        raise ValueError('bootloader code does not match the investigated build')
    machine = Uc(UC_ARCH_ARM, UC_MODE_ARM)
    machine.mem_map(0x30000000, 0x1000000)
    machine.mem_write(0x30b00000, code)
    machine.reg_write(UC_ARM_REG_R0, 0x30b27d6c)
    machine.reg_write(UC_ARM_REG_R1, 0x30050000)
    machine.reg_write(UC_ARM_REG_SP, 0x30fe0000)
    machine.reg_write(UC_ARM_REG_LR, 0x30b3f000)
    machine.emu_start(0x30b04ed0, 0x30b3f000, count=100000000)
    if machine.reg_read(UC_ARM_REG_PC) != 0x30b3f000 or machine.reg_read(UC_ARM_REG_R0) != SAMPLES:
        raise ValueError('bootloader sound decoder did not return the expected sample count')
    return bytes(machine.mem_read(0x30050000, SAMPLES * 4))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('flash', type=Path)
    parser.add_argument('output', type=Path)
    args = parser.parse_args()
    if args.flash.resolve() == args.output.resolve():
        parser.error('output must not overwrite the flash snapshot')
    data = decode(args.flash.read_bytes())
    with wave.open(str(args.output), 'wb') as output:
        output.setnchannels(2)
        output.setsampwidth(2)
        output.setframerate(RATE)
        output.writeframes(data)
    print(f'{SAMPLES} stereo samples at {RATE} Hz -> {args.output}; '
          'offline decoding only; no device accessed')


if __name__ == '__main__':
    main()
