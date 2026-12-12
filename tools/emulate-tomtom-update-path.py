#!/usr/bin/env python3
"""Run the investigated updater path against a synthetic RAM-only flash.

Hardware detection, loader/signatures, display, flash command timing and
power-failure behavior are NOT emulated. Model case and version are supplied
for the experiment. No firmware output or physical device write is performed.
"""
import hashlib
import struct
from pathlib import Path

from unicorn import Uc, UC_ARCH_ARM, UC_MODE_ARM, UC_HOOK_CODE
from unicorn.arm_const import UC_ARM_REG_LR, UC_ARM_REG_PC, UC_ARM_REG_R0, UC_ARM_REG_R1, UC_ARM_REG_SP

UPDATER_HASH = '84f950cd5a1bfd9fe0807a3e8b4360769fd6209c0466ea8628b4917f09036785'
GEOMETRY = {0x8000: 0x8000, 0x10000: 0x10000, 0x20000: 0x10000, 0x30000: 0x10000}


def simulate(code, section0, compressed, flash, candidate_version):
    """Return simulated flash bytes and erase offsets; inputs stay unchanged."""
    if hashlib.sha256(code).hexdigest() != UPDATER_HASH or len(section0) != 0x40000 or len(flash) != 0x80000:
        raise ValueError('unexpected input build or length')
    version = candidate_version.encode('ascii')
    if len(version) != 6 or b'\0' in version or len(compressed) > 0x100000:
        raise ValueError('unexpected synthetic version or compressed size')
    staged = bytearray(section0)
    staged[0x3fff0:0x3fff7] = version + b'\0'
    simulated_flash = bytearray(flash)
    machine = Uc(UC_ARCH_ARM, UC_MODE_ARM)
    machine.mem_map(0, 0x80000)
    machine.mem_write(0, flash)
    machine.mem_map(0x04000000, 0x80000)
    machine.mem_write(0x04000000, flash)
    machine.mem_map(0x30000000, 0x1000000)
    machine.mem_map(0x31000000, 0x100000)
    machine.mem_write(0x31000000, bytes(staged))
    machine.mem_map(0x31200000, 0x100000)
    machine.mem_write(0x31200000, compressed)
    machine.mem_map(0x31700000, 0x20000)
    machine.mem_write(0x31700000, code)

    def call(address, r0=0, r1=0):
        machine.reg_write(UC_ARM_REG_R0, r0)
        machine.reg_write(UC_ARM_REG_R1, r1)
        machine.reg_write(UC_ARM_REG_SP, 0x30fe0000)
        machine.reg_write(UC_ARM_REG_LR, 0x3171f000)
        machine.emu_start(address, 0x3171f000, count=100000)
        if machine.reg_read(UC_ARM_REG_PC) != 0x3171f000:
            raise ValueError('initialization did not return')

    call(0x31700c3c)
    call(0x317062e8, 0x30880000, 0x30afffff)
    # Supply the already-inferred Casablanca model and case; this is not a
    # simulation or verification of the physical hardware-detection path.
    machine.mem_write(0x3000a9f8, struct.pack('<IH', 19, 4))
    erases, calls, branch = [], [0], []

    def hook(uc, address, size, context):
        if address == 0x31700094:  # same-version path, stop before returning
            branch.append('no update')
            uc.emu_stop()
            return
        if address == 0x317035f8:
            offset = uc.reg_read(UC_ARM_REG_R0) * 2
            if offset not in GEOMETRY:
                raise ValueError('unexpected simulated erase offset')
            simulated_flash[offset:offset + GEOMETRY[offset]] = b'\xff' * GEOMETRY[offset]
            erases.append(offset)
        elif address == 0x31703470:
            offset = uc.reg_read(UC_ARM_REG_R0) * 2
            value = uc.reg_read(UC_ARM_REG_R1) & 0xffff
            if not 0x8000 <= offset <= 0x3fffe:
                raise ValueError('unexpected simulated program offset')
            old = int.from_bytes(simulated_flash[offset:offset + 2], 'little')
            if old & value != value:
                raise ValueError('simulated NOR program requires an erase')
            simulated_flash[offset:offset + 2] = value.to_bytes(2, 'little')
            calls[0] += 1
        # Display and progress functions are intentionally stubbed, as are
        # individual erase/program routines. The actual decompressor and
        # graphics-selection routines still execute in ARM emulation.
        uc.reg_write(UC_ARM_REG_PC, uc.reg_read(UC_ARM_REG_LR))

    for address in (0x31700094, 0x31703100, 0x317032e8, 0x31702b0c,
                    0x31702b84, 0x317035f8, 0x31703470):
        machine.hook_add(UC_HOOK_CODE, hook, begin=address, end=address)
    machine.reg_write(UC_ARM_REG_SP, 0x30fe0000)
    machine.emu_start(0x3170005c, 0x31700210, count=150000000)
    if branch == ['no update']:
        return bytes(simulated_flash), erases, calls[0], False
    if machine.reg_read(UC_ARM_REG_PC) != 0x31700210:
        raise ValueError('emulated update did not reach post-program point')
    return bytes(simulated_flash), erases, calls[0], True
