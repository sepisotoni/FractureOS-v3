#!/usr/bin/env python3
"""Build release payloads from the checked local SDK and Go toolchain."""
import hashlib,json,os,shutil,subprocess,tarfile,tempfile,zipfile
from pathlib import Path
ROOT=Path(__file__).resolve().parent.parent
VERSION='v0.1.22.7'
OUT=ROOT/'build/release'
developer=os.environ.get('FRACTURE_CHANNEL')=='developer'
if developer:
 subprocess.run(['sh','tools/build-usb-beta.sh'],cwd=ROOT,check=True)
 subprocess.run(['sh','tools/build-usb-modules.sh'],cwd=ROOT,check=True)
setups=[ROOT/'build/inno'/f'fracture-{VERSION}-windows-{arch}-setup.exe' for arch in ('amd64','arm64')]
for setup in setups:
 if not setup.is_file(): raise RuntimeError('Build both Windows installers from the release source first: '+str(setup))
OUT.mkdir(parents=True,exist_ok=True)
subprocess.run(['sh','tools/build-device.sh'],cwd=ROOT,check=True)
subprocess.run(['sh','tools/build-windows-resources.sh'],cwd=ROOT,check=True)
subprocess.run(['python3','tools/prepare-windows-drivers.py'],cwd=ROOT,check=True)
packages=[]
for system in ('linux','windows'):
 for arch in ('amd64','arm64'):
  name=f'fracture-{VERSION}-{system}-{arch}'
  with tempfile.TemporaryDirectory(prefix=name+'-',dir=ROOT/'build') as staging_dir:
   staging=Path(staging_dir)
   env=dict(os.environ,GOOS=system,GOARCH=arch,CGO_ENABLED='0')
   binary=staging/('bin/fracture' if system=='linux' else 'fracture.exe')
   binary.parent.mkdir(parents=True,exist_ok=True)
   flags='-s -w'+(' -H=windowsgui' if system=='windows' else '')
   if developer:
    flags+=' -X main.releaseChannel=developer'
    for file in ('tools/card_setup.py','tools/make-portable-image.py','tools/inspect-ttbl.py','docs/DEVELOPER-BETA.md','docs/PORTABLE-IMAGE.md','tools/usb_trial.py','drivers/usb/run-test-gadget.sh','drivers/usb/usb-start.sh','drivers/usb/usb-gadget.sh','build/usb-beta/echo','build/usb-beta/controller.ko','build/usb-beta/gadgetfs.ko','LICENSE'):
     target=staging/file;target.parent.mkdir(parents=True,exist_ok=True);shutil.copy2(ROOT/file,target)
    if system=='windows':
     shutil.copy2(ROOT/'install/one-v6.cmd',staging/'one-v6.cmd')
     subprocess.run(['go','build','-mod=readonly','-trimpath','-ldflags','-s -w -X main.executableRole=hub -X main.releaseChannel=developer','-o',str(staging/'fracture-hub.exe'),'./host'],cwd=ROOT,env=env,check=True)
   subprocess.run(['go','build','-mod=readonly','-trimpath','-ldflags',flags,'-o',str(binary),'./host'],cwd=ROOT,env=env,check=True)
   if system=='linux':
    for file in ('tools/deploy-device.py','tools/tomtom.py','tools/make-portable-image.py','tools/inspect-ttbl.py','docs/PORTABLE-IMAGE.md','device/scripts/boot.sh','device/scripts/control.sh','device/scripts/entry.sh','build/fracture-device','build/platform-probe','install/uninstall.sh'):
     target=staging/file;target.parent.mkdir(parents=True,exist_ok=True);shutil.copy2(ROOT/file,target)
    shutil.copytree(ROOT/'assets/faces',staging/'assets/faces',dirs_exist_ok=True)
    shutil.copytree(ROOT/'assets/themes',staging/'assets/themes',dirs_exist_ok=True)
    shutil.copytree(ROOT/'assets/ui',staging/'assets/ui',dirs_exist_ok=True)
    shutil.copytree(ROOT/'assets/branding',staging/'assets/branding',dirs_exist_ok=True)
    shutil.copytree(ROOT/'assets/wallpaper-packs',staging/'assets/wallpaper-packs',dirs_exist_ok=True)
    package=OUT/(name+'.tar.gz')
    with tarfile.open(package,'w:gz') as archive:
     for child in sorted(staging.iterdir()):archive.add(child,arcname=child.name)
   else:
    shutil.copy2(ROOT/'install/uninstall.ps1',staging/'uninstall.ps1')
    shutil.copytree(ROOT/'build'/f'windows-{arch}'/'driver-kit',staging/'driver-kit')
    shutil.copy2(ROOT/'install/WINDOWS-DRIVER-NOTICES.txt',staging/'driver-kit/WINDOWS-DRIVER-NOTICES.txt')
    renderer=ROOT/'build'/f'windows-{arch}'/'fracture-preview.dll'
    if not renderer.is_file(): raise RuntimeError('Missing Windows shared renderer: '+str(renderer))
    shutil.copy2(renderer,staging/'fracture-preview.dll')
    shutil.copytree(ROOT/'assets/wallpaper-packs',staging/'assets/wallpaper-packs',dirs_exist_ok=True)
    for file in ('tools/deploy-device.py','tools/tomtom.py','device/scripts/boot.sh','device/scripts/control.sh','device/scripts/entry.sh','build/fracture-device','build/platform-probe'):
     target=staging/file;target.parent.mkdir(parents=True,exist_ok=True);shutil.copy2(ROOT/file,target)
    for group in ('faces','themes','ui','branding'):
     shutil.copytree(ROOT/'assets'/group,staging/'assets'/group,dirs_exist_ok=True)
    (staging/'README.txt').write_text('FractureOS '+VERSION+'\nOpen fracture.exe for the tray. Right-click for Settings.\nWith Python 3 installed, run fracture.exe device install from this archive to update the USB-connected TomTom.\nSee https://github.com/sepisotoni/FractureOS-v3\n')
    package=OUT/(name+'.zip')
    with zipfile.ZipFile(package,'w',zipfile.ZIP_DEFLATED) as archive:
     for child in sorted(staging.rglob('*')):
      if child.is_file(): archive.write(child,child.relative_to(staging))
  packages.append(package)
