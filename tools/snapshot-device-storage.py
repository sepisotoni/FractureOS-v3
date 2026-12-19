#!/usr/bin/env python3
"""Privately snapshot the investigated ONE v6 internal FAT storage.

The filesystem cannot be remounted read-only because init holds its log open.
This tool pauses the app and supervisor, audits the remaining writable files,
and checks a full transfer, 16 reread samples, important files and FAT metadata.
It does not modify the block device or claim a hardware-independent recovery.
"""
import argparse
import hashlib
import hmac
import json
import os
from pathlib import Path
import re
import secrets
import select
import signal
import shutil
import socket
import subprocess
import sys
import tempfile
import threading
import time

from tomtom import TomTom

SIZE = 501760 * 1024
SAMPLE_SIZE = 65536
SAMPLES = 16
ROOT = '/mnt/sdcard/fracture-v3'


def digest(path):
    with path.open('rb') as f:
        return hashlib.file_digest(f, 'sha256').hexdigest()


def read_exact(conn, count):
    data = bytearray()
    while len(data) < count:
        part = conn.recv(min(65536, count - len(data)))
        if not part:
            raise RuntimeError('Storage transfer ended early')
        data.extend(part)
    return bytes(data)


def audit(device, app, supervisor):
    ps = device.checked('ps')
    processes = {int(parts[0]): parts for line in ps.splitlines()
                 if (parts := line.split()) and parts[0].isdigit()}
    for pid, expected in ((app, 'fracture-device'), (supervisor, 'boot.sh')):
        row = processes.get(pid, [])
        if len(row) < 5 or 'T' not in row[3] or expected not in ' '.join(row[4:]):
            raise RuntimeError('Expected app or supervisor is not paused')
    if 1 not in processes or '/init' not in ' '.join(processes[1]):
        raise RuntimeError('Unexpected init process')
    code, output = device.command('ls -l /proc/[0-9]*/fd/* 2>/dev/null | busybox grep " -> /mnt/sdcard"')
    if code != 0:
        raise RuntimeError('Cannot audit writable device storage files')
    seen = set()
    for line in output.splitlines():
        if len(line) < 4 or 'w' not in line[1:4]:
            continue
        match = re.search(r'/proc/(\d+)/fd/\d+ -> (\S+)', line)
        if not match or int(match.group(1)) not in (1, app, supervisor) or match.group(2) != '/mnt/sdcard/opentom/logs/start.log':
            raise RuntimeError('Unexpected writable file on device storage')
        seen.add(int(match.group(1)))
    if seen != {1, app, supervisor}:
        raise RuntimeError('Writable-file audit did not find the expected processes')


def stage_file(device, source, remote, probe, temp):
    device.upload(source, remote)
    if device.download(remote, temp, probe) != digest(source):
        raise RuntimeError('Diagnostic helper transfer did not verify')


def wait_file(device, path, expected, seconds):
    deadline = time.monotonic() + seconds
    while time.monotonic() < deadline:
        code, value = device.command('cat ' + path + ' 2>/dev/null')
        if code == 0 and value.strip() == expected:
            return
        time.sleep(1)
    raise RuntimeError('Device did not reach ' + expected + ' state')


def process_start(pid):
    stat = Path('/proc/%d/stat' % pid).read_text()
    return stat[stat.rfind(')')+2:].split()[19]


