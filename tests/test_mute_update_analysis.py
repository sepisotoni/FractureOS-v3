"""Check the mute update analysis against private readbacks and altered inputs."""
import contextlib
import importlib.util
import io
import os
from pathlib import Path
import tempfile
import unittest
import zlib

ROOT = Path(__file__).resolve().parents[1]
ARTIFACTS = ROOT / 'artifacts/boot-research'
REQUIRED = [ARTIFACTS / 'system.readback', ARTIFACTS / 'flash-after-logo-c7336101.bin']
LOGO_SYSTEM = ARTIFACTS / 'experimental-logo-5.5002.ttbl'
SIGNER = Path(os.environ.get('FRACTURE_SDK', '/home/sepisotoni/projects/LeddaZ-OpenTom')) / 'tools/mkttimage'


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

    @unittest.skipUnless(LOGO_SYSTEM.is_file() and SIGNER.is_file(), 'private logo image or SDK unavailable')
    def test_review_copy_preserves_other_sections_and_rejects_overwrite(self):
        source = LOGO_SYSTEM.read_bytes()
        with self.assertRaisesRegex(ValueError, 'exact installed'):
            self.analysis.candidate(self.system, self.flash, SIGNER)
        with contextlib.redirect_stdout(io.StringIO()):
            data = self.analysis.candidate(source, self.flash, SIGNER)
        self.assertEqual(data[:12], source[:12])
        self.assertEqual(data[12 + 0x40000 + 16:], source[12 + 0x40000 + 16:])
        before, after = (part[12:12 + 0x40000] for part in (source, data))
        self.assertEqual(before[:0xb000], after[:0xb000])
        self.assertEqual(after[0x28000:], before[0x28000:0x3fff0] + b'5.5003' + before[0x3fff6:])
        code = zlib.decompress(before[0xb000:], 31)
        self.assertEqual(zlib.decompress(after[0xb000:], 31),
                         code[:0x16c] + bytes.fromhex('0000a0e1') + code[0x170:])
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / 'review.ttbl'
            with self.assertRaises(ValueError):
                self.analysis.save_private(path.with_name('SYSTEM'), data)
            self.analysis.save_private(path, data)
            self.assertEqual(path.stat().st_mode & 0o777, 0o600)
            with self.assertRaises(FileExistsError):
                self.analysis.save_private(path, b'incomplete')
            self.assertEqual(path.read_bytes(), data)


if __name__ == '__main__':
    unittest.main()
