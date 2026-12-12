#!/usr/bin/env python3
"""Run the observed 5.5001 ARM graphic renderer in an isolated emulator.

Requires Unicorn and Pillow. Reads a private flash snapshot; an optional logo
record is applied to emulator memory only. This does not simulate a cold boot,
the flash controller, integrity checks, power loss, or actual display hardware.
"""
import argparse
import hashlib
import struct
import zlib
from pathlib import Path

from PIL import Image, ImageChops
from unicorn import Uc, UC_ARCH_ARM, UC_MODE_ARM, UC_HOOK_CODE
from unicorn.arm_const import UC_ARM_REG_LR, UC_ARM_REG_PC, UC_ARM_REG_R0
from unicorn.arm_const import UC_ARM_REG_R1, UC_ARM_REG_R2, UC_ARM_REG_SP

BOOT_CODE_HASH = '30a3a0f84e8264d2a86fa8bdfae6eef912aded28f019b3ea527302a4e692fd0d'
RECORD_OFFSET = 0x28201
RECORD_SIZE = 4694
WIDTH, HEIGHT = 242, 191
CODE_BASE = 0x30b00000
RETURN_ADDRESS = 0x30b3f000
PIXEL_CALLBACK = 0x301f0000
# Board IDs select the Sirf, GL and CN initializer branches, respectively.
CASABLANCA_BOARD_IDS = (0x8000e6, 0x8000e5, 5)


def diagnostic_checksum(flash):
    """Run the bootloader's diagnostic checksum routine on emulator memory."""
    if len(flash) != 0x80000:
        raise ValueError('expected the investigated 512 KiB flash layout')
    decompressor = zlib.decompressobj(31)
    code = decompressor.decompress(flash[0xb000:0x28000])
    if not decompressor.eof or hashlib.sha256(code).hexdigest() != BOOT_CODE_HASH:
        raise ValueError('bootloader code does not match the investigated 5.5001 build')
    emu = Uc(UC_ARCH_ARM, UC_MODE_ARM)
    emu.mem_map(0, 0x80000)
    emu.mem_write(0, flash)
    emu.mem_map(0x30000000, 0x200000)
    emu.mem_map(0x31000000, 0x80000)
    emu.mem_map(CODE_BASE, 0x40000)
    emu.mem_write(CODE_BASE, code)
    emu.reg_write(UC_ARM_REG_SP, 0x301e0000)
    emu.reg_write(UC_ARM_REG_LR, RETURN_ADDRESS)
    emu.emu_start(CODE_BASE + 0xcd40, RETURN_ADDRESS, count=20000000)
    if emu.reg_read(UC_ARM_REG_PC) != RETURN_ADDRESS:
        raise ValueError('diagnostic checksum routine did not return')
    return emu.reg_read(UC_ARM_REG_R0)


