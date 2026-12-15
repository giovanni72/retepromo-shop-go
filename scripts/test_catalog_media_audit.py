from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from catalog_media_audit import inventory


class InventoryTest(unittest.TestCase):
    def test_duplicates_require_matching_profiles(self):
        with TemporaryDirectory() as directory:
            root = Path(directory)
            for name in ('a', 'b', 'c'):
                (root / name).mkdir()
                (root / name / 'original').write_bytes(b'photo')
                (root / name / 'thumbnail.png').write_bytes(b'x' if name == 'c' else b'y')
            (root / 'empty').mkdir()
            (root / 'link').symlink_to(root / 'a')
            self.assertEqual(inventory(root), dict(files=6, bytes=18, duplicate_bytes=11,
                             originals=3, duplicate_originals=2, identical_bundle_bytes=6, incomplete=1))
