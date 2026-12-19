"""Fail closed when the device has unexpected active storage writers."""
import importlib.util
from pathlib import Path
import sys
import unittest

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT/'tools'))
spec = importlib.util.spec_from_file_location('storage_snapshot', ROOT/'tools/snapshot-device-storage.py')
snapshot = importlib.util.module_from_spec(spec)
spec.loader.exec_module(snapshot)


class FakeDevice:
    def __init__(self, descriptors):
        self.descriptors = descriptors

    def checked(self, command):
        return ('PID USER VSZ STAT COMMAND\n'
                '1 root 1900 S {init} /bin/sh /init\n'
                '202 root 1892 T /bin/sh /mnt/sdcard/fracture-v3/boot.sh\n'
                '214 root 2624 T {fracture-device} /mnt/sdcard/fracture-device\n')

    def command(self, command):
        return (0 if self.descriptors else 1), self.descriptors


def fd(pid, target='/mnt/sdcard/opentom/logs/start.log'):
    return f'l-wx------ 1 64 Dec 13 07:39 /proc/{pid}/fd/1 -> {target}\n'


class StorageAuditTests(unittest.TestCase):
    def test_expected_paused_writers_only(self):
        snapshot.audit(FakeDevice(fd(1)+fd(202)+fd(214)), 214, 202)

    def test_unknown_or_missing_writer_is_rejected(self):
        for descriptors in (fd(1)+fd(202)+fd(214)+fd(999), fd(1)+fd(202), ''):
            with self.subTest(descriptors=descriptors), self.assertRaises(RuntimeError):
                snapshot.audit(FakeDevice(descriptors), 214, 202)


if __name__ == '__main__':
    unittest.main()
