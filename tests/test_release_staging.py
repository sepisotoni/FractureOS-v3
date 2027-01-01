"""Exercise release staging with synthetic inputs; no real release is made."""
import contextlib
import io
from pathlib import Path
import re
import runpy
import tarfile
import tempfile
import unittest
from unittest import mock
import zipfile


REPO = Path(__file__).resolve().parents[1]
SCRIPT = REPO / 'tools/package-release.py'


class ReleaseStagingTests(unittest.TestCase):
    def test_old_build_directories_do_not_contaminate_archives(self):
        with tempfile.TemporaryDirectory(prefix='fracture-package-fixture-') as tmp:
            root = Path(tmp)
            script = root / 'tools/package-release.py'
            script.parent.mkdir(parents=True)
            source = SCRIPT.read_text()
            script.write_text(source)
            version = re.search(r"^VERSION='([^']+)'", source, re.M).group(1)
            def file(name):
                path = root / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_bytes(b'fixture')
            for arch in ('amd64', 'arm64'):
                file(f'build/inno/fracture-{version}-windows-{arch}-setup.exe')
                file(f'build/windows-{arch}/fracture-preview.dll')
                file(f'build/windows-{arch}/driver-kit/display/MttVDD.inf')
                file(f'build/windows-{arch}/driver-kit/VBCABLE_Driver_Pack46.zip')
                for system in ('linux', 'windows'):
                    file(f'build/fracture-{version}-{system}-{arch}/stale-secret.txt')
            for name in ('tools/deploy-device.py', 'tools/tomtom.py', 'tools/make-portable-image.py',
                         'tools/inspect-ttbl.py', 'docs/PORTABLE-IMAGE.md',
                         'device/scripts/boot.sh', 'device/scripts/control.sh', 'device/scripts/entry.sh',
                         'build/fracture-device', 'build/platform-probe', 'install/uninstall.sh',
                         'install/uninstall.ps1', 'install/WINDOWS-DRIVER-NOTICES.txt',
                         'chrome-extension/manifest.json'):
                file(name)
            for group in ('faces', 'themes', 'ui', 'branding', 'wallpaper-packs'):
                file(f'assets/{group}/fixture')
            def fake_run(args, **kwargs):
                if args[0] == 'go':
                    Path(args[args.index('-o') + 1]).write_bytes(b'binary')
                return None
            with mock.patch('subprocess.run', side_effect=fake_run), \
                 mock.patch('subprocess.check_output', return_value='go fixture'), \
                 contextlib.redirect_stdout(io.StringIO()):
                runpy.run_path(str(script), run_name='__main__')
            output = root / 'build/release'
            for arch in ('amd64', 'arm64'):
                name = f'fracture-{version}'
                with zipfile.ZipFile(output / f'{name}-windows-{arch}.zip') as z:
                    self.assertIn('tools/deploy-device.py', z.namelist())
                    self.assertIn('driver-kit/display/MttVDD.inf', z.namelist())
                    self.assertIn('driver-kit/VBCABLE_Driver_Pack46.zip', z.namelist())
                    self.assertIn('driver-kit/WINDOWS-DRIVER-NOTICES.txt', z.namelist())
                    self.assertNotIn('stale-secret.txt', z.namelist())
                with tarfile.open(output / f'{name}-linux-{arch}.tar.gz') as archive:
                    names = archive.getnames()
                    self.assertIn('tools/deploy-device.py', names)
                    self.assertNotIn('stale-secret.txt', names)
                self.assertTrue((root / f'build/{name}-windows-{arch}/stale-secret.txt').is_file())
            self.assertEqual(list((root / 'build').glob(f'fracture-{version}-windows-amd64-*')), [])


if __name__ == '__main__':
    unittest.main()
