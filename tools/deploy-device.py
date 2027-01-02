#!/usr/bin/env python3
"""Verified deployment of the 0.1.22.6 application environment, not firmware flashing."""
import argparse
import datetime
import hashlib
import json
import re
import secrets
import shlex
import socket
import time
from pathlib import Path
from tomtom import TomTom

ROOT = '/mnt/sdcard/fracture-v3'
START = '/mnt/sdcard/opentom/start.sh'
VERSION = 'v0.1.22.6'


def control(device, cmd):
    return device.checked('/bin/sh ' + ROOT + '/control.sh ' + cmd)


def stage_release(device, slot, stage, payloads, expected, probe, backup):
    """Copy and verify a release before making its directory visible."""
    destination = ROOT + '/releases/' + slot
    names = [name for name in payloads if name not in ('boot.sh', 'control.sh', 'entry.sh')]
    exists, _ = device.command('test -d ' + destination)
    if exists == 0:
        for name in names:
            digest = device.download(destination + '/' + name, backup / (name.replace('/', '_') + '.installed'), probe)
            if digest != expected[name]:
                raise RuntimeError('Installed ' + slot + ' differs; use a new release slot')
        return destination

    temporary = ROOT + '/releases/.stage-' + secrets.token_hex(12)
    created = False
    try:
        device.checked('mkdir ' + shlex.quote(temporary))
        created = True
        device.checked('mkdir ' + ' '.join(shlex.quote(temporary + '/' + directory) for directory in ('faces', 'themes', 'ui')))
        for name in names:
            device.checked('cp ' + shlex.quote(stage + '/' + name) + ' ' + shlex.quote(temporary + '/' + name))
            digest = device.download(temporary + '/' + name, backup / (name.replace('/', '_') + '.staged'), probe)
            if digest != expected[name]:
                raise RuntimeError('Staged release verification failed: ' + name)
        # The stage is on the same filesystem as the destination. Only a fully
        # verified directory becomes eligible for activation.
        nested = destination + '/' + temporary.rsplit('/', 1)[1]
        device.checked('test ! -e ' + shlex.quote(destination) + ' && sync && mv ' +
                       shlex.quote(temporary) + ' ' + shlex.quote(destination) +
                       ' && test ! -e ' + shlex.quote(nested))
        created = False
        device.checked('sync')
        return destination
    finally:
        if created:
            try:
                device.checked('rm -rf ' + shlex.quote(temporary))
            except Exception:
                print('Release staging cleanup deferred until the device is reachable: ' + temporary)


def healthy_current_slot(device, slot):
    """Identify an existing slot that is running its expected application."""
    match = re.fullmatch(r'v([0-9]+\.[0-9]+\.[0-9]+(?:\.[0-9]+)?)(?:-[A-Za-z0-9._-]{1,32})?', slot)
    if not match:
        return None
    code, out = device.command('/bin/sh ' + ROOT + '/control.sh status')
    if code != 0:
        return None
    try:
        status = json.loads(out)
    except (ValueError, TypeError):
        return None
    if not isinstance(status, dict) or status.get('version') != match.group(1):
        return None
    code, _ = device.command('test -x ' + ROOT + '/releases/' + slot + '/fracture-device')
    return match.group(1) if code == 0 else None


def device_process_id(device):
    code, out = device.command('cat /tmp/fracture-v3.pid 2>/dev/null')
    value = out.strip()
    if code or not re.fullmatch(r'[0-9]{1,10}', value):
        return None
    pid = int(value)
    return pid if pid > 1 else None


def observed_activation(device, version, previous_pid=None):
    """Accept status only when the same new process owns both PID reads."""
    first = device_process_id(device)
    if first is None or first == previous_pid:
        return None
    code, out = device.command('/bin/sh ' + ROOT + '/control.sh status')
    if code:
        return None
    try:
        status = json.loads(out)
    except (TypeError, ValueError):
        return None
    if not isinstance(status, dict) or status.get('version') != version:
        return None
    return status if device_process_id(device) == first else None


def observed_rollback(device, slot, version, previous_pid=None):
    """Confirm the selected slot and a stable process after a rollback restart."""
    code, before = device.command('cat ' + ROOT + '/current')
    if code or before.strip() != slot:
        return None
    status = observed_activation(device, version, previous_pid)
    if status is None:
        return None
    code, after = device.command('cat ' + ROOT + '/current')
    return status if code == 0 and after.strip() == slot else None


