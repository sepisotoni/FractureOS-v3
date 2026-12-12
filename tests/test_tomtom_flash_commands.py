"""Check updater command traces without accessing flash hardware."""
import importlib.util
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[1]
SYSTEM = ROOT / 'artifacts/boot-research/system.readback'


def load(name, filename):
    spec = importlib.util.spec_from_file_location(name, ROOT / 'tools' / filename)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


@unittest.skipUnless(importlib.util.find_spec('unicorn') and SYSTEM.is_file(),
                     'Unicorn or private system readback unavailable')
class FlashCommandTraceTests(unittest.TestCase):
    def test_erase_and_program_sequences(self):
        trace = load('trace_flash', 'trace-tomtom-flash-commands.py')
        extract = load('extract_flash', 'extract-tomtom-boot-logo.py')
        _, code = extract.section(SYSTEM.read_bytes(), 1)
        self.assertEqual(trace.trace(code, 0x35f8, 0x10000, 0x1234), [
            (0xaaa, 2, 0xaaaa), (0x554, 2, 0x5555), (0xaaa, 2, 0x8080),
            (0xaaa, 2, 0xaaaa), (0x554, 2, 0x5555), (0x20000, 2, 0x3030)])
        self.assertEqual(trace.trace(code, 0x3470, 0x10000, 0x1234), [
            (0xaaa, 2, 0xaaaa), (0x554, 2, 0x5555),
            (0xaaa, 2, 0xa0a0), (0x20000, 2, 0x1234)])
        with self.assertRaises(ValueError):
            trace.trace(code[:-1], 0x3470, 0x10000, 0x1234)

    def test_updater_loop_visits_entire_flash_range(self):
        trace = load('trace_flash_loop', 'trace-tomtom-flash-commands.py')
        extract = load('extract_flash_loop', 'extract-tomtom-boot-logo.py')
        _, code = extract.section(SYSTEM.read_bytes(), 1)
        _, image = extract.section(SYSTEM.read_bytes(), 0)
        erases, programs = trace.trace_main_loop(code, image)
        self.assertEqual(erases, [0x4000, 0x8000, 0x10000, 0x18000])
        self.assertEqual(len(programs), 0x1c000)
        for offset, (index, value) in enumerate(programs, start=0x4000):
            self.assertEqual(index, offset)
            self.assertEqual(value, int.from_bytes(image[index * 2:index * 2 + 2], 'little'))

    def test_completion_poll_waits_until_value_matches(self):
        trace = load('trace_flash_poll', 'trace-tomtom-flash-commands.py')
        extract = load('extract_flash_poll', 'extract-tomtom-boot-logo.py')
        _, code = extract.section(SYSTEM.read_bytes(), 1)
        done, reads = trace.observe_poll(code, [0, 0, 0xffff], 0xffff)
        self.assertTrue(done)
        self.assertEqual(reads, [0, 0, 0xffff])
        done, reads = trace.observe_poll(code, [0], 0xffff)
        self.assertFalse(done)
        self.assertGreater(len(reads), 3)

    def test_post_program_branch_for_both_model_flags(self):
        trace = load('trace_flash_dispatch', 'trace-tomtom-flash-commands.py')
        extract = load('extract_flash_dispatch', 'extract-tomtom-boot-logo.py')
        _, code = extract.section(SYSTEM.read_bytes(), 1)
        zero = trace.trace_post_program(code, 0)
        one = trace.trace_post_program(code, 1)
        self.assertEqual(zero, [(0x118c, 2000)])
        self.assertEqual([offset for offset, _ in one], [0x12bfc, 0x118c])
        self.assertEqual(one[-1][1], 2000)
