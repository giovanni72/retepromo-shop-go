import unittest
from datetime import date

from orbstack_retention import obsolete_releases, retained_backups


class RetentionTest(unittest.TestCase):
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
