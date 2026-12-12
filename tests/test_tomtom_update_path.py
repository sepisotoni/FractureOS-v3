"""Exercise the investigated updater path using only synthetic RAM flash."""
import gzip
import importlib.util
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[1]
ARTIFACTS = ROOT / 'artifacts/boot-research'


def load(name, filename):
    spec = importlib.util.spec_from_file_location(name, ROOT / 'tools' / filename)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


@unittest.skipUnless(importlib.util.find_spec('unicorn') and
                     (ARTIFACTS / 'system.readback').is_file() and
                     (ARTIFACTS / 'flash-private-20261211.bin').is_file(),
                     'Unicorn or private readbacks unavailable')
class UpdatePathTests(unittest.TestCase):
    def test_version_gate_and_edited_flash_difference(self):
        extract = load('update_path_extract', 'extract-tomtom-boot-logo.py')
        emulator = load('update_path_emulator', 'emulate-tomtom-update-path.py')
        gzip_tool = load('update_path_gzip', 'tomtom_gzip.py')
        system = (ARTIFACTS / 'system.readback').read_bytes()
        flash = (ARTIFACTS / 'flash-private-20261211.bin').read_bytes()
        record = (ARTIFACTS / 'fracture-logo-record.bin').read_bytes()
        _, image = extract.section(system, 0)
        _, code = extract.section(system, 1)
        _, compressed = extract.section(system, 2)
        graphics = gzip.decompress(compressed)
        edited = gzip_tool.recompress(compressed, graphics[:512] + record + graphics[512 + len(record):])

        same, erases, calls, did_update = emulator.simulate(code, image, compressed, flash, '5.5001')
        self.assertEqual((same, erases, calls, did_update), (flash, [], 0, False))
        original, erases, calls, did_update = emulator.simulate(code, image, compressed, flash, '5.5002')
        self.assertTrue(did_update)
        self.assertEqual(erases, [0x8000, 0x10000, 0x20000, 0x30000])
        self.assertEqual(calls, 114688)
        self.assertEqual(sum(a != b for a, b in zip(original, flash)), 1)
        self.assertEqual(original[0x3fff0:0x3fff6], b'5.5002')
        changed, new_erases, new_calls, did_update = emulator.simulate(code, image, edited, flash, '5.5002')
        self.assertTrue(did_update)
        self.assertEqual((new_erases, new_calls), (erases, calls))
        start, end = 0x28201, 0x28201 + len(record)
        self.assertEqual(changed[:start], original[:start])
        self.assertEqual(changed[end:], original[end:])
        self.assertEqual(changed[start:end], record)
        self.assertNotEqual(changed[start:end], original[start:end])
        # An older image does not pass the tested gate once this synthetic
        # newer version is installed; this does not prove physical rollback.
        updater = load('update_path_gate', 'emulate-tomtom-updater-graphics.py')
        _, enters_update = updater.trace_version_gate(code, image, changed)
        self.assertFalse(enters_update)
