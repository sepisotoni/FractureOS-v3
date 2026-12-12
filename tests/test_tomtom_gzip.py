"""Verify preserved gzip metadata and rejection of malformed inputs."""
import gzip
import importlib.util
import io
import zlib
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location('tomtom_gzip', ROOT / 'tools/tomtom_gzip.py')
tool = importlib.util.module_from_spec(spec)
spec.loader.exec_module(tool)


class TomTomGzipTests(unittest.TestCase):
    def test_name_and_timestamp_are_preserved(self):
        output = io.BytesIO()
        with gzip.GzipFile(filename='general', mode='wb', fileobj=output, mtime=1199455915) as stream:
            stream.write(b'original data' * 20)
        original = output.getvalue()
        edited = tool.recompress(original, b'edited graphics' * 20)
        end = tool.header_end(original)
        self.assertEqual(edited[:end], original[:end])
        self.assertEqual(gzip.decompress(edited), b'edited graphics' * 20)

    def test_incomplete_corrupt_and_multiple_members_are_rejected(self):
        original = gzip.compress(b'payload', mtime=0)
        cases = [b'bad', original[:-1], original + original,
                 original[:-8] + b'\0' * 8]
        for data in cases:
            with self.subTest(length=len(data)):
                with self.assertRaises((ValueError, zlib.error)):
                    tool.recompress(data, b'new')
