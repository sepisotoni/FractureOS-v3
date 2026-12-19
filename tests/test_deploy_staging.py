"""Exercise actual release staging commands on temporary storage, never on a device."""
import hashlib
import importlib.util
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

REPO = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(REPO / 'tools'))
spec = importlib.util.spec_from_file_location('fracture_deploy_staging', REPO / 'tools/deploy-device.py')
deploy = importlib.util.module_from_spec(spec)
spec.loader.exec_module(deploy)


class LocalDevice:
    def __init__(self):
        self.copies = 0
        self.fail_copy = 0
        self.corrupt_readback = False

    def command(self, command):
        result = subprocess.run(command, shell=True, capture_output=True, text=True)
        return result.returncode, result.stdout

    def checked(self, command):
        if command.startswith('cp '):
            self.copies += 1
            if self.copies == self.fail_copy:
                raise RuntimeError('simulated transfer interruption')
        result = subprocess.run(command, shell=True, capture_output=True, text=True)
        if result.returncode:
            raise RuntimeError('device command failed: ' + command)
        return result.stdout

    def download(self, source, destination, probe):
        data = Path(source).read_bytes()
        destination.write_bytes(data)
        if self.corrupt_readback:
            return hashlib.sha256(data + b'corrupt').hexdigest()
        return hashlib.sha256(data).hexdigest()


class ReleaseStagingTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory(prefix='fracture-stage-test-')
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name) / 'device'
        self.root.mkdir()
        (self.root / 'releases').mkdir()
        (self.root / 'settings.cfg').write_text('owner settings\n')
        self.stage = Path(self.tmp.name) / 'incoming'
        self.backup = Path(self.tmp.name) / 'backup'
        self.stage.mkdir()
        self.backup.mkdir()
        self.payloads = {
            'fracture-device': b'new executable', 'platform-probe': b'new probe',
            'faces/clock.face': b'face data', 'themes/theme.theme': b'theme data',
            'ui/font.bin': b'font data', 'boot.sh': b'shared boot',
        }
        for name, data in self.payloads.items():
            path = self.stage / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(data)
        self.expected = {name: hashlib.sha256(data).hexdigest() for name, data in self.payloads.items()}
        self.device = LocalDevice()
        self.old_root = deploy.ROOT
        deploy.ROOT = str(self.root)
        self.addCleanup(setattr, deploy, 'ROOT', self.old_root)

    def run_stage(self):
        return deploy.stage_release(self.device, 'v1.2.3', str(self.stage), self.payloads,
                                    self.expected, 'unused-probe', self.backup)

    def test_complete_verified_release_and_existing_retry(self):
        destination = Path(self.run_stage())
        self.assertEqual((destination / 'faces/clock.face').read_bytes(), b'face data')
        self.assertFalse((destination / 'boot.sh').exists())
        self.assertFalse(list((self.root / 'releases').glob('.stage-*')))
        self.assertEqual(self.run_stage(), str(destination))
        self.assertEqual((self.root / 'settings.cfg').read_text(), 'owner settings\n')

    def test_interrupted_copy_leaves_no_partial_release_and_can_retry(self):
        self.device.fail_copy = 2
        with self.assertRaisesRegex(RuntimeError, 'interruption'):
            self.run_stage()
        self.assertFalse((self.root / 'releases/v1.2.3').exists())
        self.assertFalse(list((self.root / 'releases').glob('.stage-*')))
        self.device.fail_copy = 0
        self.assertTrue(Path(self.run_stage()).is_dir())

    def test_corruption_fails_before_activation(self):
        self.device.corrupt_readback = True
        with self.assertRaisesRegex(RuntimeError, 'verification failed'):
            self.run_stage()
        self.assertFalse((self.root / 'releases/v1.2.3').exists())
        self.assertFalse(list((self.root / 'releases').glob('.stage-*')))

    def test_existing_release_mismatch_is_preserved(self):
        destination = Path(self.run_stage())
        (destination / 'fracture-device').write_bytes(b'existing data')
        with self.assertRaisesRegex(RuntimeError, 'differs'):
            self.run_stage()
        self.assertEqual((destination / 'fracture-device').read_bytes(), b'existing data')

    def test_filename_is_copied_without_shell_interpretation(self):
        name = "faces/clock;touch PWNED.face"
        (self.stage / name).write_bytes(b'data')
        self.payloads[name] = b'data'
        self.expected[name] = hashlib.sha256(b'data').hexdigest()
        destination = Path(self.run_stage())
        self.assertEqual((destination / name).read_bytes(), b'data')
        self.assertFalse((REPO / 'PWNED.face').exists())


class HealthySlotTests(unittest.TestCase):
    class Device:
        def __init__(self, status, executable=True):
            self.status = status
            self.executable = executable
            self.commands = []

        def command(self, command):
            self.commands.append(command)
            if command.endswith('/control.sh status'):
                return 0, self.status
            return (0 if self.executable else 1), ''

    def test_accepts_matching_running_version(self):
        for slot in ('v1.2.3', 'v1.2.3-test'):
            device = self.Device('{"version":"1.2.3"}')
            self.assertEqual(deploy.healthy_current_slot(device, slot), '1.2.3')
            self.assertEqual(len(device.commands), 2)

    def test_rejects_unhealthy_or_unsafe_slots(self):
        for slot, status, executable in [
            ('../bad', '{"version":"1.2.3"}', True),
            ('v1.2.3', '{"version":"2.0.0"}', True),
            ('v1.2.3', 'broken json', True),
            ('v1.2.3', '[]', True),
            ('v1.2.3', '{"version":"1.2.3"}', False),
        ]:
            with self.subTest(slot=slot, status=status, executable=executable):
                self.assertIsNone(deploy.healthy_current_slot(self.Device(status, executable), slot))


