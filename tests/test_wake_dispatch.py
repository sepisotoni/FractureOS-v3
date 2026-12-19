"""Test the isolated wake dispatcher without a private bootloader image."""
import importlib.util
from pathlib import Path
import struct
import unittest

try:
    import unicorn  # noqa: F401
except ImportError:
    unicorn = None

REPO = Path(__file__).resolve().parents[1]


@unittest.skipUnless(unicorn, 'Unicorn is required for ARM emulation')
class WakeDispatchTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        spec = importlib.util.spec_from_file_location('wake_dispatch', REPO / 'tools/analyze-tomtom-wake-dispatch.py')
        cls.module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(cls.module)

    def image(self):
        image = bytearray(0x80000)
        # Minimal independent ARM fixture: jump directly to a dispatch which
        # reads synthetic INFORM registers and stops at the two boundaries.
        words = {
            0x8024: 0xea00011b,  # b 0x8498
            0x8498: 0xe59f1084,  # ldr r1, [pc, #0x84] -> 0x8524
            0x849c: 0xe5910000,  # ldr r0, [r1]
            0x84a0: 0xe3100002,  # tst r0, #2
            0x84a4: 0x1a000007,  # bne 0x84c8
            0x84c8: 0xe59f1068,  # ldr r1, [pc, #0x68] -> 0x8538
            0x84cc: 0xe5910000,  # ldr r0, [r1]
            0x84d0: 0xe59f2064,  # ldr r2, [pc, #0x64] -> 0x853c
            0x84d4: 0xe1500002,  # cmp r0, r2
            0x84d8: 0x0afffff2,  # beq 0x84a8
            0x8524: 0x4c000070,
            0x8538: 0x4c000074,
            0x853c: 0x00008024,
        }
        for offset, word in words.items():
            struct.pack_into('<I', image, offset, word)
        return bytes(image)

    def test_synthetic_resume_boundaries(self):
        for inform0, inform1, expected in ((0, 0, 0x84a8), (1, 0x8024, 0x84a8), (3, 0x8024, 0x84a8), (3, 0x31000000, 0x84dc)):
            with self.subTest(inform0=inform0, inform1=inform1):
                destination, visited, _ = self.module.trace(self.image(), inform0, inform1)
                self.assertEqual(destination, expected)
                self.assertEqual(visited[-1], expected)

    def test_invalid_inputs_and_unexpected_execution_fail_closed(self):
        with self.assertRaises(ValueError):
            self.module.trace(b'', 0, 0)
        with self.assertRaises(ValueError):
            self.module.trace(self.image(), -1, 0)
        image = bytearray(self.image())
        struct.pack_into('<I', image, 0x8024, 0xeafffffe)  # b .
        with self.assertRaises(ValueError):
            self.module.trace(bytes(image), 0, 0)


if __name__ == '__main__':
    unittest.main()
