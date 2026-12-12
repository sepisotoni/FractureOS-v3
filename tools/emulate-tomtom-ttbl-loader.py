#!/usr/bin/env python3
"""Emulate the investigated bootloader TTBL parser and signature comparison.

File operations are supplied by the host. The ARM code runs container parsing,
payload MD5, signature decryption and comparisons. This is not the physical
disk loader, a full boot, or a firmware installation test.
"""
import hashlib
import zlib

from unicorn import Uc, UC_ARCH_ARM, UC_MODE_ARM, UC_HOOK_CODE
from unicorn.arm_const import UC_ARM_REG_LR, UC_ARM_REG_PC, UC_ARM_REG_R0, UC_ARM_REG_R1, UC_ARM_REG_R2, UC_ARM_REG_SP

BOOT_CODE_HASH = '30a3a0f84e8264d2a86fa8bdfae6eef912aded28f019b3ea527302a4e692fd0d'
BASE = 0x30b00000
STOP = BASE + 0x3f000


def verify(flash, image):
    """Return (accepted, file bytes consumed, payload read count)."""
    if len(flash) != 0x80000 or len(image) > 8 * 1024 * 1024:
        raise ValueError('unexpected flash or TTBL image size')
    decompressor = zlib.decompressobj(31)
    code = decompressor.decompress(flash[0xb000:0x28000])
    if not decompressor.eof or hashlib.sha256(code).hexdigest() != BOOT_CODE_HASH:
        raise ValueError('unexpected flash bootloader')
    machine = Uc(UC_ARCH_ARM, UC_MODE_ARM)
    machine.mem_map(0x30000000, 0x1000000)
    machine.mem_map(0x31000000, 0x900000)
    machine.mem_write(BASE, code)
    digest_machine = Uc(UC_ARCH_ARM, UC_MODE_ARM)
    digest_machine.mem_map(0x30000000, 0x1000000)
    digest_machine.mem_map(0x31000000, 0x100000)
    digest_machine.mem_write(BASE, code)
    # Supply the standard MD5 padding buffer at the address read by this
    # routine. The bootloader's full data initialization is not run here.
    digest_machine.mem_write(0x300083d0, b'\x80')
    machine.reg_write(UC_ARM_REG_R0, 1)  # synthetic file handle
    machine.reg_write(UC_ARM_REG_SP, 0x30fe0000)
    machine.reg_write(UC_ARM_REG_LR, STOP)
    cursor, digests = [0], [0]

    def arm_md5(data):
        if len(data) > 0x100000:
            raise ValueError('payload exceeds digest emulator limit')
        digest_machine.mem_write(0x30010000, bytes(256))
        if data:
            digest_machine.mem_write(0x31000000, data)
        for entry, r1, r2 in ((0xe824, 0, 0), (0xe888, 0x31000000, len(data)), (0xe964, 0, 0)):
            digest_machine.reg_write(UC_ARM_REG_R0, 0x30010000)
            digest_machine.reg_write(UC_ARM_REG_R1, r1)
            digest_machine.reg_write(UC_ARM_REG_R2, r2)
            digest_machine.reg_write(UC_ARM_REG_SP, 0x30fe0000)
            digest_machine.reg_write(UC_ARM_REG_LR, STOP)
            digest_machine.emu_start(BASE + entry, STOP, count=100000000)
            if digest_machine.reg_read(UC_ARM_REG_PC) != STOP:
                raise ValueError('ARM digest routine did not return')
        actual = bytes(digest_machine.mem_read(0x30010008, 16))
        if actual != hashlib.md5(data).digest():
            raise ValueError('ARM digest differs from independent host digest')
        return actual

    def stub(uc, address, size, context):
        if address == BASE + 0xbf0c:
            destination = uc.reg_read(UC_ARM_REG_R0)
            count = uc.reg_read(UC_ARM_REG_R1)
            digest = uc.reg_read(UC_ARM_REG_R2)
            data = image[cursor[0]:cursor[0] + count]
            # Limit synthetic reads to emulated image/stack/global RAM and
            # avoid allowing malformed images to overwrite the code under test.
            valid = ((0x30000000 <= destination and destination + count <= BASE) or
                     (BASE + 0x40000 <= destination and destination + count <= 0x31900000))
            if len(data) != count or not valid:
                uc.reg_write(UC_ARM_REG_R0, 0)
            else:
                if data:
                    uc.mem_write(destination, data)
                cursor[0] += count
                if digest:
                    if not 0x30000000 <= digest <= 0x30fffff0:
                        raise ValueError('unexpected digest destination')
                    uc.mem_write(digest, arm_md5(data))
                    digests[0] += 1
                uc.reg_write(UC_ARM_REG_R0, 1)
        elif address == BASE + 0xc134:
            uc.reg_write(UC_ARM_REG_R0, 1)  # synthetic open/seek success
        uc.reg_write(UC_ARM_REG_PC, uc.reg_read(UC_ARM_REG_LR))

    for offset in (0xbf0c, 0xc134, 0xc214, 0x8f70):
        machine.hook_add(UC_HOOK_CODE, stub, begin=BASE + offset, end=BASE + offset)
    machine.emu_start(BASE + 0xf828, STOP, count=100000000)
    if machine.reg_read(UC_ARM_REG_PC) != STOP:
        raise ValueError('TTBL parser did not return')
    return machine.reg_read(UC_ARM_REG_R0) == 1, cursor[0], digests[0]
