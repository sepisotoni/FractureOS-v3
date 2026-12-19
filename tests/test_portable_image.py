"""Test portable image preparation with disposable FAT images and synthetic files."""
import hashlib
import importlib.util
import os
from pathlib import Path
import shutil
import struct
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

REPO = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(REPO / 'tools'))
spec = importlib.util.spec_from_file_location('portable_image', REPO / 'tools/make-portable-image.py')
portable = importlib.util.module_from_spec(spec)
spec.loader.exec_module(portable)
AVAILABLE = all(shutil.which(x) for x in ('mcopy', 'mdir', 'mmd', 'mtype', 'mdel', 'mkfs.vfat', 'fsck.fat'))


@unittest.skipUnless(AVAILABLE, 'mtools and mkfs.vfat are required')
class PortableImageTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory(prefix='fracture-image-test-')
        self.addCleanup(self.tmp.cleanup)
        self.base = Path(self.tmp.name)
        self.image = self.base / 'base.img'
        with self.image.open('wb') as f:
            f.truncate(32 * 1024 * 1024)
        subprocess.run(['mkfs.vfat', '-F', '16', str(self.image)], check=True,
                       stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
        self.fat = portable.FatImage(self.image)
        self.fat.mkdir('opentom')
        self.fat.mkdir('fracture-v3')
        self.fat.mkdir('fracture-v3/releases')
        self.fat.mkdir('fracture-v3/releases/v1.2.3')
        self.tempfile = self.base / 'input'
        section = lambda address, data: struct.pack('<II', len(data), address) + data + bytes(16)
        self.ttsystem = (b'TTBL' + section(0x31000000, b'initramfs') +
                         section(0x31700000, b'kernel') + bytes(12))
        self.fat.put(self.ttsystem, 'ttsystem', self.tempfile)
        self.fat.put(b'#!/bin/sh\necho OpenTom\n', 'opentom/start.sh', self.tempfile)
        self.fat.put(b'v1.2.3\n', 'fracture-v3/current', self.tempfile)
        self.fat.put(b'prior executable', 'fracture-v3/releases/v1.2.3/fracture-device', self.tempfile)
        self.fat.put(b'owner settings', 'fracture-v3/settings.cfg', self.tempfile)
        self.fat.put(b'', 'fracture-v3/disabled', self.tempfile)
        self.pkg = self.base / 'package'
        for path, data in {
            'build/fracture-device':b'new executable', 'build/platform-probe':b'probe',
            'assets/branding/fracture.ico':b'icon', 'assets/faces/a.face':b'face',
            'assets/themes/a.theme':b'theme', 'assets/ui/a.bin':b'font',
            'device/scripts/boot.sh':b'boot', 'device/scripts/control.sh':b'control',
            'device/scripts/entry.sh':b'entry',
        }.items():
            f = self.pkg/path
            f.parent.mkdir(parents=True, exist_ok=True)
            f.write_bytes(data)
        self.out = self.base / 'new.img'

    def test_clone_preserves_base_and_owner_data(self):
        with self.image.open('rb') as file:
            before = hashlib.file_digest(file, 'sha256').hexdigest()
        portable.build(self.image, self.out, self.pkg, '192.168.101.115')
        with self.image.open('rb') as file:
            after = hashlib.file_digest(file, 'sha256').hexdigest()
        self.assertEqual(before, after)
        result = portable.FatImage(self.out)
        self.assertEqual(result.read('ttsystem'), self.ttsystem)
        self.assertEqual(result.read('fracture-v3/settings.cfg'), b'owner settings')
        self.assertEqual(result.read('fracture-v3/previous'), b'v1.2.3\n')
        self.assertEqual(result.read('fracture-v3/current'), (portable.deploy.VERSION+'\n').encode())
        self.assertEqual(result.read('fracture-v3/stock-start.sh'), b'#!/bin/sh\necho OpenTom\n')
        self.assertEqual(result.read('opentom/start.sh'), b'entry')
        self.assertFalse(result.exists('fracture-v3/disabled'))
        self.assertEqual(result.read('fracture-v3/releases/'+portable.deploy.VERSION+'/faces/a.face'), b'face')

    def test_stale_previous_pointer_removed_when_current_cannot_be_used(self):
        self.fat.put(b'v9.9.9\n', 'fracture-v3/previous', self.tempfile)
        self.fat.put(b'missing-slot\n', 'fracture-v3/current', self.tempfile)
        portable.build(self.image, self.out, self.pkg, '192.168.101.115')
        result = portable.FatImage(self.out)
        self.assertFalse(result.exists('fracture-v3/previous'))
        self.assertEqual(result.read('fracture-v3/current'), (portable.deploy.VERSION+'\n').encode())
        self.assertEqual(result.read('fracture-v3/stock-start.sh'), b'#!/bin/sh\necho OpenTom\n')
        self.assertEqual(self.fat.read('fracture-v3/previous'), b'v9.9.9\n')

    def test_invalid_base_does_not_leave_partial_output(self):
        self.fat.put(b'invalid', 'ttsystem', self.tempfile)
        with self.assertRaises(ValueError):
            portable.build(self.image, self.out, self.pkg, '192.168.101.115')
        self.assertFalse(self.out.exists())

    def test_corrupt_filesystem_is_rejected(self):
        with self.image.open('r+b') as file:
            file.truncate(1024)
        with self.assertRaisesRegex(ValueError, 'filesystem check'):
            portable.build(self.image, self.out, self.pkg, '192.168.101.115')
        self.assertFalse(self.out.exists())

    def test_bootloader_update_file_is_rejected(self):
        self.fat.put(b'unknown bootloader update', 'system', self.tempfile)
        with self.assertRaisesRegex(ValueError, 'bootloader update'):
            portable.build(self.image, self.out, self.pkg, '192.168.101.115')
        self.assertFalse(self.out.exists())
        self.assertEqual(self.fat.read('system'), b'unknown bootloader update')

    def test_bad_output_filesystem_does_not_leave_image(self):
        run = subprocess.run

        def fail_output_check(args, *pos, **kwargs):
            if args[0] == 'fsck.fat' and args[-1] == str(self.out):
                return subprocess.CompletedProcess(args, 1)
            return run(args, *pos, **kwargs)

        with mock.patch.object(portable.subprocess, 'run', side_effect=fail_output_check):
            with self.assertRaisesRegex(RuntimeError, 'Output image failed'):
                portable.build(self.image, self.out, self.pkg, '192.168.101.115')
        self.assertFalse(self.out.exists())

    def test_development_slot_and_invalid_slot(self):
        slot = portable.deploy.VERSION + '-portable-test'
        portable.build(self.image, self.out, self.pkg, '192.168.101.115', slot)
        result = portable.FatImage(self.out)
        self.assertEqual(result.read('fracture-v3/current'), (slot + '\n').encode())
        self.assertEqual(result.read('fracture-v3/releases/' + slot + '/fracture-device'), b'new executable')
        self.out.unlink()
        with self.assertRaises(ValueError):
            portable.build(self.image, self.out, self.pkg, '192.168.101.115', '../invalid')
        self.assertFalse(self.out.exists())

    def test_existing_output_and_invalid_address_are_untouched(self):
        self.out.write_bytes(b'owner file')
        with self.assertRaises(FileExistsError):
            portable.build(self.image, self.out, self.pkg, '192.168.101.115')
        self.assertEqual(self.out.read_bytes(), b'owner file')
        self.out.unlink()
        with self.assertRaises(ValueError):
            portable.build(self.image, self.out, self.pkg, '999.1.1.1')
        self.assertFalse(self.out.exists())


if __name__ == '__main__':
    unittest.main()
