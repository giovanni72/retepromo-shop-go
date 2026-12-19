import subprocess
import unittest
from argparse import Namespace
from datetime import date
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest.mock import patch

import orbstack_retention as retention
from orbstack_retention import obsolete_releases, retained_backups


class RetentionTest(unittest.TestCase):
    @patch("orbstack_retention.subprocess.check_output")
    def test_probes_current_registry_only(self, output):
        output.side_effect = [b'["nuovo.localhost"]', b"ready", b"ready"]
        retention.check_hosts(retention.preview_hosts())
        probes = [call.args[0][-2] for call in output.call_args_list[1:]]
        self.assertEqual(probes, ["Host: localhost:8000", "Host: nuovo.localhost:8000"])

    @patch("orbstack_retention.subprocess.check_output")
    def test_empty_registry_still_requires_central(self, output):
        output.return_value = b"[]"
        self.assertEqual(retention.preview_hosts(), ("localhost",))

    @patch("orbstack_retention.subprocess.check_output")
    def test_registry_failures_are_not_empty_registries(self, output):
        for value in (b"null", b'["bad host"]', b'["shop.localhost:9000"]', b"[null]"):
            output.return_value = value
            with self.assertRaises(RuntimeError):
                retention.preview_hosts()
        output.side_effect = subprocess.CalledProcessError(1, "orbstack-domains")
        with self.assertRaises(subprocess.CalledProcessError):
            retention.preview_hosts()

    @patch("orbstack_retention.subprocess.check_output")
    def test_unavailable_registered_shop_blocks_rotation(self, output):
        for result in (b"unavailable", subprocess.CalledProcessError(22, "curl")):
            output.side_effect = [b"ready", result]
            with self.assertRaisesRegex(RuntimeError, "negozio1.localhost"):
                retention.check_hosts(("localhost", "negozio1.localhost"))

    def test_changed_registry_prevents_deletions(self):
        names = [f"0.4.0-dev.{v}-linux-arm64-" + "a"*16 for v in range(1, 5)]
        backups = [f"2024010{day}T120000Z-" + "A"*26 for day in range(1, 5)]
        checks = [(names[-1], ("localhost",)), (names[-1], ("localhost", "nuovo.localhost"))]
        with TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "activation.lock").touch()
            with (patch.object(retention, "CONTROL", root), patch.object(retention, "ROOT", root),
                  patch.object(retention, "ready", side_effect=checks),
                  patch.object(retention, "directories", side_effect=[set(backups), set(names)]),
                  patch.object(subprocess, "run"), patch("shutil.rmtree") as remove):
                with self.assertRaisesRegex(RuntimeError, "domini cambiati"):
                    retention.run(Namespace(automatic=True, initial=False, apply=True))
                remove.assert_not_called()
                self.assertFalse((root / ".retention-release").exists())

    def test_calendar_days_and_latest_three(self):
        names = [f"202612{day:02d}T120000Z-" + "A"*26 for day in range(8, 18)]
        names += ["20261217T130000Z-" + "B"*26, "20261217T140000Z-" + "C"*26]
        self.assertEqual(retained_backups(names, date(2026, 12, 17)), set(names[3:]))
        self.assertEqual(retained_backups(names, date(2027, 1, 1)), set(names[-3:]))
        self.assertEqual(retained_backups(names, date(2026, 12, 17), True), set(names))

    def test_rome_midnight(self):
        names = [f"20261210T{hour}0000Z-" + "A"*26 for hour in (21, 22, 23)]
        names += [f"20261217T{hour}0000Z-" + "B"*26 for hour in (10, 11, 12)]
        self.assertEqual(retained_backups(names, date(2026, 12, 17)), set(names[2:]))

    def test_protects_active_previous_two_and_staged(self):
        names = [f"0.4.0-dev.{v}-linux-arm64-" + "a"*16 for v in (8, 9, 10, 11, 12)]
        self.assertEqual(obsolete_releases(names, names[3]), {names[0]})


if __name__ == "__main__":
    unittest.main()
