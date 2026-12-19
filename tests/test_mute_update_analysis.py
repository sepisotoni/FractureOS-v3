"""Check the mute update analysis against private readbacks and altered inputs."""
import contextlib
import importlib.util
import io
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[1]
ARTIFACTS = ROOT / 'artifacts/boot-research'
REQUIRED = [ARTIFACTS / 'system.readback', ARTIFACTS / 'flash-after-logo-c7336101.bin']


@unittest.skipUnless(importlib.util.find_spec('unicorn') and all(p.is_file() for p in REQUIRED),
                     'Unicorn or private bootloader readbacks unavailable')
class MuteAnalysisTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        spec = importlib.util.spec_from_file_location('mute_analysis', ROOT / 'tools/analyze-tomtom-mute-update.py')
        cls.analysis = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(cls.analysis)
        cls.system = REQUIRED[0].read_bytes()
        cls.flash = REQUIRED[1].read_bytes()

    def test_mute_simulates_without_mutating_inputs(self):
        original = bytes(self.flash)
        with contextlib.redirect_stdout(io.StringIO()) as output:
            self.analysis.analyze(self.system, self.flash)
        self.assertIn('4 erase blocks and 114688 program calls', output.getvalue())
        self.assertEqual(self.flash, original)

    def test_unknown_bootloader_and_version_are_rejected(self):
        damaged = bytearray(self.flash)
        damaged[0xb050] ^= 0xff
        with self.assertRaises((ValueError, OSError)):
            self.analysis.analyze(self.system, damaged)
        damaged = bytearray(self.flash)
        damaged[0x3fff0] ^= 1
        with self.assertRaisesRegex(ValueError, 'expected the observed 5.5002'):
            self.analysis.analyze(self.system, damaged)


if __name__ == '__main__':
    unittest.main()
