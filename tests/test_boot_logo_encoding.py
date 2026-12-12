"""Exercise the offline boot-graphic encoder against the independent decoder."""
import importlib.util
from pathlib import Path
import random
import struct
import gzip
import subprocess
import sys
import tempfile
import unittest

from PIL import Image

ROOT = Path(__file__).resolve().parents[1]


def load(name, path):
    spec = importlib.util.spec_from_file_location(name, ROOT / 'tools' / path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


class BootLogoEncodingTests(unittest.TestCase):
    def test_repeat_literal_and_run_boundaries(self):
        encoder = load('boot_encoder', 'prepare-tomtom-boot-logo.py')
        decoder = load('boot_decoder', 'extract-tomtom-boot-logo.py')
        rng = random.Random(28)
        cases = [bytes([4]) * length for length in (1, 2, 3, 126, 127, 128, 255)]
        cases += [bytes(range(256)), bytes(rng.randrange(256) for _ in range(4096)),
                  bytes([1, 1, 2, 2, 3, 3, 3, 4]) * 40]
        palette = b''.join(struct.pack('<H', i) for i in range(256))
        for pixels in cases:
            with self.subTest(length=len(pixels)):
                body = struct.pack('>II', len(pixels), 1) + encoder.encode_rle(pixels)
                record = struct.pack('>II', len(body), 0) + body
                result = decoder.decode(palette + record, 0)
                expected = []
                for i in pixels:
                    expected.append((((i >> 11) & 31) * 255 // 31,
                                     ((i >> 5) & 63) * 255 // 63,
                                     (i & 31) * 255 // 31))
                self.assertEqual(list(result.getdata()), expected)

    def test_cli_keeps_the_next_graphic_at_its_original_offset(self):
        decoder = load('boot_decoder_cli', 'extract-tomtom-boot-logo.py')
        palette = b''.join(struct.pack('<H', i) for i in range(256))
        body_size = 500
        original = struct.pack('>IIII', body_size, 0, 10, 10) + bytes([100, 5])
        original += bytes(body_size + 8 - len(original))
        next_record = struct.pack('>IIII', 10, 80, 1, 1) + bytes([1, 8])
        bundle = palette + original + next_record + bytes(8)
        sections = [b'x', b'y', gzip.compress(bundle)]
        image = b'TTBL' + b''.join(struct.pack('<II', len(s), i) + s + bytes(16)
                                     for i, s in enumerate(sections))
        with tempfile.TemporaryDirectory() as tmp:
            folder = Path(tmp)
            (folder / 'system').write_bytes(image)
            Image.new('RGB', (10, 10), (0, 0, 255)).save(folder / 'edit.png')
            subprocess.run([sys.executable, str(ROOT / 'tools' / 'prepare-tomtom-boot-logo.py'),
                            str(folder / 'system'), str(folder / 'edit.png'),
                            str(folder / 'preview.png'), str(folder / 'record.bin')],
                           check=True, capture_output=True, text=True)
            record = (folder / 'record.bin').read_bytes()
            self.assertEqual(len(record), len(original))
            rebuilt = palette + record + next_record + bytes(8)
            self.assertEqual(decoder.decode(rebuilt, 80).tobytes(),
                             decoder.decode(bundle, 80).tobytes())
            self.assertEqual(decoder.decode(rebuilt, 0).tobytes(),
                             Image.open(folder / 'preview.png').convert('RGB').tobytes())

    def test_cli_uses_target_size_when_logo_is_not_first(self):
        palette = b''.join(struct.pack('<H', i) for i in range(256))
        first = struct.pack('>IIII', 500, 80, 1, 1) + bytes([1, 8]) + bytes(490)
        original = struct.pack('>IIII', 30, 0, 10, 10) + bytes([100, 5]) + bytes(20)
        bundle = palette + first + original + bytes(8)
        sections = [b'x', b'y', gzip.compress(bundle)]
        system = b'TTBL' + b''.join(struct.pack('<II', len(s), i) + s + bytes(16)
                                      for i, s in enumerate(sections))
        with tempfile.TemporaryDirectory() as tmp:
            folder = Path(tmp)
            (folder / 'system').write_bytes(system)
            Image.new('RGB', (10, 10), (0, 0, 255)).save(folder / 'edit.png')
            subprocess.run([sys.executable, str(ROOT / 'tools' / 'prepare-tomtom-boot-logo.py'),
                            str(folder / 'system'), str(folder / 'edit.png'),
                            str(folder / 'preview.png'), str(folder / 'record.bin')],
                           check=True, capture_output=True, text=True)
            self.assertEqual(len((folder / 'record.bin').read_bytes()), len(original))


if __name__ == '__main__':
    unittest.main()
