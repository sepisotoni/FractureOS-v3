"""Verify the menu handshake and watchdog without touching USB on the test host."""

import os
from pathlib import Path
import subprocess
import tempfile
import time
import unittest


class MenuTrial(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory(prefix="fracture-usb-menu-test-")
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.stage = self.root / "fracture-mux-abcd"
        self.control = self.root / "menu"
        self.marker = self.root / "marker"
        self.network = self.root / "ethernet"
        self.log = self.root / "operations"
        self.stage.mkdir()
        self.network.touch()
        self.marker.write_text("FRACTURE-DEV-V1\n")
        (self.stage / "device-ip").write_text("192.168.101.115\n")
        for name in ("controller.ko", "gadgetfs.ko"):
            (self.stage / name).write_bytes(b"fixture")
        worker = self.stage / "echo"
        worker.write_text("#!/bin/sh\nexec /bin/sleep 60\n")
        worker.chmod(0o755)
        source = (Path(__file__).resolve().parents[1] / "drivers/usb/run-test-gadget.sh").read_text()
        self.launcher = self.root / "run.sh"
        self.launcher.write_text(source.replace("/tmp/fracture-usb-menu", str(self.control))
                                 .replace("/mnt/sdcard/fracture-dev.enable", str(self.marker))
                                 .replace("/tmp/fracture-mux-", str(self.stage)[:-4]))
        mock = self.root / "bin"
        mock.mkdir()
        tools = {
            "uname": "echo 2.6.13-LeddaZ",
            "grep": 'if [ "${3:-}" = /proc/barcelona/usbname ]; then exit 0; fi\nexec /usr/bin/grep "$@"',
            "route": 'if [ "$1" = -n ]; then exit 0; fi\necho "route $*" >> "$TRIAL_LOG"',
            "sleep": "exec /bin/sleep 0.01",
            "ifconfig": '''if [ "$#" = 1 ]; then
    test -f "$TRIAL_NETWORK" && echo "inet addr:192.168.101.115 "
elif [ "$2" = down ]; then
    echo down >> "$TRIAL_LOG"
    rm "$TRIAL_NETWORK"
else
    echo up >> "$TRIAL_LOG"
    test "${TRIAL_FAIL_RESTORE:-0}" = 1 || touch "$TRIAL_NETWORK"
fi''',
        }
        for name in ("rmmod", "insmod", "mount", "umount"):
            tools[name] = 'echo "${0##*/} $*" >> "$TRIAL_LOG"'
        for name, body in tools.items():
            tool = mock / name
            tool.write_text("#!/bin/sh\n" + body + "\n")
            tool.chmod(0o755)
        self.env = {**os.environ, "PATH": str(mock) + ":" + os.environ["PATH"],
                    "TRIAL_LOG": str(self.log), "TRIAL_NETWORK": str(self.network)}

    def arm(self, fail_restore=False):
        if fail_restore:
            self.env["TRIAL_FAIL_RESTORE"] = "1"
        proc = subprocess.Popen(
            ["/bin/sh", str(self.launcher), str(self.stage), "0x1209", "0x0002", "--wait-for-menu"],
            env=self.env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        )
        self.addCleanup(self.stop, proc)
        self.wait_phase("ready")
        return proc

    @staticmethod
    def stop(proc):
        if proc.poll() is None:
            proc.terminate()
            proc.wait(timeout=5)

    def wait_phase(self, expected):
        phase = self.control / "phase"
        deadline = time.monotonic() + 4
        while time.monotonic() < deadline:
            if phase.exists() and phase.read_text().strip() == expected:
                return
            time.sleep(0.015)
        self.fail(f"trial never reported {expected}")

    def test_waits_for_selection_and_restores_on_request(self):
        proc = self.arm()
        self.assertTrue(self.network.exists())
        self.assertFalse(self.log.exists())
        (self.control / "start").touch()
        self.wait_phase("active")
        self.assertFalse(self.network.exists())
        (self.control / "stop").touch()
        self.assertEqual(proc.wait(timeout=5), 0)
        self.assertTrue(self.network.exists())
        self.assertFalse(self.control.exists())
        self.assertIn("insmod /lib/modules/2.6.13-LeddaZ/kernel/drivers/usb/gadget/g_ether.ko", self.log.read_text())

    def test_removing_marker_while_waiting_keeps_ethernet(self):
        proc = self.arm()
        self.marker.unlink()
        self.assertEqual(proc.wait(timeout=5), 0)
        self.assertTrue(self.network.exists())
        self.assertFalse(self.log.exists())
        self.assertFalse(self.control.exists())

    def test_active_watchdog_restores_without_a_host(self):
        proc = self.arm()
        (self.control / "start").touch()
        self.wait_phase("active")
        self.assertEqual(proc.wait(timeout=5), 0)
        self.assertTrue(self.network.exists())
        self.assertFalse(self.control.exists())

    def test_failed_restore_reports_recovery(self):
        proc = self.arm(fail_restore=True)
        (self.control / "start").touch()
        self.wait_phase("active")
        (self.control / "stop").touch()
        self.assertEqual(proc.wait(timeout=5), 0)
        self.wait_phase("recovery")
        self.assertFalse(self.network.exists())