def render(flash, replacement=None, startup_input=None, model_variant=None, subtype_bit=0):
    if len(flash) != 0x80000:
        raise ValueError('expected the investigated 512 KiB flash layout')
    decompressor = zlib.decompressobj(31)
    code = decompressor.decompress(flash[0xb000:0x28000])
    if not decompressor.eof or hashlib.sha256(code).hexdigest() != BOOT_CODE_HASH:
        raise ValueError('bootloader code does not match the investigated 5.5001 build')
    expected_header = (RECORD_SIZE - 8, 0, WIDTH, HEIGHT)
    if struct.unpack_from('>IIII', flash, RECORD_OFFSET) != expected_header:
        raise ValueError('unexpected installed logo record')
    if replacement is not None:
        if len(replacement) != RECORD_SIZE or struct.unpack_from('>IIII', replacement) != expected_header:
            raise ValueError('unexpected replacement logo record')

    emu = Uc(UC_ARCH_ARM, UC_MODE_ARM)
    emu.mem_map(0, 0x80000)
    emu.mem_write(0, flash)
    if replacement is not None:
        emu.mem_write(RECORD_OFFSET, replacement)
    emu.mem_map(0x30000000, 0x200000)
    emu.mem_map(CODE_BASE, 0x40000)
    emu.mem_write(CODE_BASE, code)
    emu.mem_write(0x30009194, flash[0x28000:0x28200])
    emu.mem_write(0x30008410, struct.pack('<I', RECORD_OFFSET))
    emu.mem_write(0x300082d4, struct.pack('<I', 0x30030000))
    # Width/height globals used by the bootloader's centering functions.
    emu.mem_write(0x30008118, struct.pack('<I', 320))
    emu.mem_write(0x3000811c, struct.pack('<I', 240))
    emu.mem_write(0x3014a784, struct.pack('<I', PIXEL_CALLBACK))
    emu.mem_write(PIXEL_CALLBACK, b'\x1e\xff\x2f\xe1')  # bx lr
    if model_variant is not None:
        if startup_input is not None or model_variant not in range(3) or subtype_bit not in (0, 1):
            raise ValueError('choose one valid startup input or model variant')
        # Supply the board ID; physical detection and subtype acquisition are
        # not emulated. Execute dispatcher and post-selection configuration.
        emu.mem_write(0x30109f38, struct.pack('<I', CASABLANCA_BOARD_IDS[model_variant]))
        for entry in (0x185b0, 0x18ae4):
            if entry == 0x18ae4:
                # GPIO subtype ID0 corresponds to board bit 3. This is a
                # supplied scenario, not a reading from the live device.
                emu.mem_write(0x30109f38, struct.pack('<I',
                              CASABLANCA_BOARD_IDS[model_variant] | (subtype_bit << 3)))
            emu.reg_write(UC_ARM_REG_SP, 0x301e0000)
            emu.reg_write(UC_ARM_REG_LR, RETURN_ADDRESS)
            emu.emu_start(CODE_BASE + entry, RETURN_ADDRESS, count=1000000)
            if emu.reg_read(UC_ARM_REG_PC) != RETURN_ADDRESS:
                raise ValueError('model dispatch/configuration did not finish')
        model = struct.unpack('<I', emu.mem_read(0x3014a78c, 4))[0]
        case = struct.unpack('<H', emu.mem_read(0x3014a790, 2))[0]
        pin = struct.unpack('<H', emu.mem_read(0x3014a93a, 2))[0]
        if emu.reg_read(UC_ARM_REG_PC) != RETURN_ADDRESS or (model, case, pin) != (19, 4, 0):
            raise ValueError('model initializer produced unexpected model, case or logo pin')
    image = Image.new('RGB', (WIDTH, HEIGHT))
    visits = set()

    def pixel_callback(uc, address, size, user_data):
        x = uc.reg_read(UC_ARM_REG_R0)
        y = uc.reg_read(UC_ARM_REG_R1)
        value = uc.reg_read(UC_ARM_REG_R2)
        if startup_input is not None or model_variant is not None:
            x -= (319 - WIDTH) // 2
            y -= (239 - HEIGHT) // 2
        if not 0 <= x < WIDTH or not 0 <= y < HEIGHT or (x, y) in visits:
            raise ValueError('unexpected pixel coordinate or duplicate draw')
        visits.add((x, y))
        image.putpixel((x, y), (((value >> 11) & 31) * 255 // 31,
                                ((value >> 5) & 63) * 255 // 63,
                                (value & 31) * 255 // 31))

    emu.hook_add(UC_HOOK_CODE, pixel_callback, begin=PIXEL_CALLBACK, end=PIXEL_CALLBACK)
    if startup_input is not None or model_variant is not None:
        if startup_input is not None and startup_input not in (0, 1):
            raise ValueError('startup input must be 0 or 1')

        def stub_hardware(uc, address, size, user_data):
            # We cannot observe these calls' hardware effects in this harness.
            # Override the GPIO helper result and skip two display helpers.
            if address == CODE_BASE + 0x19f18:
                uc.reg_write(UC_ARM_REG_R0, startup_input)
            uc.reg_write(UC_ARM_REG_PC, uc.reg_read(UC_ARM_REG_LR))

        offsets = (0x97ac, 0x9fe8) if model_variant is not None else (0x97ac, 0x19f18, 0x9fe8)
        for offset in offsets:
            emu.hook_add(UC_HOOK_CODE, stub_hardware,
                         begin=CODE_BASE + offset, end=CODE_BASE + offset)
    emu.reg_write(UC_ARM_REG_R0, 0)  # graphic ID
    emu.reg_write(UC_ARM_REG_R1, 0)  # x position
    emu.reg_write(UC_ARM_REG_R2, 0)  # y position
    emu.reg_write(UC_ARM_REG_SP, 0x301e0000)
    emu.reg_write(UC_ARM_REG_LR, RETURN_ADDRESS)
    start = 0xa220 if startup_input is None and model_variant is None else 0xd0
    emu.emu_start(CODE_BASE + start, RETURN_ADDRESS, count=20000000)
    expected_pixels = 0 if startup_input == 1 else WIDTH * HEIGHT
    if emu.reg_read(UC_ARM_REG_PC) != RETURN_ADDRESS or len(visits) != expected_pixels:
        raise ValueError('renderer did not finish drawing the expected graphic')
    return image


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('snapshot', type=Path)
    parser.add_argument('output', type=Path)
    parser.add_argument('--record', type=Path, help='replacement applied in emulator memory only')
    parser.add_argument('--compare', type=Path, help='fail if rendered pixels differ from this PNG')
    startup = parser.add_mutually_exclusive_group()
    startup.add_argument('--startup-input', type=int, choices=(0, 1),
                         help='force a GPIO helper result; 1 selects missing ID 1')
    startup.add_argument('--casablanca-variant', type=int, choices=(0, 1, 2),
                         help='run model dispatch/configuration and the actual GPIO helper')
    parser.add_argument('--subtype-bit', type=int, choices=(0, 1), default=0,
                        help='assumed subtype GPIO ID0 bit (requires --casablanca-variant)')
    args = parser.parse_args()
    if args.subtype_bit and args.casablanca_variant is None:
        parser.error('--subtype-bit requires --casablanca-variant')
    inputs = [args.snapshot] + ([args.record] if args.record else []) + ([args.compare] if args.compare else [])
    if args.output.resolve() in [path.resolve() for path in inputs]:
        parser.error('output must not overwrite an input')
    image = render(args.snapshot.read_bytes(), args.record.read_bytes() if args.record else None,
                   args.startup_input, args.casablanca_variant, args.subtype_bit)
    if args.compare:
        with Image.open(args.compare) as expected:
            if expected.size != image.size or ImageChops.difference(image, expected.convert('RGB')).getbbox():
                raise ValueError('emulated pixels differ from comparison image')
    image.save(args.output, format='PNG')
    drawn = 0 if args.startup_input == 1 else WIDTH * HEIGHT
    print(f'ARM startup/renderer drew {drawn} pixels to {args.output}' +
          ('; pixels match comparison' if args.compare else ''))


if __name__ == '__main__':
    main()
