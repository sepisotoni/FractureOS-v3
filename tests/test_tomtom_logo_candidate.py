"""Verify the device-pinned experimental TTBL builder without device writes."""
import importlib.util
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
ARTIFACTS = ROOT / 'artifacts/boot-research'
SIGNER = Path('/home/sepisotoni/projects/LeddaZ-OpenTom/tools/mkttimage')


@unittest.skipUnless(importlib.util.find_spec('unicorn') and SIGNER.is_file() and
                     (ARTIFACTS / 'system.readback').is_file() and
                     (ARTIFACTS / 'flash-private-20261211.bin').is_file() and
                     (ARTIFACTS / 'fracture-logo-record.bin').is_file(),
                     'Unicorn, signer or private readbacks unavailable')
class CandidateTests(unittest.TestCase):
    def test_build_refuses_overwrite_and_unknown_source(self):
        with tempfile.TemporaryDirectory(prefix='logo-candidate-test-') as tmp:
            output = Path(tmp) / 'candidate.ttbl'
            arguments = [sys.executable, str(ROOT / 'tools/build-tomtom-logo-candidate.py'),
                         str(ARTIFACTS / 'system.readback'),
                         str(ARTIFACTS / 'flash-private-20261211.bin'),
                         str(ARTIFACTS / 'fracture-logo-record.bin'),
                         str(SIGNER), str(output)]
            subprocess.run(arguments, check=True, capture_output=True, text=True)
            self.assertTrue(output.is_file())
            self.assertEqual(output.stat().st_mode & 0o777, 0o600)
            initial = output.read_bytes()
            again = subprocess.run(arguments, capture_output=True, text=True)
            self.assertNotEqual(again.returncode, 0)
            self.assertEqual(output.read_bytes(), initial)
            altered_source = Path(tmp) / 'different-system'
            source = bytearray((ARTIFACTS / 'system.readback').read_bytes())
            source[-1] ^= 1
            altered_source.write_bytes(source)
            bad_output = Path(tmp) / 'bad.ttbl'
            arguments[2] = str(altered_source)
            arguments[-1] = str(bad_output)
            rejected = subprocess.run(arguments, capture_output=True, text=True)
            self.assertNotEqual(rejected.returncode, 0)
            self.assertFalse(bad_output.exists())
            arguments[2] = str(ARTIFACTS / 'system.readback')
            arguments[-1] = str(Path(tmp) / 'SYSTEM')
            reserved = subprocess.run(arguments, capture_output=True, text=True)
            self.assertNotEqual(reserved.returncode, 0)
            self.assertFalse((Path(tmp) / 'SYSTEM').exists())
