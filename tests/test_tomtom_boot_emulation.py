"""Validate the actual boot renderer when the private readback is available."""
import importlib.util
from pathlib import Path
import unittest

from PIL import Image, ImageChops

ROOT = Path(__file__).resolve().parents[1]
ARTIFACTS = ROOT / 'artifacts/boot-research'


@unittest.skipUnless(importlib.util.find_spec('unicorn'), 'Unicorn is not installed')
@unittest.skipUnless((ARTIFACTS / 'flash-private-20261211.bin').is_file(),
                     'private physical flash readback is unavailable')
class BootRendererTests(unittest.TestCase):
    def test_original_and_replacement_match_independent_previews(self):
        spec = importlib.util.spec_from_file_location('boot_emulator',
                                                       ROOT / 'tools/emulate-tomtom-boot-logo.py')
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        snapshot = (ARTIFACTS / 'flash-private-20261211.bin').read_bytes()
        cases = [(None, 'tomtom-logo-extracted.png'),
                 ((ARTIFACTS / 'fracture-logo-record.bin').read_bytes(), 'fracture-logo-preview.png')]
        for record, expected in cases:
            with self.subTest(expected=expected):
                rendered = module.render(snapshot, record)
                with Image.open(ARTIFACTS / expected) as reference:
                    self.assertIsNone(ImageChops.difference(rendered, reference.convert('RGB')).getbbox())
                startup = module.render(snapshot, record, startup_input=0)
                self.assertIsNone(ImageChops.difference(startup, rendered).getbbox())
                for variant in range(3):
                    model_startup = module.render(snapshot, record, model_variant=variant)
                    self.assertIsNone(ImageChops.difference(model_startup, rendered).getbbox())
                alternate_gl = module.render(snapshot, record, model_variant=1, subtype_bit=1)
                self.assertIsNone(ImageChops.difference(alternate_gl, rendered).getbbox())
        # With the forced alternate input, image ID 1 is absent in this flash
        # table and the renderer makes no pixel calls (enforced by render).
        module.render(snapshot, startup_input=1)

    def test_unknown_bootloader_is_rejected(self):
        spec = importlib.util.spec_from_file_location('boot_emulator_invalid',
                                                       ROOT / 'tools/emulate-tomtom-boot-logo.py')
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        with self.assertRaises((ValueError, module.zlib.error)):
            module.render(bytes(0x80000))

    def test_diagnostic_checksum_for_original_and_edited_flash(self):
        spec = importlib.util.spec_from_file_location('boot_checksum',
                                                       ROOT / 'tools/emulate-tomtom-boot-logo.py')
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        snapshot = (ARTIFACTS / 'flash-private-20261211.bin').read_bytes()
        record = (ARTIFACTS / 'fracture-logo-record.bin').read_bytes()
        changed = bytearray(snapshot)
        changed[0x28201:0x28201 + len(record)] = record
        for data in (snapshot, bytes(changed)):
            # Independently reproduce the bootloader's diagnostic sum, which
            # masks all ranges other than these with 0xff.
            masked = bytearray(b'\xff' * len(data))
            for start, end in ((0, 0x100), (0x200, 0x300), (0x2000, 0x4000),
                               (0x8000, 0x3ff00), (0x3fff0, 0x40000)):
                masked[start:end] = data[start:end]
            self.assertEqual(module.diagnostic_checksum(data), sum(masked) & 0xffff)
        self.assertNotEqual(module.diagnostic_checksum(snapshot),
                            module.diagnostic_checksum(bytes(changed)))


if __name__ == '__main__':
    unittest.main()
