"""Exercise TTBL boundary handling and optional real legacy-signer checks."""
import importlib.util
from pathlib import Path
import struct
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location('ttbl', ROOT / 'tools/inspect-ttbl.py')
ttbl = importlib.util.module_from_spec(spec)
spec.loader.exec_module(ttbl)


class TTBLInspectionTests(unittest.TestCase):
    def test_parse_rejects_truncation_and_trailing_bytes(self):
        image = b'TTBL' + struct.pack('<II', 3, 123) + b'abc' + bytes(16) + bytes(12)
        entries, _ = ttbl.parse(image)
        self.assertEqual(entries[0][:2], (123, b'abc'))
        for broken in (image[:-1], image + b'x', image[:12]):
            with self.subTest(length=len(broken)), self.assertRaises(ValueError):
                ttbl.parse(broken)

    def test_detects_changed_payload_against_legacy_signer(self):
        signer = Path('/home/sepisotoni/projects/LeddaZ-OpenTom/tools/mkttimage')
        if not signer.is_file():
            self.skipTest('local legacy signer is not installed')
        with tempfile.TemporaryDirectory() as tmp:
            temp = Path(tmp)
            (temp / 'first').write_bytes(b'first payload')
            (temp / 'second').write_bytes(b'second payload')
            image = subprocess.run([str(signer), str(temp / 'first'), str(temp / 'second')],
                                   check=True, capture_output=True).stdout
            path = temp / 'test-image'
            path.write_bytes(image)
            cmd = [sys.executable, str(ROOT / 'tools/inspect-ttbl.py'), str(path),
                   '--signer', str(signer)]
            self.assertEqual(subprocess.run(cmd, capture_output=True).returncode, 0)
            changed = bytearray(image)
            changed[12] ^= 1
            path.write_bytes(changed)
            result = subprocess.run(cmd, capture_output=True, text=True)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn('MISMATCH', result.stdout)


if __name__ == '__main__':
    unittest.main()
