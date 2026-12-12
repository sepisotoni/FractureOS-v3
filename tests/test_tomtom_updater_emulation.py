"""Exercise the real updater copy routine when private readbacks are present."""
import importlib.util
import gzip
from pathlib import Path
import struct
import unittest

ROOT = Path(__file__).resolve().parents[1]
ARTIFACTS = ROOT / 'artifacts/boot-research'


@unittest.skipUnless(importlib.util.find_spec('unicorn'), 'Unicorn is not installed')
@unittest.skipUnless((ARTIFACTS / 'flash-private-20261211.bin').is_file() and
                     (ARTIFACTS / 'system.readback').is_file(), 'private readbacks unavailable')
class UpdaterGraphicsTests(unittest.TestCase):
    def test_installed_and_edited_tables(self):
        spec = importlib.util.spec_from_file_location('updater_emulator',
                  ROOT / 'tools/emulate-tomtom-updater-graphics.py')
        emulator = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(emulator)
        system = (ARTIFACTS / 'system.readback').read_bytes()
        flash = (ARTIFACTS / 'flash-private-20261211.bin').read_bytes()
        record = (ARTIFACTS / 'fracture-logo-record.bin').read_bytes()
        extractor = emulator.load_tool('updater_test_extract', 'extract-tomtom-boot-logo.py')
        _, code = extractor.section(system, 1)
        _, compressed = extractor.section(system, 2)
        graphics = gzip.decompress(compressed)
        self.assertEqual(emulator.decompress_graphics(code, compressed, len(graphics)), graphics)
        with self.assertRaisesRegex(ValueError, 'output length'):
            emulator.decompress_graphics(code, compressed, len(graphics) - 1)
        with self.assertRaisesRegex(ValueError, 'output length'):
            emulator.decompress_graphics(code, compressed, len(graphics) + 1)
        gzip_tool = emulator.load_tool('updater_test_gzip', 'tomtom_gzip.py')
        modified_graphics = graphics[:512] + record + graphics[512 + len(record):]
        modified_compressed = gzip_tool.recompress(compressed, modified_graphics)
        self.assertEqual(emulator.decompress_graphics(code, modified_compressed, len(modified_graphics)), modified_graphics)
        with self.assertRaisesRegex(ValueError, 'rejected'):
            emulator.decompress_graphics(code, b'bad' + compressed[3:], len(graphics))
        _, initial_image = extractor.section(system, 0)
        self.assertEqual(emulator.trace_version_gate(code, initial_image, flash),
                         ((0x0403fff0, 0x3103fff0), False))
        newer = bytearray(initial_image)
        newer[0x3fff0:0x3fff7] = b'5.5002\x00'
        self.assertEqual(emulator.trace_version_gate(code, bytes(newer), flash),
                         ((0x0403fff0, 0x3103fff0), True))
        self.assertEqual(emulator.casablanca_cases(code), [(19, 4)] * 3)
        self.assertEqual(emulator.compare_versions(code, '5.5001', '5.5001'), 0)
        self.assertEqual(emulator.compare_versions(code, '5.5001', '5.5002'), 1)
        self.assertEqual(emulator.compare_versions(code, '5.5001', '5.5000'), 0)
        # The legacy comparator has a special zero-prefixed branch. This test
        # documents behavior only; it does not authorize an update or downgrade.
        self.assertEqual(emulator.compare_versions(code, '5.5001', '0.0001'), 1)
        self.assertEqual(emulator.exercise(system, flash), (22, 58321))
        self.assertEqual(emulator.exercise(system, flash, record), (22, 58321))
        # Build a synthetic container whose section 2 already holds the edited
        # logo. The selector does not inspect signatures; this is not firmware.
        inspector = emulator.load_tool('test_ttbl_inspector', 'inspect-ttbl.py')
        sections, trailer = inspector.parse(system)
        address, compressed, signature = sections[2]
        graphics = bytearray(gzip.decompress(compressed))
        graphics[512:512 + len(record)] = record
        sections[2] = (address, gzip.compress(graphics, mtime=0), signature)
        candidate = b'TTBL' + b''.join(
            struct.pack('<II', len(payload), addr) + payload + sig
            for addr, payload, sig in sections) + trailer
        self.assertEqual(emulator.exercise(candidate, flash, record), (22, 58321))
        with self.assertRaisesRegex(ValueError, 'source graphics'):
            emulator.exercise(candidate, flash)
        wrong_record = bytearray(record)
        wrong_record[16] ^= 1
        with self.assertRaisesRegex(ValueError, 'source graphics'):
            emulator.exercise(candidate, flash, bytes(wrong_record))
        with self.assertRaises(ValueError):
            emulator.exercise(system, flash, record[:-1])
        wrong_model = bytearray(flash)
        second = 0x28201 + 4694
        struct.pack_into('>I', wrong_model, second + 4, 0x123456)
        with self.assertRaisesRegex(ValueError, 'model class'):
            emulator.exercise(system, bytes(wrong_model))


if __name__ == '__main__':
    unittest.main()
