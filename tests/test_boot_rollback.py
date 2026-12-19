"""Run the real boot supervisor against temporary fake slots."""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

REPO = Path(__file__).resolve().parents[1]
BOOT = (REPO / 'device/scripts/boot.sh').read_text()


class BootRollbackTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix='fracture-boot-test-')
        self.addCleanup(self.temp.cleanup)
        self.base = Path(self.temp.name)
        self.root = self.base / 'root'
        self.root.mkdir()
        (self.root / 'releases').mkdir()
        (self.root / 'device-ip').write_text('192.0.2.1\n')
        (self.root / 'settings.cfg').write_text('preserved\n')
        (self.root / 'stock-start.sh').write_text('echo stock >> "' + str(self.base / 'events') + '"\n')
        bindir = self.base / 'bin'
        bindir.mkdir()
        for name in ('ifconfig', 'route', 'sleep', 'sync'):
            f = bindir / name
            f.write_text('#!/bin/sh\nexit 0\n')
            f.chmod(0o755)
        date = bindir / 'date'
        date.write_text('#!/bin/sh\necho 100\n')
        date.chmod(0o755)
        # Replace only the root and PID path so this fixture cannot touch a device.
        script = BOOT.replace('root=/mnt/sdcard/fracture-v3', 'root=' + str(self.root))
        script = script.replace('/tmp/fracture-supervisor.pid', str(self.base / 'supervisor.pid'))
        self.script = self.base / 'boot.sh'
        self.script.write_text(script)
        self.env = dict(os.environ, PATH=str(bindir) + ':' + os.environ['PATH'])

    def slot(self, name, body):
        path = self.root / 'releases' / name / 'fracture-device'
        path.parent.mkdir()
        path.write_text('#!/bin/sh\n' + body + '\n')
        path.chmod(0o755)

    def run_boot(self):
        return subprocess.run(['/bin/sh', str(self.script)], env=self.env,
                              text=True, capture_output=True, timeout=10)

    def test_repeated_crash_restores_previous_slot(self):
        self.slot('v2', 'echo new >> "' + str(self.base / 'events') + '"\nexit 1')
        self.slot('v1', 'echo old >> "' + str(self.base / 'events') + '"\ntouch "' + str(self.root / 'disabled') + '"')
        (self.root / 'current').write_text('v2\n')
        (self.root / 'previous').write_text('v1\n')
        result = self.run_boot()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual((self.root / 'current').read_text(), 'v1\n')
        self.assertEqual((self.base / 'events').read_text().splitlines(), ['new', 'new', 'new', 'old', 'stock'])
        self.assertEqual((self.root / 'settings.cfg').read_text(), 'preserved\n')

    def test_missing_new_executable_restores_previous(self):
        self.slot('v1', 'echo old >> "' + str(self.base / 'events') + '"\ntouch "' + str(self.root / 'disabled') + '"')
        (self.root / 'current').write_text('v2\n')
        (self.root / 'previous').write_text('v1\n')
        result = self.run_boot()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual((self.root / 'current').read_text(), 'v1\n')
        self.assertEqual((self.base / 'events').read_text().splitlines(), ['old', 'stock'])

    def test_missing_or_invalid_current_restores_previous(self):
        self.slot('v1', 'echo old >> "' + str(self.base / 'events') + '"\ntouch "' + str(self.root / 'disabled') + '"')
        (self.root / 'previous').write_text('v1\n')
        for value in (None, '', '../invalid'):
            with self.subTest(value=value):
                (self.root / 'disabled').unlink(missing_ok=True)
                (self.root / 'current').unlink(missing_ok=True)
                if value is not None:
                    (self.root / 'current').write_text(value + '\n')
                result = self.run_boot()
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual((self.root / 'current').read_text(), 'v1\n')
        self.assertEqual((self.base / 'events').read_text().splitlines(), ['old', 'stock'] * 3)

    def test_invalid_current_and_previous_uses_stock(self):
        (self.root / 'current').write_text('../invalid\n')
        (self.root / 'previous').write_text('../escape\n')
        result = self.run_boot()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual((self.base / 'events').read_text().splitlines(), ['stock'])

    def test_slot_changed_during_exit_is_not_rolled_back(self):
        events = str(self.base / 'events')
        current = str(self.root / 'current')
        self.slot('v1', 'echo old >> "' + events + '"\n'
                  'if test "$(wc -l < "' + events + '")" -eq 3; then echo v2 > "' + current + '"; fi\nexit 1')
        self.slot('v2', 'echo new >> "' + events + '"\ntouch "' + str(self.root / 'disabled') + '"')
        (self.root / 'current').write_text('v1\n')
        (self.root / 'previous').write_text('v0\n')
        result = self.run_boot()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual((self.root / 'current').read_text(), 'v2\n')
        self.assertEqual((self.base / 'events').read_text().splitlines(), ['old', 'old', 'old', 'new', 'stock'])

    def test_unsafe_or_unavailable_previous_uses_stock(self):
        for value in ('../escape', '.', 'v2', 'missing'):
            with self.subTest(value=value):
                (self.root / 'current').write_text('v2\n')
                (self.root / 'previous').write_text(value + '\n')
                result = self.run_boot()
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual((self.root / 'current').read_text(), 'v2\n')
        self.assertEqual((self.base / 'events').read_text().splitlines(), ['stock'] * 4)


if __name__ == '__main__':
    unittest.main()