def restore(device):
    device.checked('test -s ' + ROOT + '/stock-start.sh')
    device.checked('cp ' + ROOT + '/stock-start.sh ' + START + '.restore && sync && mv ' + START + '.restore ' + START)
    device.checked('if test -f '+ROOT+'/tomtom.ico.original; then cp '+ROOT+'/tomtom.ico.original /mnt/sdcard/tomtom.ico; fi')
    device.checked('touch ' + ROOT + '/disabled')
    device.checked('if test -f /tmp/fracture-v3.pid; then kill $(cat /tmp/fracture-v3.pid); fi')
    # During a live takeover, stopped original shells retain zombie children.
    # BusyBox pidof counts those zombies and can prevent OpenTom restarting.
    # Resume the preserved original chain so it can reap and restart its jobs;
    # pause the background fallback wrapper to avoid duplicate supervisors.
    ps = device.checked('ps')
    preserved = [line.split()[0] for line in ps.splitlines()
                 if 'sh '+START in line and len(line.split())>=4 and 'T' in line.split()[3]]
    if preserved:
        device.checked('if test -f /tmp/fracture-supervisor.pid; then kill -STOP $(cat /tmp/fracture-supervisor.pid); fi')
        for pid in preserved:
            if pid.isdigit() and int(pid)>1: device.checked('kill -CONT '+pid)
    # boot.sh handles cold-boot fallback itself. Never kill PID 1/startup chain.
    deadline = time.monotonic()+20
    while time.monotonic()<deadline:
        out = device.checked('ps')
        if any('nano-X' in line and len(line.split())>=4 and 'Z' not in line.split()[3] for line in out.splitlines()): break
        time.sleep(1)
    if not any('nano-X' in line and len(line.split()) >= 4 and 'Z' not in line.split()[3] for line in out.splitlines()):
        raise RuntimeError('Original startup restored on disk, but Nano-X recovery was not observed')
    print('Restored original OpenTom startup and observed Nano-X running. V3 files retained for recovery.')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', choices=['install', 'restore'])
    parser.add_argument('--host', default='192.168.101.115')
    parser.add_argument('--package', type=Path, default=Path(__file__).resolve().parent.parent)
    parser.add_argument('--slot', default=VERSION,
                        help='release directory name; use a suffixed slot for same-version testing')
    parser.add_argument('--evidence', type=Path)
    args = parser.parse_args()
    socket.inet_aton(args.host)
    if not re.fullmatch(re.escape(VERSION)+r'(?:-[A-Za-z0-9._-]{1,32})?', args.slot):
        parser.error('slot must be '+VERSION+' or a safe suffixed test slot')
    with TomTom(args.host, timeout=60) as device:
        if args.action == 'restore':
            restore(device)
            return
        identity = device.checked('uname -m; uname -r; cat /proc/barcelona/usbname')
        if 'armv5' not in identity or '2.6.13' not in identity or 'ONE (v6)' not in identity:
            raise RuntimeError('This device release supports the validated OpenTom ONE (v6), Linux 2.6.13 only: ' + identity)
        previous_current = device.command('cat '+ROOT+'/current 2>/dev/null')[1].strip()
        if args.slot != VERSION and not re.fullmatch(r'v[0-9]+\.[0-9]+\.[0-9]+(?:\.[0-9]+)?(?:-[A-Za-z0-9._-]{1,32})?', previous_current):
            raise RuntimeError('Cannot safely test-slot deploy without a valid existing current slot')
        previous_version = healthy_current_slot(device, previous_current)
        if args.slot != VERSION and previous_version is None:
            raise RuntimeError('Cannot test-slot deploy without a healthy current FractureOS slot')
        # A new private backup directory on the modern host, outside public files.
        backup = args.evidence or (Path.home() / '.local/share/fracture-v3/backups' / (datetime.datetime.now(datetime.timezone.utc).strftime('%Y%m%dT%H%M%SZ') + '-' + secrets.token_hex(3)))
        backup.mkdir(parents=True, mode=0o700, exist_ok=False)
        payloads = {'fracture-device': args.package/'build/fracture-device', 'platform-probe': args.package/'build/platform-probe',
                    'tomtom.ico': args.package/'assets/branding/fracture.ico', 'boot.sh': args.package/'device/scripts/boot.sh', 'control.sh': args.package/'device/scripts/control.sh', 'entry.sh': args.package/'device/scripts/entry.sh'}
        for path in sorted((args.package/'assets/faces').glob('*')):
            if path.suffix in ('.face', '.pgm'): payloads['faces/'+path.name] = path
        for path in sorted((args.package/'assets/themes').glob('*.theme')):
            payloads['themes/'+path.name] = path
        for path in sorted((args.package/'assets/ui').glob('*.bin')):
            payloads['ui/'+path.name] = path
        # Developer packages carry the direct WinUSB kit; install it complete or not
        # at all, so an update does not silently remove "Switch to WinUSB".
        kit = {'usb-start.sh': args.package/'drivers/usb/usb-start.sh', 'usb-gadget.sh': args.package/'drivers/usb/usb-gadget.sh',
               'usb-echo': args.package/'build/usb-beta/echo', 'usb-controller.ko': args.package/'build/usb-beta/controller.ko',
               'usb-gadgetfs.ko': args.package/'build/usb-beta/gadgetfs.ko'}
        if all(path.is_file() for path in kit.values()):
            payloads.update(kit)
        for path in payloads.values():
            if not path.is_file(): raise RuntimeError('Missing release payload: ' + str(path))
        stage = '/tmp/fracture-install-' + secrets.token_hex(6)
        route = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
        route.connect((args.host, 23)); bind = route.getsockname()[0]; route.close()
        device.checked('mkdir ' + stage + ' ' + stage+'/faces '+stage+'/themes '+stage+'/ui')
        uploaded = []
        activation_attempted = False
        report = {'version': VERSION, 'slot': args.slot, 'previous_current': previous_current, 'device': args.host, 'payloads': {}, 'backup': {}}
        try:
            total = len(payloads)
            for index,(name,path) in enumerate(payloads.items(), 1):
                print(f'FRACTURE_PROGRESS Sending files {index}/{total}', flush=True)
                destination = stage+'/'+name
                uploaded.append(destination)
                device.upload(path, destination, bind)
            probe = stage+'/platform-probe'
            device.checked('chmod 700 ' + probe + ' ' + stage+'/fracture-device')
            print(device.checked(probe+' --selftest'), end='')
            for index,(name,path) in enumerate(payloads.items(), 1):
                print(f'FRACTURE_PROGRESS Verifying files {index}/{total}', flush=True)
                digest = device.download(stage+'/'+name, backup/(name.replace('/','_')+'.readback'), probe)
                if digest != hashlib.sha256(path.read_bytes()).hexdigest(): raise RuntimeError('Transfer verification failed: '+name)
                report['payloads'][name] = digest
            print('FRACTURE_PROGRESS Backing up current startup', flush=True)
            for remote,local in [(START,'start.sh.before'),('/mnt/sdcard/ttsystem','ttsystem.before'),('/etc/rc','init.before'),('/mnt/sdcard/tomtom.ico','tomtom.ico.before')]:
                report['backup'][remote] = device.download(remote, backup/local, probe)
            if 'FRACTURE_V3_BOOT_ENTRY' not in (backup/'start.sh.before').read_text():
                device.checked('mkdir -p '+ROOT+'/releases')
                code,_ = device.command('test -e '+ROOT+'/stock-start.sh')
                if code == 0:
                    original = backup/'saved-original'
                    device.download(ROOT+'/stock-start.sh', original, probe)
                    if original.read_bytes() != (backup/'start.sh.before').read_bytes():
                        raise RuntimeError('Existing saved original differs from current OpenTom startup; preserving both and stopping')
                else:
                    device.checked('cp '+START+' '+ROOT+'/stock-start.sh && sync')
            else:
                device.checked('test -s '+ROOT+'/stock-start.sh')
            print('FRACTURE_PROGRESS Preparing verified release', flush=True)
            destination = stage_release(device, args.slot, stage, payloads, report['payloads'], probe, backup)
            device.checked('mkdir -p '+ROOT+'/faces '+ROOT+'/themes')
            if args.slot == VERSION:
                for name in ['boot.sh','control.sh']:
                    device.checked('cp '+stage+'/'+name+' '+ROOT+'/'+name+'.new && sync && mv '+ROOT+'/'+name+'.new '+ROOT+'/'+name)
            if previous_version and previous_current != args.slot:
                device.checked('echo '+shlex.quote(previous_current)+' > '+ROOT+'/previous.new && sync && mv '+ROOT+'/previous.new '+ROOT+'/previous && sync')
            device.checked('echo '+shlex.quote(args.host)+' > '+ROOT+'/device-ip.new && sync && mv '+ROOT+'/device-ip.new '+ROOT+'/device-ip')
            # Mark the attempt before sending the command: a disconnect can
            # lose its reply after the device has already changed current.
            activation_attempted = True
            device.checked('echo '+shlex.quote(args.slot)+' > '+ROOT+'/current.new && sync && mv '+ROOT+'/current.new '+ROOT+'/current')
            print('FRACTURE_PROGRESS Starting updated TomTom software', flush=True)
            offset = int(datetime.datetime.now().astimezone().utcoffset().total_seconds()/60)
            device.checked('if test ! -f '+ROOT+'/settings.cfg; then echo '+shlex.quote('version=1\noffset='+str(offset)+'\nbrightness=30\nprofile=0\ntheme=0\ntheme_name=midnight\nalarm_hour=-1\nalarm_minute=0\nlast_alarm_day=-1')+' > '+ROOT+'/settings.cfg; fi')
            if args.slot == VERSION:
                device.checked('cp '+stage+'/entry.sh '+START+'.new && sync && mv '+START+'.new '+START)
            # Preserve foreground parent shells so /etc/rc cannot reach force_reboot.
            ps = device.checked('ps')
            for line in ps.splitlines():
                if 'sh '+START in line or 'sh '+ROOT+'/stock-start.sh' in line:
                    pid = line.split()[0]
                    if pid.isdigit() and int(pid)>1: device.checked('kill -STOP '+pid)
            for name in ['power_button','watchface.new','nano-X','nanowm','nxmenu','weather-sync','tt-control','gltt']:
                device.checked('killall '+name+' 2>/dev/null || true')
            device.checked('rm -f '+ROOT+'/disabled')
            # If there is a stopped/restored old v3 supervisor, its PID may now run
            # OpenTom. Start a fresh v3 wrapper only when there is no active clock.
            code,out = device.command('/bin/sh '+ROOT+'/control.sh status')
            old_pid = None
            if code == 0 and (json.loads(out).get('version') != VERSION[1:] or previous_current != args.slot):
                old_pid = device_process_id(device)
                if old_pid is None:
                    raise RuntimeError('Cannot identify the current FractureOS process')
                device.checked('kill ' + str(old_pid))
            elif code:
                device.checked('sh '+ROOT+'/boot.sh </dev/null >/tmp/fracture-v3.log 2>&1 &')
            deadline = time.monotonic()+12
            while time.monotonic()<deadline:
                status = observed_activation(device, VERSION[1:], old_pid)
                if status is not None:
                    report['status'] = status
                    break
                time.sleep(0.5)
            else: raise RuntimeError('Clock did not become healthy')
            if report['status']['version'] != VERSION[1:]: raise RuntimeError('Unexpected running version')
            device.checked('if test ! -f '+ROOT+'/tomtom.ico.original; then cp /mnt/sdcard/tomtom.ico '+ROOT+'/tomtom.ico.original; fi')
            if args.slot == VERSION:
                device.checked('cp '+destination+'/tomtom.ico /mnt/sdcard/tomtom.ico.new && sync && mv /mnt/sdcard/tomtom.ico.new /mnt/sdcard/tomtom.ico')
                digest=device.download('/mnt/sdcard/tomtom.ico',backup/'tomtom.ico.installed',probe)
                if digest != report['payloads']['tomtom.ico']: raise RuntimeError('TomTom icon verification failed')
            device.checked('sync')
            report['installed'] = True
            print('FractureOS '+VERSION+' is running from slot '+args.slot+'. Startup backed up at '+ROOT+'/stock-start.sh')
            print('Host backup:', backup)
            print(json.dumps(report['status']))
        except BaseException as activation_error:
            if activation_attempted:
                try:
                    if previous_version and previous_current != args.slot:
                        print('Activation failed; attempting to return to '+previous_current+'.')
                        device.checked('echo '+shlex.quote(previous_current)+' > '+ROOT+'/current.new && sync && mv '+ROOT+'/current.new '+ROOT+'/current')
                        rollback_pid = device_process_id(device)
                        if rollback_pid is not None:
                            device.checked('kill ' + str(rollback_pid))
                        deadline = time.monotonic()+20
                        while time.monotonic()<deadline:
                            if observed_rollback(device, previous_current, previous_version, rollback_pid) is not None:
                                break
                            time.sleep(0.5)
                        else:
                            raise RuntimeError('Previous slot did not recover')
                    else:
                        print('Activation failed; attempting to restore OpenTom.')
                        restore(device)
                    report['recovery'] = 'observed'
                except Exception as recovery_error:
                    report['recovery'] = 'unconfirmed: ' + str(recovery_error)
                    raise RuntimeError('Activation failed: '+str(activation_error)+
                                       '; recovery could not be confirmed: '+str(recovery_error)) from activation_error
            raise
        finally:
            # A USB disconnect must not hide the original error or lose recovery evidence.
            report['activation_attempted'] = activation_attempted
            try:
                for path in uploaded: device.checked('rm -f '+path)
                device.checked('rmdir '+stage+'/faces '+stage+'/themes '+stage+'/ui '+stage)
            except Exception as cleanup_error:
                report['cleanup_deferred'] = {'stage': stage, 'files': uploaded, 'error': str(cleanup_error)}
                print('Temporary staging cleanup deferred until the device is reachable.')
            (backup/'deployment.json').write_text(json.dumps(report,indent=2)+'\n')


if __name__ == '__main__': main()