def pause_local_hub():
    query = subprocess.run(['systemctl', '--user', 'show', 'fracture-v3.service', '--property=MainPID', '--value'],
                           capture_output=True, text=True, check=True)
    pid = int(query.stdout.strip())
    if pid <= 1:
        raise RuntimeError('The local FractureOS hub is not running')
    command = Path('/proc/%d/cmdline' % pid).read_bytes().split(b'\0')
    if not command or Path(os.fsdecode(command[0])).name != 'fracture' or b'serve' not in command[1:]:
        raise RuntimeError('Unexpected local hub process')
    for proc in Path('/proc').iterdir():
        if not proc.name.isdigit() or int(proc.name) == pid:
            continue
        try:
            if proc.stat().st_uid != os.getuid():
                continue
            other = (proc/'cmdline').read_bytes().split(b'\0')
            if other and Path(os.fsdecode(other[0])).name == 'fracture' and b'serve' in other[1:]:
                raise RuntimeError('Another local FractureOS hub is running')
        except (FileNotFoundError, ProcessLookupError, PermissionError):
            continue
    start = process_start(pid)
    watchdog_code = '''import os,signal,sys,time
pid=int(sys.argv[1]); start=sys.argv[2]; parent=int(sys.argv[3]); ready=int(sys.argv[4])
os.write(ready,b'R'); os.close(ready)
deadline=time.monotonic()+1800
while time.monotonic()<deadline:
    try: os.kill(parent,0)
    except ProcessLookupError: break
    time.sleep(3)
try:
    stat=open('/proc/%d/stat'%pid).read()
    if stat[stat.rfind(')')+2:].split()[19]==start: os.kill(pid,signal.SIGCONT)
except (OSError,IndexError): pass
'''
    read_fd, write_fd = os.pipe()
    try:
        guard = subprocess.Popen([sys.executable, '-c', watchdog_code, str(pid), start, str(os.getpid()), str(write_fd)],
                                 stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                                 start_new_session=True, pass_fds=(write_fd,))
    finally:
        os.close(write_fd)
    try:
        if not select.select([read_fd], [], [], 5)[0] or os.read(read_fd, 1) != b'R':
            guard.terminate()
            guard.wait()
            raise RuntimeError('The local hub watchdog did not start')
    finally:
        os.close(read_fd)
    try:
        os.kill(pid, signal.SIGSTOP)
        state = Path('/proc/%d/status' % pid).read_text()
        if not re.search(r'^State:\s+T\b', state, re.MULTILINE):
            raise RuntimeError('The local hub did not pause')
    except BaseException:
        try:
            os.kill(pid, signal.SIGCONT)
        except ProcessLookupError:
            pass
        guard.terminate()
        guard.wait()
        raise
    return pid, start, guard


def resume_local_hub(paused):
    if paused is None:
        return
    pid, start, guard = paused
    try:
        if process_start(pid) == start:
            os.kill(pid, signal.SIGCONT)
    except (FileNotFoundError, ProcessLookupError):
        pass
    finally:
        guard.terminate()
        guard.wait()


