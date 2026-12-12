#!/usr/bin/env python3
"""Trace two 5.5001 updater flash command routines in emulator RAM only.

Requires Unicorn and Pillow. This does not model a NOR device, flash timing,
interrupts, a full update or recovery. It never connects to a TomTom.
"""
import argparse
import hashlib
import importlib.util
from pathlib import Path

from unicorn import Uc, UC_ARCH_ARM, UC_MODE_ARM, UC_HOOK_CODE, UC_HOOK_MEM_WRITE, UC_HOOK_MEM_READ
from unicorn.arm_const import UC_ARM_REG_LR, UC_ARM_REG_PC, UC_ARM_REG_R0, UC_ARM_REG_R1, UC_ARM_REG_R6, UC_ARM_REG_SP

BASE = 0x31700000
EXPECTED_SHA256 = '84f950cd5a1bfd9fe0807a3e8b4360769fd6209c0466ea8628b4917f09036785'


def trace(code, entry, halfword_index, value):
    if hashlib.sha256(code).hexdigest() != EXPECTED_SHA256:
        raise ValueError('unexpected updater code')
    if entry not in (0x35f8, 0x3470) or not 0 <= halfword_index < 0x40000:
        raise ValueError('unsupported routine or flash address')
    machine = Uc(UC_ARCH_ARM, UC_MODE_ARM)
    machine.mem_map(0, 0x80000)
    machine.mem_write(0, bytes([0xff]) * 0x80000)
    machine.mem_map(0x30000000, 0x200000)
    machine.mem_map(BASE, 0x20000)
    machine.mem_write(BASE, code)
    machine.mem_write(0x30000094, bytes(4))  # simulated flash base = 0
    machine.reg_write(UC_ARM_REG_R0, halfword_index)
    machine.reg_write(UC_ARM_REG_R1, value)
    machine.reg_write(UC_ARM_REG_SP, 0x301f0000)
    machine.reg_write(UC_ARM_REG_LR, BASE + 0x1f000)
    writes = []
    machine.hook_add(UC_HOOK_MEM_WRITE,
                     lambda uc, access, address, size, data, ctx: writes.append((address, size, data)),
                     begin=0, end=0x7ffff)

    def skip_poll(uc, address, size, context):
        uc.reg_write(UC_ARM_REG_PC, uc.reg_read(UC_ARM_REG_LR))

    machine.hook_add(UC_HOOK_CODE, skip_poll, begin=BASE + 0x3440, end=BASE + 0x3440)
    machine.emu_start(BASE + entry, BASE + 0x1f000, count=1000)
    if machine.reg_read(UC_ARM_REG_PC) != BASE + 0x1f000:
        raise ValueError('flash command routine did not return')
    return writes


def trace_main_loop(code, staged_image):
    """Trace the updater's selected erase/program calls with hardware stubbed."""
    if hashlib.sha256(code).hexdigest() != EXPECTED_SHA256 or len(staged_image) != 0x40000:
        raise ValueError('unexpected updater code or staged image')
    machine = Uc(UC_ARCH_ARM, UC_MODE_ARM)
    machine.mem_map(0x30000000, 0x200000)
    machine.mem_map(0x31000000, 0x40000)
    machine.mem_map(BASE, 0x20000)
    machine.mem_write(BASE, code)
    machine.mem_write(0x31000000, staged_image)
    machine.mem_write(0x30000000, (0x31000000).to_bytes(4, 'little'))
    machine.reg_write(UC_ARM_REG_R0, 0x4000)  # set by instruction before entry
    machine.reg_write(UC_ARM_REG_SP, 0x301f0000)
    erases, programs = [], []

    def stub(uc, address, size, context):
        if address == BASE + 0x35f8:
            erases.append(uc.reg_read(UC_ARM_REG_R0))
        elif address == BASE + 0x3470:
            programs.append((uc.reg_read(UC_ARM_REG_R0), uc.reg_read(UC_ARM_REG_R1)))
        uc.reg_write(UC_ARM_REG_PC, uc.reg_read(UC_ARM_REG_LR))

    for offset in (0x35f8, 0x3470, 0x2b84):
        machine.hook_add(UC_HOOK_CODE, stub, begin=BASE + offset, end=BASE + offset)
    machine.emu_start(BASE + 0x190, BASE + 0x210, count=3000000)
    if machine.reg_read(UC_ARM_REG_PC) != BASE + 0x210:
        raise ValueError('update loop did not reach its end')
    return erases, programs


