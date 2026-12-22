import tempfile
import unittest
from pathlib import Path

from translations import catalogs


class CatalogTest(unittest.TestCase):
    def test_invalid_messages(self):
        for data in [
            '{"Save":"Salva","Save":"Registra"}',
            '{"Save":""}',
            '{"Hello :name":"Ciao :user"}',
            '{":count products":{"it":{"other":":count prodotti"}}}',
            '{"Submit":"Invia"}',
        ]:
            with self.subTest(data=data), tempfile.TemporaryDirectory() as tmp:
                source = Path(tmp)
                (source / "common.json").write_text('{"Submit":"Invia"}')
                (source / "login.json").write_text(data)
                with self.assertRaises(ValueError):
                    catalogs(source)

    def test_two_areas(self):
        with tempfile.TemporaryDirectory() as tmp:
            source = Path(tmp)
            (source / "common.json").write_text('{"Save":"Salva"}')
            (source / "login.json").write_text('{"Hello :name":"Ciao :name"}')
            result = catalogs(source)
            self.assertEqual(result["it"], {"Save": "Salva", "Hello :name": "Ciao :name"})
            self.assertEqual(result["en"]["Hello :name"], "Hello :name")


if __name__ == "__main__":
    unittest.main()