class ActivationTests(unittest.TestCase):
    class Device:
        def __init__(self, pids, status='{"version":"1.2.3"}'):
            self.pids = iter(pids)
            self.status = status

        def command(self, command):
            if command.startswith('cat /tmp/fracture-v3.pid'):
                return 0, next(self.pids)
            return 0, self.status

    def test_requires_new_stable_process(self):
        self.assertEqual(deploy.observed_activation(self.Device(['21', '21']), '1.2.3', 20),
                         {'version': '1.2.3'})
        self.assertIsNone(deploy.observed_activation(self.Device(['20']), '1.2.3', 20))
        self.assertIsNone(deploy.observed_activation(self.Device(['21', '22']), '1.2.3', 20))
        self.assertIsNone(deploy.observed_activation(self.Device(['1']), '1.2.3', 20))
        self.assertIsNone(deploy.observed_activation(self.Device(['21'], 'bad json'), '1.2.3', 20))
        self.assertIsNone(deploy.observed_activation(self.Device(['21'], '{"version":"2.0.0"}'), '1.2.3', 20))


class RollbackObservationTests(unittest.TestCase):
    class Device:
        def __init__(self, slots, pids, status='{"version":"1.2.3"}'):
            self.slots = iter(slots)
            self.pids = iter(pids)
            self.status = status
        def command(self, command):
            if command.endswith('/current'):
                return 0, next(self.slots)
            if command.startswith('cat /tmp/fracture-v3.pid'):
                return 0, next(self.pids)
            return 0, self.status

    def test_requires_selected_slot_and_a_new_stable_process(self):
        slot = 'v1.2.3-old'
        self.assertEqual(deploy.observed_rollback(self.Device([slot, slot], ['21', '21']), slot, '1.2.3', 20),
                         {'version': '1.2.3'})
        # These slots report the same app version, but the failed process is
        # still running or the selected slot changed during the status read.
        self.assertIsNone(deploy.observed_rollback(self.Device([slot], ['20']), slot, '1.2.3', 20))
        self.assertIsNone(deploy.observed_rollback(self.Device(['v1.2.3-new'], []), slot, '1.2.3', 20))
        self.assertIsNone(deploy.observed_rollback(self.Device([slot, 'v1.2.3-new'], ['21', '21']), slot, '1.2.3', 20))
        self.assertIsNone(deploy.observed_rollback(self.Device([slot], ['21', '22']), slot, '1.2.3', 20))


class InterruptedActivationTests(unittest.TestCase):
    def test_lost_slot_switch_reply_attempts_recovery_and_keeps_both_errors(self):
        # The device applies the slot switch but its reply is lost, then the
        # connection is unavailable for recovery. Neither event is success.
        with tempfile.TemporaryDirectory(prefix='fracture-activation-test-') as tmp:
            base = Path(tmp)
            package = base / 'package'
            for name in ('build/fracture-device', 'build/platform-probe',
                         'assets/branding/fracture.ico', 'device/scripts/boot.sh',
                         'device/scripts/control.sh', 'device/scripts/entry.sh'):
                path = package / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_bytes(b'payload')
            class DisconnectedDevice:
                def __init__(self):
                    self.files = {}
                    self.applied = False
                    self.recovery_attempted = False
                def __enter__(self): return self
                def __exit__(self, *args): pass
                def upload(self, source, destination, bind):
                    self.files[destination] = Path(source).read_bytes()
                def download(self, source, destination, probe):
                    data = self.files.get(source, b'FRACTURE_V3_BOOT_ENTRY')
                    Path(destination).write_bytes(data)
                    return hashlib.sha256(data).hexdigest()
                def command(self, command):
                    if command.startswith('cat ') and command.endswith('/current 2>/dev/null'):
                        return 0, 'v0.1.21.4\n'
                    return 0, ''
                def checked(self, command, *args):
                    if command.startswith('uname -m'):
                        return 'armv5 2.6.13 ONE (v6)'
                    if command.startswith('echo ' + deploy.VERSION + ' > ') and '/current.new' in command:
                        self.applied = True
                        raise RuntimeError('slot reply lost')
                    if command.startswith('echo v0.1.21.4 > ') and '/current.new' in command:
                        self.recovery_attempted = True
                        raise RuntimeError('device disconnected')
                    return ''
            device = DisconnectedDevice()
            route = mock.MagicMock()
            route.getsockname.return_value = ('192.0.2.1', 1234)
            argv = ['deploy-device.py', 'install', '--package', str(package),
                    '--evidence', str(base / 'evidence')]
            with mock.patch.object(sys, 'argv', argv), \
                 mock.patch.object(deploy, 'TomTom', return_value=device), \
                 mock.patch.object(deploy.socket, 'socket', return_value=route), \
                 mock.patch.object(deploy, 'healthy_current_slot', return_value='0.1.21.4'), \
                 mock.patch.object(deploy, 'stage_release', return_value='/fake/release'):
                with self.assertRaisesRegex(RuntimeError, 'slot reply lost.*recovery could not be confirmed.*device disconnected'):
                    deploy.main()
            self.assertTrue(device.applied)
            self.assertTrue(device.recovery_attempted)
            report = __import__('json').loads((base / 'evidence/deployment.json').read_text())
            self.assertTrue(report['activation_attempted'])
            self.assertIn('unconfirmed', report['recovery'])


if __name__ == '__main__':
    unittest.main()
