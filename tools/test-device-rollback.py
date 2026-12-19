#!/usr/bin/env python3
"""Exercise the release supervisor with disposable fake slots on a TomTom."""
import argparse
import hashlib
import importlib.util
import json
from pathlib import Path
import re
import secrets
import socket
import tempfile

from tomtom import TomTom

REPO = Path(__file__).resolve().parent.parent
spec = importlib.util.spec_from_file_location('fracture_device_deploy', REPO / 'tools/deploy-device.py')
deploy = importlib.util.module_from_spec(spec)
spec.loader.exec_module(deploy)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--host', default='192.168.101.115')
    args = parser.parse_args()
    socket.inet_aton(args.host)
    root = '/tmp/fracture-rollback-test-' + secrets.token_hex(8)
    # Both paths are generated here and cannot affect the installed supervisor.
    boot = (REPO / 'device/scripts/boot.sh').read_text()
    boot = boot.replace('root=/mnt/sdcard/fracture-v3', 'root=' + root)
    boot = boot.replace('/tmp/fracture-supervisor.pid', root + '/supervisor.pid')
    boot = boot.replace('ifconfig usb0 "$ip" netmask 255.255.255.0 up', ':')
    boot = boot.replace('ifconfig lo 127.0.0.1 up', ':')
    boot = boot.replace('sleep 1', ':')
    assert '/mnt/sdcard/fracture-v3' not in boot and 'ifconfig' not in boot

    payloads = {
        'boot.sh': boot,
        'releases/v2/fracture-device': '#!/bin/sh\necho new >> '+root+'/events\nexit 1\n',
        'releases/v1/fracture-device': '#!/bin/sh\necho old >> '+root+'/events\ntouch '+root+'/disabled\n',
        'stock-start.sh': '#!/bin/sh\necho stock >> '+root+'/events\n',
    }
    route = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    try:
        route.connect((args.host, 23))
        bind = route.getsockname()[0]
    finally:
        route.close()
    with tempfile.TemporaryDirectory(prefix='fracture-rollback-host-') as local, TomTom(args.host, timeout=60) as device:
        identity = device.checked('uname -m; uname -r; cat /proc/barcelona/usbname')
        if 'armv5' not in identity or '2.6.13' not in identity or 'ONE (v6)' not in identity:
            raise RuntimeError('Unexpected TomTom identity')
        before = device.checked('cat /mnt/sdcard/fracture-v3/current; /bin/sh /mnt/sdcard/fracture-v3/control.sh status')
        lines = before.splitlines()
        previous = lines[0]
        if not re.fullmatch(r'v[0-9]+\.[0-9]+\.[0-9]+(?:\.[0-9]+)?(?:-[A-Za-z0-9._-]{1,32})?', previous):
            raise RuntimeError('Unexpected current release name')
        if not isinstance(json.loads(lines[1]), dict):
            raise RuntimeError('Current device status is unavailable')
        probe = '/mnt/sdcard/fracture-v3/releases/' + previous + '/platform-probe'
        device.checked('test -x ' + probe)
        created = False
        try:
            device.checked('mkdir '+root)
            created = True
            device.checked('mkdir -p '+root+'/releases/v1 '+root+'/releases/v2')
            for name, data in payloads.items():
                file = Path(local) / name.replace('/', '_')
                file.write_text(data)
                device.upload(file, root+'/'+name, bind)
            device.checked('chmod 700 '+root+'/releases/v1/fracture-device '+root+'/releases/v2/fracture-device')
            device.checked('echo 192.0.2.1 > '+root+'/device-ip; echo v2 > '+root+'/current; echo v1 > '+root+'/previous; echo preserved > '+root+'/settings.cfg')
            result = device.checked('/bin/sh '+root+'/boot.sh; cat '+root+'/current; cat '+root+'/events; cat '+root+'/settings.cfg', 30)
            expected = ['v1', 'new', 'new', 'new', 'old', 'stock', 'preserved']
            # The supervisor reports fallback diagnostics on stderr.
            if result.splitlines()[-len(expected):] != expected:
                raise RuntimeError('Unexpected rollback results: '+result)
            device.checked('mkdir -p '+root+'/incoming/faces '+root+'/incoming/themes '+root+'/incoming/ui')
            files = {'fracture-device': b'fake binary', 'faces/a.face': b'face',
                     'themes/b.theme': b'theme', 'ui/c.bin': b'font'}
            checksums = {}
            backup = Path(local) / 'readback'
            backup.mkdir()
            for name, content in files.items():
                file = Path(local) / ('stage_' + name.replace('/', '_'))
                file.write_bytes(content)
                checksums[name] = hashlib.sha256(content).hexdigest()
                device.upload(file, root+'/incoming/'+name, bind)
            deploy.ROOT = root
            dest = deploy.stage_release(device, 'v3', root+'/incoming', files, checksums, probe, backup)
            if dest != root+'/releases/v3':
                raise RuntimeError('Unexpected staged release path')
            # A repeated install checks the existing immutable release.
            deploy.stage_release(device, 'v3', root+'/incoming', files, checksums, probe, backup)
            after = device.checked('cat /mnt/sdcard/fracture-v3/current; /bin/sh /mnt/sdcard/fracture-v3/control.sh status')
            after_lines = after.splitlines()
            if after_lines[0] != previous or json.loads(after_lines[1]).get('version') != json.loads(lines[1]).get('version'):
                raise RuntimeError('Installed slot or device status changed unexpectedly')
            print('PASS: fake slot crashed three times, previous slot ran, settings remained, installed slot remained '+previous)
            print('PASS: staged and verified a fake release, then verified an existing-slot retry')
        finally:
            if created:
                device.checked('rm -rf '+root)


if __name__ == '__main__':
    main()
