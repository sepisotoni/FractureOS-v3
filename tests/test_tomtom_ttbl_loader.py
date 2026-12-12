"""Exercise the saved bootloader's TTBL signature comparison offline."""
import gzip
import importlib.util
from pathlib import Path
import struct
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
ARTIFACTS = ROOT / 'artifacts/boot-research'
SIGNER = Path('/home/sepisotoni/projects/LeddaZ-OpenTom/tools/mkttimage')


def load(name, filename):
    spec = importlib.util.spec_from_file_location(name, ROOT / 'tools' / filename)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


@unittest.skipUnless(importlib.util.find_spec('unicorn') and
                     (ARTIFACTS / 'system.readback').is_file() and
                     (ARTIFACTS / 'flash-private-20261211.bin').is_file(),
                     'Unicorn or private readbacks unavailable')
class LoaderTests(unittest.TestCase):
    def test_original_truncation_and_trailing_bytes(self):
        loader = load('loader_bounds', 'emulate-tomtom-ttbl-loader.py')
        system = (ARTIFACTS / 'system.readback').read_bytes()
        flash = (ARTIFACTS / 'flash-private-20261211.bin').read_bytes()
        self.assertEqual(loader.verify(flash, system), (True, len(system), 8))
        for length in (0, 4, 10, 100, 262155, len(system) - 1):
            with self.subTest(length=length):
                self.assertFalse(loader.verify(flash, system[:length])[0])
        # The ARM routine accepts trailing bytes; callers requiring a complete
        # image must compare the consumed byte count with the actual length.
        result = loader.verify(flash, system + b'\0')
        self.assertEqual(result, (True, len(system), 8))
        self.assertNotEqual(result[1], len(system) + 1)

    @unittest.skipUnless(SIGNER.is_file(), 'OpenTom signer unavailable')
    def test_original_edited_and_corrupt_inputs(self):
        loader = load('loader', 'emulate-tomtom-ttbl-loader.py')
        parser = load('loader_parser', 'inspect-ttbl.py')
        gzip_tool = load('loader_gzip', 'tomtom_gzip.py')
        system = (ARTIFACTS / 'system.readback').read_bytes()
        flash = (ARTIFACTS / 'flash-private-20261211.bin').read_bytes()
        record = (ARTIFACTS / 'fracture-logo-record.bin').read_bytes()
        self.assertEqual(loader.verify(flash, system), (True, len(system), 8))

        entries, trailer = parser.parse(system)
        address, compressed, signature = entries[2]
        graphics = gzip.decompress(compressed)
        edited = gzip_tool.recompress(compressed, graphics[:512] + record + graphics[512 + len(record):])
        with tempfile.TemporaryDirectory(prefix='ttbl-loader-test-') as temp:
            new_signature = parser.legacy_signature(SIGNER, edited, Path(temp))
        entries[2] = (address, edited, new_signature)
        candidate = b'TTBL' + b''.join(struct.pack('<II', len(p), a) + p + sig
                                      for a, p, sig in entries) + trailer
        self.assertEqual(loader.verify(flash, candidate), (True, len(candidate), 8))

        bad_payload = bytearray(candidate)
        section2 = 4 + sum(24 + len(entries[i][1]) for i in range(2))
        bad_payload[section2 + 8 + 50] ^= 1
        self.assertFalse(loader.verify(flash, bytes(bad_payload))[0])
        bad_signature = bytearray(candidate)
        bad_signature[section2 + 8 + len(edited)] ^= 1
        self.assertFalse(loader.verify(flash, bytes(bad_signature))[0])
