"""Test the storage reader against a small synthetic file, never a device."""
import os
from pathlib import Path
import random
import socket
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
SIZE = 1024 * 1024
SAMPLE = 65536


def read_exact(conn, count):
    data = bytearray()
    while len(data) < count:
        part = conn.recv(count - len(data))
        if not part:
            raise AssertionError('unexpected end of transfer')
        data.extend(part)
    return bytes(data)


class StorageSnapshotHelperTests(unittest.TestCase):
    def test_full_transfer_and_independent_samples(self):
        with tempfile.TemporaryDirectory(prefix='fracture-storage-helper-test-') as temp:
            temp = Path(temp)
            source = temp/'source'
            payload = random.Random(14).randbytes(SIZE)
            source.write_bytes(payload)
            exe = temp/'helper'
            subprocess.run(['cc', '-std=gnu99', '-Wall', '-Wextra', '-Werror',
                            '-DFRACTURE_STORAGE_TEST', '-DFRACTURE_STORAGE_BYTES=1048576UL',
                            str(ROOT/'device/diagnostics/storage_snapshot.c'), '-o', str(exe)], check=True)
            token = '01234567' + '89abcdef'*7
            env = dict(os.environ, FRACTURE_SNAPSHOT_TEST_SOURCE=str(source))
            with socket.socket() as server:
                server.bind(('127.0.0.1', 0))
                server.listen(1)
                server.settimeout(5)
                proc = subprocess.Popen([str(exe), '127.0.0.1', str(server.getsockname()[1]),
                                         token, str(SIZE), '--samples'], env=env,
                                        stdout=subprocess.PIPE, stderr=subprocess.PIPE)
                try:
                    conn, _ = server.accept()
                    with conn:
                        conn.settimeout(5)
                        self.assertEqual(read_exact(conn, 64), token.encode())
                        self.assertEqual(read_exact(conn, SIZE), payload)
                        state = int(token[:8], 16)
                        for _ in range(16):
                            state = (state * 1664525 + 1013904223) & 0xffffffff
                            offset = (state % (SIZE - SAMPLE)) & ~511
                            self.assertEqual(read_exact(conn, SAMPLE), payload[offset:offset+SAMPLE])
                        self.assertEqual(conn.recv(1), b'')
                    stdout, stderr = proc.communicate(timeout=5)
                    self.assertEqual(proc.returncode, 0, stderr)
                    self.assertIn(b'Transferred', stdout)
                finally:
                    if proc.poll() is None:
                        proc.kill()
                        proc.communicate()
            bad = subprocess.run([str(exe), '127.0.0.1', '1', 'not-a-token', str(SIZE)], env=env)
            self.assertNotEqual(bad.returncode, 0)


if __name__ == '__main__':
    unittest.main()
