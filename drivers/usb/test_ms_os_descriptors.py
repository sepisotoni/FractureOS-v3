import struct
import unittest
import uuid

from ms_os_descriptors import INTERFACE_GUID, VENDOR_REQUEST, response


class MicrosoftDescriptorTests(unittest.TestCase):
    def test_os_string_and_short_read(self):
        data = response(0x80, 6, 0x03EE, 0, 255)
        self.assertEqual(data, b"\x12\x03M\0S\0F\0T\x001\x000\x000\0" + bytes([VENDOR_REQUEST, 0]))
        self.assertEqual(response(0x80, 6, 0x03EE, 0, 8), data[:8])

    def test_compatible_id(self):
        data = response(0xC0, VENDOR_REQUEST, 0, 4, 255)
        self.assertEqual(struct.unpack_from("<IHHB", data), (40, 0x100, 4, 1))
        self.assertEqual(data[16:18], b"\x00\x01")
        self.assertEqual(data[18:26], b"WINUSB\0\0")
        self.assertEqual(data[26:], bytes(14))

    def test_guid_property(self):
        data = response(0xC1, VENDOR_REQUEST, 0, 5, 65535)
        total, version, index, count = struct.unpack_from("<IHHH", data)
        self.assertEqual((total, version, index, count), (len(data), 0x100, 5, 1))
        size, kind, name_len = struct.unpack_from("<IIH", data, 10)
        self.assertEqual((size, kind, name_len), (len(data)-10, 1, 40))
        self.assertEqual(data[20:60].decode("utf-16le"), "DeviceInterfaceGUID\0")
        value_len = struct.unpack_from("<I", data, 60)[0]
        self.assertEqual(value_len, 78)
        self.assertEqual(data[64:].decode("utf-16le"), INTERFACE_GUID + "\0")
        uuid.UUID(INTERFACE_GUID.strip("{}"))
        self.assertEqual(response(0xC1, VENDOR_REQUEST, 0, 5, 10), data[:10])
        self.assertEqual(response(0xC0, VENDOR_REQUEST, 0, 5, 65535), data)

    def test_invalid_requests_not_answered(self):
        for req in [(0x80, 6, 0x03EE, 1), (0xC1, VENDOR_REQUEST, 0, 4),
                    (0xC1, VENDOR_REQUEST, 1, 5), (0xC0, 0x92, 0, 4)]:
            self.assertIsNone(response(*req, 255))
        with self.assertRaises(ValueError):
            response(0x80, 6, 0x03EE, 0, 65536)


if __name__ == "__main__":
    unittest.main()
