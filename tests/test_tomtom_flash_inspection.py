"""Check boundaries of the read-only flash graphic-table parser."""
import importlib.util
from pathlib import Path
import struct
import unittest

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location('flash_inspect', ROOT / 'tools/inspect-tomtom-boot-flash.py')
flash = importlib.util.module_from_spec(spec)
spec.loader.exec_module(flash)


class FlashInspectionTests(unittest.TestCase):
    def test_record_table_and_bounds(self):
        snapshot = bytearray(flash.FLASH_SIZE)
        first = struct.pack('>IIII', 10, 0, 1, 1) + bytes([1, 7])
        second = struct.pack('>IIII', 10, 80, 1, 1) + bytes([1, 9])
        snapshot[flash.TABLE:flash.TABLE + len(first + second)] = first + second
        records = flash.entries(snapshot)
        self.assertEqual([r[0] for r in records], [0, 80])
        self.assertEqual(records[1][1], flash.TABLE + len(first))
        struct.pack_into('>I', snapshot, flash.TABLE, flash.TABLE_LIMIT)
        with self.assertRaises(ValueError):
            flash.entries(snapshot)


if __name__ == '__main__':
    unittest.main()
