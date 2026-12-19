#!/usr/bin/env python3
"""Build a private ONE v6 test image from an owner-provided FAT card image.

The input must be a raw image of a working OpenTom card owned by the user.
The output is a new file. This tool never writes to block devices and does not
supply or redistribute the bootloader, kernel or original application.
"""
import argparse
import hashlib
import os
from pathlib import Path
import re
import shutil
import stat
import subprocess
import sys
import tempfile

import importlib.util

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent
spec = importlib.util.spec_from_file_location('portable_deploy', HERE / 'deploy-device.py')
deploy = importlib.util.module_from_spec(spec)
spec.loader.exec_module(deploy)
spec = importlib.util.spec_from_file_location('portable_ttbl', HERE / 'inspect-ttbl.py')
ttbl = importlib.util.module_from_spec(spec)
spec.loader.exec_module(ttbl)


def sha256(data):
    return hashlib.sha256(data).hexdigest()


def assets(package):
    files = {'fracture-device': package/'build/fracture-device',
             'platform-probe': package/'build/platform-probe',
             'tomtom.ico': package/'assets/branding/fracture.ico'}
    for group, extensions in (('faces', ('.face', '.pgm')), ('themes', ('.theme',)), ('ui', ('.bin',))):
        for file in sorted((package/'assets'/group).glob('*')):
            if file.suffix in extensions:
                files[group+'/'+file.name] = file
    for group in ('faces/', 'themes/', 'ui/'):
        if not any(name.startswith(group) for name in files):
            raise ValueError('Missing assets in ' + group)
    for name, path in files.items():
        if not path.is_file():
            raise ValueError('Missing payload ' + str(path))
        if not re.fullmatch(r'[A-Za-z0-9_./-]+', name):
            raise ValueError('Unsupported FAT file name ' + name)
    return files


class FatImage:
    def __init__(self, image):
        self.image = str(image)
        for command in ('mdir', 'mmd', 'mcopy', 'mtype', 'mdel'):
            if shutil.which(command) is None:
                raise RuntimeError('Missing mtools command ' + command)

    def run(self, command, *args, check=True):
        return subprocess.run([command, '-i', self.image, *args], check=check,
                              stdout=subprocess.PIPE, stderr=subprocess.PIPE)

    def exists(self, path):
        return self.run('mdir', '::/' + path, check=False).returncode == 0

    def read(self, path):
        return self.run('mtype', '::/' + path).stdout

    def mkdir(self, path):
        if not self.exists(path):
            self.run('mmd', '::/' + path)

    def copy(self, source, destination):
        self.run('mcopy', '-o', str(source), '::/' + destination)

    def put(self, content, destination, temp):
        temp.write_bytes(content)
        self.copy(temp, destination)

    def remove(self, path):
        if self.exists(path):
            self.run('mdel', '::/' + path)