def main():
    interrupting = False
    def interrupted(signum, _frame):
        nonlocal interrupting
        if interrupting:
            return
        interrupting = True
        raise KeyboardInterrupt('Interrupted by signal %d' % signum)
    signal.signal(signal.SIGINT, interrupted)
    signal.signal(signal.SIGTERM, interrupted)
    signal.signal(signal.SIGHUP, interrupted)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('output', type=Path, help='new private raw image path')
    parser.add_argument('--host', default='192.168.101.115')
    parser.add_argument('--helper', required=True, type=Path)
    parser.add_argument('--detach', required=True, type=Path)
    parser.add_argument('--probe-bytes', type=int, default=0, help='diagnostic prefix only; not a backup')
    args = parser.parse_args()
    output = args.output.absolute()
    if output.exists() or output.is_symlink():
        parser.error('output must not already exist')
    count = args.probe_bytes or SIZE
    if count <= 0 or count > SIZE or (args.probe_bytes and count == SIZE):
        parser.error('invalid diagnostic prefix size')
    if not args.probe_bytes and (not shutil.which('fsck.fat') or not shutil.which('mtype')):
        parser.error('fsck.fat and mtools are required for full backup verification')
    output.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
    backup_dir = output.parent / (output.name + '.evidence')
    backup_dir.mkdir(mode=0o700, exist_ok=False)
    partial = output.parent / ('.' + output.name + '.partial-' + secrets.token_hex(6))
    fd = os.open(partial, os.O_RDWR | os.O_CREAT | os.O_EXCL, 0o600)
    stage = '/tmp/fracture-storage-' + secrets.token_hex(8)
    token = secrets.token_hex(32)
    server = None
    receiver = None
    result = {'bytes': 0, 'error': None}
    started = False
    released = False
    paused_hub = None
    try:
        with TomTom(args.host, timeout=60) as device, tempfile.TemporaryDirectory(prefix='fracture-storage-helper-') as temp:
            temp = Path(temp)
            identity = device.checked('uname -m; uname -r; cat /proc/barcelona/usbname; cat /proc/partitions; cat /proc/mounts')
            if ('armv5' not in identity or '2.6.13' not in identity or 'ONE (v6)' not in identity or
                    not re.search(r'\b501760\s+mmcblk0\b', identity) or
                    '/dev/mmcblk0 /mnt/sdcard vfat rw,' not in identity):
                raise RuntimeError('Device identity or storage layout is not the validated ONE v6')
            app = int(device.checked('cat /tmp/fracture-v3.pid').strip())
            supervisor = int(device.checked('cat /tmp/fracture-supervisor.pid').strip())
            if app <= 1 or supervisor <= 1 or app == supervisor:
                raise RuntimeError('Invalid device process identifiers')
            current = device.checked('cat '+ROOT+'/current').strip()
            if not re.fullmatch(r'v[0-9]+\.[0-9]+\.[0-9]+(?:\.[0-9]+)?(?:-[A-Za-z0-9._-]{1,32})?', current):
                raise RuntimeError('Invalid current slot')
            probe = ROOT+'/releases/'+current+'/platform-probe'
            device.checked('test -x '+probe+' && test ! -e '+stage+' && mkdir -m 700 '+stage)
            for name, source in (('helper', args.helper), ('detach', args.detach)):
                stage_file(device, source, stage+'/'+name, probe, temp/(name+'.readback'))
            local = device.sock.getsockname()[0]
            server = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
            server.bind((local, 0))
            server.listen(1)
            server.settimeout(60)
            port = server.getsockname()[1]
            samples_arg = ' --samples' if not args.probe_bytes else ''
            watchdog = temp/'watchdog.sh'
            watchdog.write_text('#!/bin/sh\necho $$ > "$1/watchdog-pid"\nsleep 1800 &\n'
                'sleeper=$!\necho "$sleeper" > "$1/watchdog-sleep"\necho ready > "$1/guard-ready"\nwait "$sleeper"\n'
                'if test -f "$1/active"; then\n'
                ' test ! -f "$1/child" || kill -TERM $(cat "$1/child") 2>/dev/null\n'
                ' test ! -f "$1/wrapper" || kill -TERM $(cat "$1/wrapper") 2>/dev/null\n'
                ' kill -CONT '+str(app)+' '+str(supervisor)+'\n echo timeout > "$1/guard-result"\nfi\n')
            wrapper = temp/'wrapper.sh'
            wrapper.write_text('#!/bin/sh\ndir=$1\necho $$ > "$dir/wrapper"\nchild=\n'
                'cleanup() { test -z "$child" || kill -TERM "$child" 2>/dev/null; '
                'kill -CONT '+str(app)+' '+str(supervisor)+' 2>/dev/null; rm -f "$dir/active"; }\n'
                'trap cleanup EXIT\ntrap "exit 1" HUP INT TERM\n'
                'kill -STOP '+str(supervisor)+' '+str(app)+' || exit 1\nsync\n'
                'echo frozen > "$1/state"\nwhile test ! -f "$1/go"; do sleep 1; done\n'
                '"$1/helper" '+local+' '+str(port)+' '+token+' '+str(count)+samples_arg+' &\n'
                'child=$!\necho "$child" > "$1/child"\nwait "$child"\nrc=$?\nchild=\n'
                'if test "$rc" != 0; then echo failed > "$1/state"; exit "$rc"; fi\n'
                'echo transferred > "$1/state"\nwhile test ! -f "$1/release"; do sleep 1; done\n')
            for name, source in (('watchdog', watchdog), ('wrapper-script', wrapper)):
                stage_file(device, source, stage+'/'+name, probe, temp/(name+'.readback'))
            device.checked('chmod 700 '+stage+'/helper '+stage+'/detach '+stage+'/watchdog '+stage+'/wrapper-script; '
                           'touch '+stage+'/active; '+stage+'/detach '+stage+'/watchdog '+stage)
            wait_file(device, stage+'/guard-ready', 'ready', 10)
            paused_hub = pause_local_hub()
            time.sleep(2)
            started = True
            device.checked(stage+'/detach '+stage+'/wrapper-script '+stage)
            try:
                wait_file(device, stage+'/state', 'frozen', 20)
                audit(device, app, supervisor)
                files = {'start.log': '/mnt/sdcard/opentom/logs/start.log',
                         'settings.cfg': ROOT+'/settings.cfg', 'current': ROOT+'/current',
                         'previous': ROOT+'/previous', 'startup': '/mnt/sdcard/opentom/start.sh',
                         'boot.sh': ROOT+'/boot.sh', 'ttsystem': '/mnt/sdcard/ttsystem'}
                code, _ = device.command('test -f /mnt/sdcard/system')
                if code == 0:
                    files['system'] = '/mnt/sdcard/system'
                if args.probe_bytes:
                    files = {k: v for k, v in files.items() if k in ('start.log', 'settings.cfg')}
                for name, remote in files.items():
                    device.download(remote, backup_dir/(name+'.before'), probe)

                def receive():
                    try:
                        conn, peer = server.accept()
                        result['connection'] = conn
                        with conn:
                            if peer[0] != args.host:
                                raise RuntimeError('Unexpected storage transfer peer')
                            conn.settimeout(60)
                            if not hmac.compare_digest(read_exact(conn, 64), token.encode('ascii')):
                                raise RuntimeError('Storage transfer token mismatch')
                            remaining = count
                            while remaining:
                                data = conn.recv(min(65536, remaining))
                                if not data:
                                    raise RuntimeError('Storage transfer ended early')
                                at = 0
                                while at < len(data):
                                    n = os.write(fd, data[at:])
                                    if n <= 0:
                                        raise RuntimeError('Storage backup write failed')
                                    at += n
                                result['bytes'] += len(data)
                                remaining -= len(data)
                            os.fsync(fd)
                            if not args.probe_bytes:
                                state = int(token[:8], 16)
                                for _ in range(SAMPLES):
                                    state = (state * 1664525 + 1013904223) & 0xffffffff
                                    offset = (state % (SIZE - SAMPLE_SIZE)) & ~511
                                    sample = read_exact(conn, SAMPLE_SIZE)
                                    if not hmac.compare_digest(sample, os.pread(fd, SAMPLE_SIZE, offset)):
                                        raise RuntimeError('Storage reread sample did not match')
                            if conn.recv(1):
                                raise RuntimeError('Unexpected trailing storage data')
                    except BaseException as exc:
                        result['error'] = str(exc)

                receiver = threading.Thread(target=receive, daemon=True)
                receiver.start()
                try:
                    device.checked('touch '+stage+'/go')
                    last_report = time.monotonic()
                    deadline = time.monotonic() + 1650
                    while receiver.is_alive() and time.monotonic() < deadline:
                        receiver.join(10)
                        if time.monotonic() - last_report >= 60:
                            print('Storage copied: %d / %d MiB' % (result['bytes']//1048576, count//1048576), flush=True)
                            last_report = time.monotonic()
                finally:
                    if receiver.is_alive():
                        conn = result.get('connection')
                        if conn is not None:
                            try:
                                conn.shutdown(socket.SHUT_RDWR)
                            except OSError:
                                pass
                            conn.close()
                        else:
                            server.close()
                        receiver.join(10)
                if receiver.is_alive() or result['error'] or result['bytes'] != count:
                    raise RuntimeError('Storage transfer failed: '+str(result['error'] or 'timeout or incomplete transfer'))
                wait_file(device, stage+'/state', 'transferred', 30)
                audit(device, app, supervisor)
                for name in ('start.log', 'settings.cfg'):
                    device.download(files[name], backup_dir/(name+'.after'), probe)
                    if digest(backup_dir/(name+'.before')) != digest(backup_dir/(name+'.after')):
                        raise RuntimeError(name+' changed during the storage snapshot')
                print('Transfer checks passed' if args.probe_bytes else 'Transfer and reread checks passed', flush=True)
            finally:
                device.checked('touch '+stage+'/release', 10)
                deadline = time.monotonic()+20
                while time.monotonic()<deadline:
                    code, _ = device.command('test ! -f '+stage+'/active')
                    if code == 0:
                        released = True
                        break
                    time.sleep(1)
                if not released:
                    raise RuntimeError('App resume was not observed; the device watchdog remains active')
                device.checked('/bin/sh '+ROOT+'/control.sh status', 20)
                device.checked('kill $(cat '+stage+'/watchdog-pid) $(cat '+stage+'/watchdog-sleep) 2>/dev/null || true')
                device.checked('rm -f '+stage+'/helper '+stage+'/detach '+stage+'/watchdog '+stage+'/wrapper-script '
                               +stage+'/guard-ready '+stage+'/wrapper '+stage+'/child '+stage+'/state '+stage+'/go '
                               +stage+'/release '+stage+'/guard-result '+stage+'/watchdog-pid '+stage+'/watchdog-sleep; rmdir '+stage)

        os.fsync(fd)
        os.close(fd)
        fd = -1
        if not args.probe_bytes:
            check = subprocess.run(['fsck.fat', '-vn', str(partial)], capture_output=True, text=True)
            (backup_dir/'fsck.txt').write_text(check.stdout + check.stderr)
            if check.returncode:
                raise RuntimeError('FAT filesystem check failed; partial image retained for analysis')
            image_paths = {'start.log': 'opentom/logs/start.log', 'settings.cfg': 'fracture-v3/settings.cfg', 'current': 'fracture-v3/current',
                           'previous': 'fracture-v3/previous', 'startup': 'opentom/start.sh',
                           'boot.sh': 'fracture-v3/boot.sh', 'ttsystem': 'ttsystem',
                           'system': 'system'}
            for name, path in image_paths.items():
                before = backup_dir/(name+'.before')
                if before.exists():
                    data = subprocess.check_output(['mtype', '-i', str(partial), '::/'+path])
                    if hashlib.sha256(data).hexdigest() != digest(before):
                        raise RuntimeError('Image file did not match the device: '+name)
        sha = digest(partial)
        os.link(partial, output)
        partial.unlink()
        (backup_dir/'snapshot.json').write_text(json.dumps({'size': count, 'sha256': sha,
            'samples': 0 if args.probe_bytes else SAMPLES, 'quiesced_not_read_only': True}, indent=2)+'\n')
        print('Private '+('diagnostic prefix' if args.probe_bytes else 'storage backup')+' saved:', output, flush=True)
        print('SHA-256:', sha, flush=True)
    finally:
        resume_local_hub(paused_hub)
        if server is not None:
            server.close()
        if fd >= 0:
            os.close(fd)
        if partial.exists():
            print('Incomplete private data retained for inspection:', partial, flush=True)
        if started and not released:
            print('Device watchdog will resume the app; reset also restarts it.', flush=True)


if __name__ == '__main__':
    main()