def observe_poll(code, responses, expected, instruction_limit=200):
    """Run the actual completion poll with a synthetic sequence of reads."""
    if hashlib.sha256(code).hexdigest() != EXPECTED_SHA256 or not responses:
        raise ValueError('unexpected updater code or empty response sequence')
    if any(not 0 <= value <= 0xffff for value in responses) or not 0 <= expected <= 0xffff:
        raise ValueError('poll values must be halfwords')
    machine = Uc(UC_ARCH_ARM, UC_MODE_ARM)
    machine.mem_map(0, 0x80000)
    machine.mem_map(0x30000000, 0x200000)
    machine.mem_map(BASE, 0x20000)
    machine.mem_write(BASE, code)
    machine.mem_write(0x30000094, bytes(4))
    machine.reg_write(UC_ARM_REG_R0, 0x10000)
    machine.reg_write(UC_ARM_REG_R1, expected)
    machine.reg_write(UC_ARM_REG_SP, 0x301f0000)
    machine.reg_write(UC_ARM_REG_LR, BASE + 0x1f000)
    reads = []

    def synthetic_read(uc, access, address, size, value, context):
        result = responses[min(len(reads), len(responses) - 1)]
        reads.append(result)
        uc.mem_write(address, result.to_bytes(2, 'little'))

    machine.hook_add(UC_HOOK_MEM_READ, synthetic_read, begin=0x20000, end=0x20001)
    machine.emu_start(BASE + 0x3440, BASE + 0x1f000, count=instruction_limit)
    return machine.reg_read(UC_ARM_REG_PC) == BASE + 0x1f000, reads


def trace_post_program(code, model_flag):
    """Trace post-program dispatch up to the caller's frame restore.

    The optional model helper and delay routine are intercepted, not run.
    This neither performs nor proves a reboot or readback.
    """
    if hashlib.sha256(code).hexdigest() != EXPECTED_SHA256 or model_flag not in (0, 1):
        raise ValueError('unexpected updater code or model flag')
    machine = Uc(UC_ARCH_ARM, UC_MODE_ARM)
    machine.mem_map(0x30000000, 0x200000)
    machine.mem_map(BASE, 0x20000)
    machine.mem_write(BASE, code)
    machine.mem_write(0x3000a9f8 + 55, bytes([model_flag]))
    machine.reg_write(UC_ARM_REG_R6, 0x3000a9f8)
    machine.reg_write(UC_ARM_REG_SP, 0x301f0000)
    calls = []

    def stub(uc, address, size, context):
        calls.append((address - BASE, uc.reg_read(UC_ARM_REG_R0)))
        uc.reg_write(UC_ARM_REG_PC, uc.reg_read(UC_ARM_REG_LR))

    for offset in (0x12bfc, 0x118c):
        machine.hook_add(UC_HOOK_CODE, stub, begin=BASE + offset, end=BASE + offset)
    machine.emu_start(BASE + 0x210, BASE + 0x224, count=100)
    if machine.reg_read(UC_ARM_REG_PC) != BASE + 0x224:
        raise ValueError('post-program dispatch did not reach frame restore')
    return calls


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('system', type=Path)
    args = parser.parse_args()
    path = Path(__file__).with_name('extract-tomtom-boot-logo.py')
    spec = importlib.util.spec_from_file_location('extract_boot_logo', path)
    extractor = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(extractor)
    _, code = extractor.section(args.system.read_bytes(), 1)
    for name, entry in (('erase', 0x35f8), ('program', 0x3470)):
        events = trace(code, entry, 0x10000, 0x1234)
        print(name, ' '.join(f'[{address:#x}]={value:#06x}/{size}'
                            for address, size, value in events))
    _, image = extractor.section(args.system.read_bytes(), 0)
    erases, programs = trace_main_loop(code, image)
    print('main loop erase byte offsets:', ', '.join(hex(index * 2) for index in erases))
    print(f'main loop program calls: {len(programs)}, byte offsets '
          f'{programs[0][0] * 2:#x} through {programs[-1][0] * 2 + 1:#x}')
    done, reads = observe_poll(code, [0, 0, 0xffff], 0xffff)
    stuck, nonmatching = observe_poll(code, [0], 0xffff)
    print(f'poll: delayed matching value returned={done} after {len(reads)} reads; '
          f'nonmatching value returned={stuck} after {len(nonmatching)} reads (bounded test)')
    for flag in (0, 1):
        calls = trace_post_program(code, flag)
        print(f'post-program model flag {flag}: helper calls '
              + ', '.join(f'{offset:#x}(r0={value:#x})' for offset, value in calls))
    print('Emulated memory writes only; polling stubbed; no physical flash accessed.')


if __name__ == '__main__':
    main()