def build(base, output, package, device_ip, slot=None):
    for path in (base, output, package):
        if not path.is_absolute():
            raise ValueError('Use absolute paths')
    if not stat.S_ISREG(base.stat().st_mode):
        raise ValueError('Input must be a regular image file')
    if output.exists() or output.is_symlink():
        raise FileExistsError('Output already exists')
    if not re.fullmatch(r'\d{1,3}(?:\.\d{1,3}){3}', device_ip):
        raise ValueError('Invalid TomTom IPv4 address')
    import ipaddress
    ipaddress.IPv4Address(device_ip)
    # A parseable filesystem can still contain damaged directory entries or
    # allocation chains. Never build an install image from a failing check.
    if not shutil.which('fsck.fat'):
        raise ValueError('fsck.fat is required to check the source image')
    check = subprocess.run(['fsck.fat', '-vn', str(base)], stdout=subprocess.DEVNULL,
                           stderr=subprocess.DEVNULL, check=False)
    if check.returncode:
        raise ValueError('Source image failed the read-only FAT filesystem check')
    files = assets(package)
    version = deploy.VERSION
    if not re.fullmatch(r'v\d+\.\d+\.\d+(?:\.\d+)?', version):
        raise ValueError('Invalid package version')
    if slot is not None:
        if not re.fullmatch(re.escape(version) + r'-[A-Za-z0-9._-]{1,32}', slot):
            raise ValueError('Slot must be the package version followed by a valid suffix')
        version = slot
    scripts = {name: (package/'device/scripts'/name).read_bytes()
               for name in ('boot.sh', 'control.sh', 'entry.sh')}
    flags = os.O_CREAT | os.O_EXCL | os.O_WRONLY
    fd = os.open(output, flags, 0o600)
    created = True
    try:
        with base.open('rb') as src, os.fdopen(fd, 'wb') as dst:
            shutil.copyfileobj(src, dst, 1024*1024)
            dst.flush()
            os.fsync(dst.fileno())
        image = FatImage(output)
        # `system` is a bootloader update on the investigated ONE v6. Its
        # behavior across bootloader versions is not established, and an SD
        # image backup does not recover the separate boot flash.
        if image.exists('system'):
            raise ValueError('Source contains a bootloader update file named system; its safety is not verified')
        original_ttsystem = image.read('ttsystem')
        sections, _ = ttbl.parse(original_ttsystem)
        if (len(sections) != 2 or [address for address, _, _ in sections] != [0x31000000, 0x31700000]
                or any(not payload for _, payload, _ in sections)):
            raise ValueError('Base does not contain a two-section OpenTom ttsystem')
        startup = image.read('opentom/start.sh')
        if not startup.strip():
            raise ValueError('Base OpenTom startup is empty')
        if b'FRACTURE_V3_BOOT_ENTRY' in startup:
            if not image.exists('fracture-v3/stock-start.sh') or not image.read('fracture-v3/stock-start.sh').strip():
                raise ValueError('Base is missing the saved OpenTom startup')
        elif image.exists('fracture-v3/stock-start.sh') and image.read('fracture-v3/stock-start.sh') != startup:
            raise ValueError('Base OpenTom startup differs from saved startup')
        previous = ''
        if image.exists('fracture-v3/current'):
            try:
                candidate = image.read('fracture-v3/current').decode('ascii').strip()
            except UnicodeError:
                candidate = ''
            if re.fullmatch(r'v\d+\.\d+\.\d+(?:\.\d+)?(?:-[A-Za-z0-9._-]{1,32})?', candidate):
                if candidate != version and image.exists('fracture-v3/releases/' + candidate + '/fracture-device'):
                    previous = candidate
        image.mkdir('fracture-v3')
        image.mkdir('fracture-v3/releases')
        with tempfile.TemporaryDirectory(prefix='fracture-portable-') as directory:
            temp = Path(directory) / 'input'
            stock = 'fracture-v3/stock-start.sh'
            if not image.exists(stock):
                image.put(startup, stock, temp)
            slot = 'fracture-v3/releases/' + version
            if image.exists(slot):
                for name, file in files.items():
                    if sha256(image.read(slot + '/' + name)) != sha256(file.read_bytes()):
                        raise ValueError('Existing slot differs. Use a freshly versioned package')
            else:
                image.mkdir(slot)
                for name in ('faces', 'themes', 'ui'):
                    image.mkdir(slot + '/' + name)
                for name, file in files.items():
                    image.copy(file, slot + '/' + name)
                    if sha256(image.read(slot + '/' + name)) != sha256(file.read_bytes()):
                        raise RuntimeError('Image payload verification failed: ' + name)
            for name in ('boot.sh', 'control.sh'):
                image.put(scripts[name], 'fracture-v3/' + name, temp)
                if image.read('fracture-v3/' + name) != scripts[name]:
                    raise RuntimeError('Image script verification failed: ' + name)
            # Existing settings are retained. An absent settings.cfg is created
            # by the application at first boot using its own defaults.
            if previous:
                image.put((previous+'\n').encode('ascii'), 'fracture-v3/previous', temp)
                if image.read('fracture-v3/previous') != (previous+'\n').encode('ascii'):
                    raise RuntimeError('Image rollback pointer verification failed')
            else:
                # A pointer from the source can refer to an unrelated or
                # unverified slot. Without a suitable current slot, use the
                # supervisor's preserved OpenTom fallback instead.
                image.remove('fracture-v3/previous')
                if image.exists('fracture-v3/previous'):
                    raise RuntimeError('Stale rollback pointer remains in image')
            image.put((device_ip+'\n').encode('ascii'), 'fracture-v3/device-ip', temp)
            image.put((version+'\n').encode('ascii'), 'fracture-v3/current', temp)
            image.remove('fracture-v3/disabled')
            image.put(scripts['entry.sh'], 'opentom/start.sh', temp)
            if image.read('opentom/start.sh') != scripts['entry.sh'] or image.read('fracture-v3/current') != (version+'\n').encode():
                raise RuntimeError('Image activation verification failed')
            if image.read('ttsystem') != original_ttsystem:
                raise RuntimeError('Base ttsystem changed unexpectedly')
        check = subprocess.run(['fsck.fat', '-vn', str(output)], stdout=subprocess.DEVNULL,
                               stderr=subprocess.DEVNULL, check=False)
        if check.returncode:
            raise RuntimeError('Output image failed the read-only FAT filesystem check')
        with output.open('rb') as image_file:
            digest = hashlib.file_digest(image_file, 'sha256').hexdigest()
        print('Private output:', output)
        print('SHA-256:', digest)
        print('Copy built and verified. Physical boot and recovery remain untested.')
        created = False
    finally:
        if created:
            output.unlink(missing_ok=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('base_image', type=Path)
    parser.add_argument('output_image', type=Path)
    parser.add_argument('--package', type=Path, default=ROOT)
    parser.add_argument('--device-ip', default='192.168.101.115')
    parser.add_argument('--slot', help='Development slot: package version followed by a suffix')
    args = parser.parse_args()
    try:
        build(args.base_image.absolute(), args.output_image.absolute(), args.package.absolute(), args.device_ip, args.slot)
    except (OSError, ValueError, RuntimeError, subprocess.CalledProcessError) as exc:
        print('Image build failed:', exc, file=sys.stderr)
        raise SystemExit(1)


if __name__ == '__main__':
    main()
