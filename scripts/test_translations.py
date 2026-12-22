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


class InventoryTest(unittest.TestCase):
    def test_explicit_and_inherited(self):
        from translation_coverage import coverage
        result = coverage('Cart', {'example:1': 'if locale == "en" {'})
        self.assertIn('example:1', result['language_branches'])
        self.assertNotIn('Details', result['ambiguous'])
        self.assertNotIn('Cart', result['possibly_unused']['ui/shop'])
        shop = result['coverage']['ui/shop']
        self.assertEqual(shop['it']['inherited'], 0)
        for area, data in result['coverage'].items():
            for code in ('fr', 'es', 'de'):
                self.assertEqual(data[code]['missing'], [], (area, code))
        self.assertEqual(shop['fr']['total'], shop['fr']['explicit'] + shop['fr']['inherited'])
