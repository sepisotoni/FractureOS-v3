import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "tools"))
import card_setup as card


class CardSetupTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.base = Path(temp.name)
        self.root = self.base / "card"
        self.sdk = self.base / "sdk"
        self.backup = self.base / "backup"
        self.package = self.base / "package"
        for path in (
            "build/fracture-device",
            "build/platform-probe",
            "assets/branding/fracture.ico",
            "assets/faces/a.face",
            "assets/themes/a.theme",
            "assets/ui/a.bin",
            "device/scripts/boot.sh",
            "device/scripts/control.sh",
            "device/scripts/entry.sh",
        ):
            dest = self.package / path
            dest.parent.mkdir(exist_ok=True, parents=True)
            dest.write_bytes(
                b"FRACTURE_V3_BOOT_ENTRY" if path.endswith("entry.sh") else b"payload"
            )
        self.root.mkdir()
        (self.root / "ttgo.bif").write_bytes(b"DeviceVersionHW=ONE (v6)\r\n")
        (self.root / "ttsystem").write_bytes(b"stock")
        (self.sdk / "build").mkdir(parents=True)
        (self.sdk / "opentom_dist/lib").mkdir(parents=True)
        (self.sdk / "opentom_dist/lib/libc.so.6").write_bytes(b"lib")
        (self.sdk / "opentom_dist/start.sh").write_bytes(b"original")

        def section(addr):
            return (
                (1).to_bytes(4, "little")
                + addr.to_bytes(4, "little")
                + b"a"
                + bytes(16)
            )

        (self.sdk / "build/ttsystem").write_bytes(
            b"TTBL" + section(0x31000000) + section(0x31700000) + bytes(12)
        )

    def apply(self, answer="INSTALL"):
        card.run(self.root, self.sdk, self.backup, lambda _: answer, self.package)

    def test_stock_then_update(self):
        self.apply()
        self.assertEqual((self.backup / "original/ttsystem").read_bytes(), b"stock")
        app = self.root / "fracture-v3"
        self.assertEqual((app / "stock-start.sh").read_bytes(), b"original")
        (app / "settings.cfg").write_bytes(b"preserve")
        (app / "device-ip").write_text("192.168.101.223")
        self.assertEqual(card.inspect(self.root), ("current", card.VERSION))
        self.backup = self.base / "second"
        with patch.object(card, "VERSION", "v88.0.0"):
            self.apply("UPDATE")
            self.assertEqual(card.inspect(self.root), ("current", "v88.0.0"))
        self.assertEqual((app / "previous").read_text().strip(), card.VERSION)
        self.assertEqual((app / "device-ip").read_text(), "192.168.101.223")
        self.assertEqual((app / "settings.cfg").read_bytes(), b"preserve")
        self.assertEqual(card.inspect(self.root)[0], "current")

    def test_refuse_unknown_or_pending_update(self):
        (self.root / "SYSTEM").write_bytes(b"pending")
        with self.assertRaisesRegex(ValueError, "bootloader"):
            self.apply()
        (self.root / "ttgo.bif").write_text("DeviceVersionHW=ONE (v7)")
        with self.assertRaisesRegex(ValueError, "hardware"):
            self.apply()
        self.assertFalse(self.backup.exists())

    def test_no_writes_on_cancel_or_missing_image(self):
        self.apply("no")
        (self.sdk / "build/ttsystem").write_bytes(b"bad")
        with self.assertRaises(ValueError):
            self.apply()
        self.assertFalse(self.backup.exists())
        self.assertEqual((self.root / "ttsystem").read_bytes(), b"stock")

    def test_block_unsafe_backup(self):
        self.backup = self.root / "new"
        with self.assertRaises(ValueError):
            self.apply()

    def test_failed_readback_keeps_boot_image(self):
        with patch.object(card, "copy_verified", side_effect=OSError("readback")):
            with self.assertRaises(OSError):
                self.apply()
        self.assertEqual((self.root / "ttsystem").read_bytes(), b"stock")
