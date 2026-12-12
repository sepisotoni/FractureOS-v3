"""Test the offline ARM boot-sound decoder on the private device snapshot."""
import hashlib
import importlib.util
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[1]
FLASH = ROOT / 'artifacts/boot-research/flash-after-logo-c7336101.bin'


@unittest.skipUnless(importlib.util.find_spec('unicorn') and FLASH.is_file(),
                     'Unicorn or private flash readback unavailable')
class BootSoundTests(unittest.TestCase):
    def test_decoder_output_and_snapshot_validation(self):
        spec = importlib.util.spec_from_file_location('boot_sound', ROOT / 'tools/extract-tomtom-boot-sound.py')
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        flash = FLASH.read_bytes()
        audio = module.decode(flash)
        self.assertEqual(len(audio), module.SAMPLES * 4)
        self.assertEqual(hashlib.sha256(audio).hexdigest(), '819280116827e0d48bed0145d59c1b32f164204b02971e30937fb2d7bf727809')
        self.assertTrue(all(audio[i:i + 2] == audio[i + 2:i + 4] for i in range(0, len(audio), 4)))
        with self.assertRaises(ValueError):
            module.decode(flash[:-1])

    def test_hypothetical_mute_only_skips_sound_call_in_stubbed_path(self):
        spec = importlib.util.spec_from_file_location('boot_mute', ROOT / 'tools/emulate-tomtom-boot-sound-mute.py')
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        flash = FLASH.read_bytes()
        original = module.trace(flash)
        muted = module.trace(flash, muted=True)
        self.assertEqual(original.count(0x4f4c), 1)
        self.assertEqual(muted.count(0x4f4c), 0)
        self.assertEqual([call for call in original if call != 0x4f4c], muted)
        self.assertEqual(original[0], 0xd0)  # logo helper called first