for setup in setups:
 destination=OUT/setup.name;shutil.copy2(setup,destination);packages.append(destination)
extension_dir=ROOT/'chrome-extension'
extension_package=OUT/f'fracture-{VERSION}-chrome-extension.zip'
with zipfile.ZipFile(extension_package,'w',zipfile.ZIP_DEFLATED) as archive:
 for child in sorted(extension_dir.rglob('*')):
  if child.is_file():archive.write(child,child.relative_to(extension_dir))
packages.append(extension_package)
if developer:
 driver_package=OUT/f'fracture-{VERSION}-developer-drivers.zip'
 with zipfile.ZipFile(driver_package,'w',zipfile.ZIP_DEFLATED) as archive:
  tracked=subprocess.check_output(['git','ls-files','drivers/display','drivers/audio','drivers/usb','docs/WINDOWS-DRIVERS.md','docs/DEVELOPER-BETA.md','tools/build-usb-beta.sh','tools/build-usb-modules.sh','LICENSE'],cwd=ROOT,text=True)
  for name in tracked.splitlines():
   archive.write(ROOT/name,name)
 packages.append(driver_package)
 # Ship the corresponding GPL kernel source and application patches with the
 # same release as the compiled controller and GadgetFS modules.
 kernel_source=OUT/f'fracture-{VERSION}-one-v6-usb-source.zip'
 with zipfile.ZipFile(kernel_source,'w',zipfile.ZIP_DEFLATED) as archive:
  for name in ('linux-cc70c3ea.tar.gz','local-changes.patch','kernel.config','README.md'):
   source=Path('third_party/tomtom-kernel')/name
   archive.write(ROOT/source,source)
  for patch in sorted((ROOT/'drivers/usb').glob('*.patch')):
   archive.write(patch,patch.relative_to(ROOT))
  archive.write(ROOT/'tools/build-usb-modules.sh','tools/build-usb-modules.sh')
  sdk=Path(os.environ.get('FRACTURE_SDK',str(Path.home()/'projects/LeddaZ-OpenTom')))
  archive.write(sdk/'kernel/COPYING','COPYING')
 packages.append(kernel_source)
manifest={p.name:hashlib.sha256(p.read_bytes()).hexdigest() for p in packages}
build_info=OUT/'build-info.json'
build_info.write_text(json.dumps({'version':VERSION,'tag':('dev-' if developer else '')+VERSION,'go':subprocess.check_output(['go','version'],text=True).strip(),'packages':manifest},indent=2)+'\n')
manifest[build_info.name]=hashlib.sha256(build_info.read_bytes()).hexdigest()
(OUT/'SHA256SUMS').write_text(''.join(f'{sha}  {name}\n' for name,sha in manifest.items()))
print(OUT)
