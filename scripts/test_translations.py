import tempfile
import unittest
from pathlib import Path

from translations import catalogs, direct_message, placeholders


class CatalogTest(unittest.TestCase):
    def test_literal_and_format_guards(self):
        self.assertNotEqual(placeholders("%02d"), placeholders("%d"))
        self.assertRegex('catalog.Invalid("id", fmt.Sprintf(`Row %02d`, n))', direct_message)
        self.assertNotRegex('web.Invalid("id", lang.Get(ctx, "Invalid ID"))', direct_message)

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

    def test_literal_and_format_guards(self):
        from translations import direct_message, placeholders
        for call in ['web.Invalid("key", "Testo")', 'catalog.Invalid(field, fmt.Sprintf("Errore %d", n))', 'inertia.Flash(r, "toast", "Salvato.")']:
            self.assertIsNotNone(direct_message.search(call))
        for call in [
            'return Invalid("key", "Testo")',
            'issues.Add("revision", "Riapri la scheda.")',
            'inertia.Flash(r, "toast", inertia.Props{"message": "Lotto in coda."})',
            'web.Redirect(path).With("attribute_notice", "Salvato.")',
        ]:
            self.assertIsNotNone(direct_message.search(call), call)
        for call in [
            'web.Invalid("key", lang.Get(r, "Error"))',
            'func Invalid(field, message string) error {',
            'cache.Add(r, "customer-access:"+grant, true, life)',
            'issues.Add("revision", lang.Get(r, "Reopen the form."))',
            'web.Redirect(path).With("attribute_notice", lang.Get(r, "Saved."))',
        ]:
            self.assertIsNone(direct_message.search(call), call)
        self.assertNotEqual(placeholders("%s %d"), placeholders("%d %s"))
        self.assertEqual(placeholders(":a :b"), placeholders(":b :a"))

    def test_direct_interface_labels(self):
        from translations import direct_labels
        italian = {"Prodotti", "Riapri il metodo", "Attivo"}
        for source in [
            '<template><Page back-label="Prodotti" /></template>',
            '<template><p>\n  Attivo\n</p></template>',
            "const options = [{ value: '', label: 'Prodotti' }];",
        ]:
            self.assertEqual(len(direct_labels(source, italian)), 1, source)
        for source in [
            """<template><Page :back-label="tr('Prodotti', 'Products')" /></template>""",
            "<template><p>{{ tr('Attivo', 'Active') }}</p></template>",
            "const channel = { value: 'Prodotti', label: tr('Prodotti', 'Products') };",
        ]:
            self.assertEqual(direct_labels(source, italian), [], source)

    def test_constant_keys(self):
        from translations import missing_keys
        source = 'return lang.Get(r, catalog.LimitMessage) + lang.Get(ctx, "Saved.") + lang.Get(ctx, key)'
        constants = {"LimitMessage": {"Limite raggiunto."}}
        self.assertEqual(list(missing_keys(source, constants, {"Saved.": "Salvato."})), ["Limite raggiunto."])
        self.assertEqual(list(missing_keys(source, constants, {"Saved.": "", "Limite raggiunto.": ""})), [])


if __name__ == "__main__":
    unittest.main()
