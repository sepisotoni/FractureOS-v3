"""Exercise host-side transfer binding without a physical TomTom."""
import shlex
import sys
import tempfile
import unittest
import urllib.request
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / 'tools'))
from tomtom import TomTom


class FakeDevice(TomTom):
    class Socket:
        def getsockname(self):
            return ('127.0.0.1', 12345)

    def __init__(self):
        self.host = '127.0.0.1'
        self.sock = self.Socket()
        self.transferred = None

    def checked(self, command, timeout=None):
        args = shlex.split(command)
        self.destination = args[7]
        self.url = args[8]
        with urllib.request.urlopen(self.url, timeout=timeout) as response:
            self.transferred = response.read()


class TransferTests(unittest.TestCase):
    def test_upload_uses_device_connection_interface(self):
        with tempfile.TemporaryDirectory() as directory:
            source = Path(directory) / 'payload'
            source.write_bytes(b'private device payload')
            device = FakeDevice()
            device.upload(source, '/tmp/test-payload')
        self.assertEqual(device.destination, '/tmp/test-payload')
        self.assertTrue(device.url.startswith('http://127.0.0.1:'))
        self.assertEqual(device.transferred, b'private device payload')


if __name__ == '__main__':
    unittest.main()
