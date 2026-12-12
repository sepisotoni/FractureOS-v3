import gzip, hashlib, importlib.util, struct, tempfile
from pathlib import Path
from PIL import Image, ImageChops
import tomtom_gzip
root = Path(__file__).resolve().parents[1]
def require(condition, message):
    if not condition:
        raise ValueError(message)

def load(name, file):
    spec = importlib.util.spec_from_file_location(name, root / 'tools' / file)
    module = importlib.util.module_from_spec(spec); spec.loader.exec_module(module); return module
parse = load('inspector', 'inspect-ttbl.py')
extract = load('extractor', 'extract-tomtom-boot-logo.py')
renderer = load('renderer', 'emulate-tomtom-boot-logo.py')
updater = load('updater', 'emulate-tomtom-updater-graphics.py')
loader = load('loader', 'emulate-tomtom-ttbl-loader.py')
original = (root / 'artifacts/boot-research/system.readback').read_bytes()
flash = (root / 'artifacts/boot-research/flash-private-20261211.bin').read_bytes()
record = (root / 'artifacts/boot-research/fracture-logo-record.bin').read_bytes()
entries, trailer = parse.parse(original)
address, compressed, old_sig = entries[2]
general = gzip.decompress(compressed)
require(general[:512] == flash[0x28000:0x28200], 'palette differs from flash')
require(general[512:512+len(record)] == flash[0x28201:0x28201+len(record)], 'original record differs from flash')
require(record[:16] == general[512:528], 'replacement header differs')
modified_general = general[:512] + record + general[512+len(record):]
require(general[:512] == modified_general[:512] and general[512+len(record):] == modified_general[512+len(record):], 'graphics outside record changed')
new_compressed = tomtom_gzip.recompress(compressed, modified_general)
require(new_compressed[:tomtom_gzip.header_end(compressed)] == compressed[:tomtom_gzip.header_end(compressed)], 'gzip header changed')
signer = Path('/home/sepisotoni/projects/LeddaZ-OpenTom/tools/mkttimage')
with tempfile.TemporaryDirectory(prefix='fracture-ttbl-compare-') as tmp:
    temp = Path(tmp)
    for _, payload, sig in entries:
        require(parse.legacy_signature(signer, payload, temp) == sig, 'original integrity mismatch')
    new_sig = parse.legacy_signature(signer, new_compressed, temp)
    modified_entries = list(entries); modified_entries[2] = (address,new_compressed,new_sig)
    candidate = b'TTBL' + b''.join(struct.pack('<II',len(payload),addr)+payload+sig for addr,payload,sig in modified_entries) + trailer
    result, tail = parse.parse(candidate)
    require(tail == trailer and len(result) == len(entries), 'container structure changed')
    for i, ((a,p,s), (b,q,t)) in enumerate(zip(entries,result)):
        require(a == b, f'section {i} address changed')
        if i != 2:
            require(p == q and s == t, f'section {i} changed')
        else:
            require(gzip.decompress(q) == modified_general, 'modified graphics mismatch')
        require(parse.legacy_signature(signer,q,temp) == t, f'section {i} integrity mismatch')
print(f'TTBL: {len(entries)} sections; {len(entries) - 1} payloads and integrity values unchanged; all addresses unchanged')
print('Expanded graphics: bytes changed',sum(a != b for a,b in zip(general,modified_general)), 'of',len(general),'; all changes within image ID 0 record')
print('Original and in-memory candidate bytes:',len(original),len(candidate),'candidate SHA256',hashlib.sha256(candidate).hexdigest())
print('All original and candidate section integrity values match OpenTom generator')
require(loader.verify(flash, original) == (True, len(original), len(entries)),
        'bootloader rejected original TTBL image')
require(loader.verify(flash, candidate) == (True, len(candidate), len(entries)),
        'bootloader rejected edited TTBL image')
print('ARM bootloader parser, MD5 and signature comparison accepted both TTBL images (host I/O)')
_, updater_code = extract.section(original, 1)
require(updater.decompress_graphics(updater_code, compressed, len(general)) == general,
        'ARM decompressor differs on original graphics')
require(updater.decompress_graphics(updater_code, new_compressed, len(modified_general)) == modified_general,
        'ARM decompressor differs on modified graphics')
print('ARM updater decompressor reproduced both full graphics bundles')
require(updater.exercise(original,flash)==(22,58321), 'original updater result mismatch')
require(updater.exercise(candidate,flash,record)==(22,58321), 'candidate updater result mismatch')
print('Original and candidate each pass ARM selector and graphics-copy emulation: 22 graphics, 58321 bytes')
old_img=renderer.render(flash,model_variant=1); new_img=renderer.render(flash,record,model_variant=1)
old_dec=extract.decode(general,0); new_dec=extract.decode(modified_general,0)
require(ImageChops.difference(old_img,old_dec).getbbox() is None, 'original rendering mismatch')
require(ImageChops.difference(new_img,new_dec).getbbox() is None, 'candidate rendering mismatch')
print('ARM renderer: both outputs match their decoded system logos; changed pixels',sum(a!=b for a,b in zip(old_img.getdata(),new_img.getdata())), 'of',old_img.width*old_img.height)
print('Candidate is held in memory only; no flash writes, full boot, physical loader or hardware testing')
