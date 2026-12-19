#!/usr/bin/env python3
"""Offline layout checks for a hypothetical full-speed GadgetFS bulk interface.

This fixture is not a Windows driver, a usable device identity, or a gadget.
"""
import struct
import unittest


def fixture():
    # All multibyte USB fields are little-endian; the GadgetFS tag is native.
    config = bytes.fromhex(
        '09 02 20 00 01 01 00 80 32'  # config: 32 bytes, one interface
        '09 04 00 00 02 ff 00 00 00'  # vendor interface, two endpoints
        '07 05 01 02 40 00 00'        # bulk OUT endpoint 1, 64 bytes
        '07 05 82 02 40 00 00'        # bulk IN endpoint 2, 64 bytes
    )
    # Placeholder VID/PID 0000:0000, never use for enumeration.
    device = bytes.fromhex('12 01 00 02 00 00 00 08 00 00 00 00 00 01 00 00 00 01')
    return struct.pack('=I', 0) + config + device


def validate(blob):
    if len(blob) < 4 + 9 + 18 or struct.unpack_from('=I', blob)[0] != 0:
        raise ValueError('bad GadgetFS device tag or truncated blob')
    config = blob[4:]
    total = struct.unpack_from('<H', config, 2)[0]
    if config[:2] != b'\x09\x02' or total != 32 or len(config) != total + 18:
        raise ValueError('bad configuration length')
    if config[4:6] != b'\x01\x01':
        raise ValueError('expected one configuration and interface')
    if config[9:18] != bytes.fromhex('09 04 00 00 02 ff 00 00 00'):
        raise ValueError('bad interface')
    expected_eps = (bytes.fromhex('07 05 01 02 40 00 00'),
                    bytes.fromhex('07 05 82 02 40 00 00'))
    if (config[18:25], config[25:32]) != expected_eps:
        raise ValueError('wrong endpoint address, type or packet size')
    device = config[total:]
    if device[:2] != b'\x12\x01' or device[7] != 8 or device[17] != 1:
        raise ValueError('bad device descriptor')
    return total, len(device)


class DescriptorLayoutTests(unittest.TestCase):
    def test_layout(self):
        self.assertEqual(validate(fixture()), (32, 18))

    def test_invalid_layouts_are_rejected(self):
        original = fixture()
        for offset, value in ((0, 1), (6, 31), (4 + 20, 0x81),
                              (4 + 28, 3), (4 + 32 + 7, 64)):
            bad = bytearray(original)
            bad[offset] = value
            with self.subTest(offset=offset), self.assertRaises(ValueError):
                validate(bad)
        with self.assertRaises(ValueError):
            validate(original[:-1])


if __name__ == '__main__':
    unittest.main(verbosity=2)
