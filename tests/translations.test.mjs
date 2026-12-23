import test from 'node:test';
import assert from 'node:assert/strict';
import { createSSRApp, h, ref } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { mergeRows } from '../resources/js/composables/translationFiles.ts';
import { translator } from '../resources/js/composables/translator.ts';
import fr from '../resources/translations/locales/fr.json' with { type: 'json' };
import login from '../resources/translations/login.json' with { type: 'json' };

test('Changing locale keeps legacy translations and substitutes values once', () => {
    const locale = ref('it');
    const { text, choice } = translator(() => locale.value, login);
    assert.equal(text('Sign in'), 'Accedi');
    assert.equal(text('Spedizioni', 'Shipping'), 'Spedizioni');
    assert.equal(text('Welcome, :name!', { name: ':name' }), 'Ciao, :name!');
    assert.equal(text('Unknown'), 'Unknown');
    assert.equal(choice(':count products', 0), '0 prodotti');
    assert.equal(choice(':count products', 1), '1 prodotto');
    locale.value = 'en';
    assert.equal(text('Sign in'), 'Sign in');
    assert.equal(text('Spedizioni', 'Shipping'), 'Shipping');
    assert.equal(choice(':count products', 2), '2 products');
});

test('Concurrent SSR renders keep separate dictionaries and escape values', async () => {
    const render = (locale) =>
        renderToString(
            createSSRApp({
                setup() {
                    const { text } = translator(() => locale, login);
                    return () => h('p', text('Welcome, :name!', { name: '<Ada>' }) + ' ' + text('Sign in'));
                },
            }),
        );
    assert.deepEqual(await Promise.all([render('it'), render('en')]), [
        '<p>Ciao, &lt;Ada&gt;! Accedi</p>',
        '<p>Welcome, &lt;Ada&gt;! Sign in</p>',
    ]);
});

test('Contextual keys preserve two Italian labels for the same English phrase', () => {
    const area = { Shipping: 'Spedizione', 'Shipping [2]': { it: 'Consegna', en: 'Shipping' } };
    const it = translator(() => 'it', area);
    const en = translator(() => 'en', area);
    assert.equal(it.text('Shipping'), 'Spedizione');
    assert.equal(it.text('Shipping [2]'), 'Consegna');
    assert.equal(en.text('Shipping [2]'), 'Shipping');
});

import shop from '../resources/translations/ui/shop.json' with { type: 'json' };

test('Cart messages use the active storefront language and count', () => {
    const locale = ref('it');
    const { text } = translator(() => locale.value, shop);
    assert.equal(text(':value0 cart lines', { value0: 3 }), '3 righe nel carrello');
    locale.value = 'en';
    assert.equal(text(':value0 cart lines', { value0: 3 }), '3 cart lines');
});

import configurator from '../resources/translations/ui/configurator.json' with { type: 'json' };
import catalog from '../resources/translations/ui/adminCatalog.json' with { type: 'json' };

test('Module messages follow independent administrator and customer languages', () => {
    const customer = ref('it');
    const administrator = ref('en');
    const wizard = translator(() => customer.value, configurator);
    const payments = translator(() => customer.value, shop);
    const imports = translator(() => administrator.value, catalog);
    assert.equal(wizard.text('Setup fee from'), 'Impianto da');
    assert.equal(imports.text('Central catalogue'), 'Central catalogue');
    assert.equal(payments.text('Pay with PayPal'), 'Paga con PayPal');
    const card = 'Your card details are handled by Stripe and never reach the store.';
    assert.match(payments.text(card), /^I dati della carta/);
    administrator.value = 'it';
    customer.value = 'en';
    assert.equal(imports.text('Import from Koala'), 'Importa da Koala');
    assert.equal(wizard.text('Quantity'), 'Quantity');
    assert.equal(payments.text(card), card);
});

import { serialize, parseFile } from '../resources/js/composables/translationFiles.ts';

test('Translation files preserve quoted lines, commas and spaces across formats', () => {
    const rows = [
        { key: 'Order %s', value: ' Récapitulatif, "bleu"\n%s ' },
        { key: 'Name', value: '=1+2' },
    ];
    const keys = rows.map((row) => row.key);
    for (const csv of [true, false]) {
        const input = serialize('fr', 'shop', rows, csv);
        assert.deepEqual(parseFile(input, 'fr', 'shop', keys), rows);
        assert.throws(() => parseFile(input, 'de', 'shop', keys));
        assert.throws(() => parseFile(input, 'fr', 'admin', keys));
        assert.throws(() => parseFile(input, 'fr', 'shop', ['Name']));
        assert.throws(() => parseFile(serialize('fr', 'shop', [...rows, ...rows], csv), 'fr', 'shop', keys));
        if (csv) assert.match(input, /"'=1\+2"/);
    }
});

test('Store translations are scoped to the current render with Italian fallback', () => {
    const values = ref({ Cart: 'Mon panier' });
    const first = translator(
        () => 'fr',
        shop,
        () => values.value,
    );
    const second = translator(() => 'fr', shop);
    assert.equal(first.text('Cart'), 'Mon panier');
    assert.equal(second.text('Cart'), 'Panier');
    values.value = {};
    assert.equal(first.text('Cart'), 'Panier');
    assert.equal(first.text(':value0 cart lines', { value0: 2 }), '2 lignes dans le panier');
    assert.equal(first.text('Lingue attive e ordine', 'Active languages and order'), fr['Active languages and order']);
    assert.equal(first.text('Nome fornito dal negozio', 'Order'), 'Nome fornito dal negozio');
    assert.equal(translator(() => 'fr', { Unknown: 'Sconosciuto' }).text('Unknown'), 'Sconosciuto');
});

test('Contextual overrides do not cross areas and plural rules apply during SSR', () => {
    const area = { Active: { id: 'products.active', it: 'Attive', en: 'Active' } };
    const custom = translator(
        () => 'it',
        area,
        () => ({ 'products.active': 'Disponibili' }),
    );
    assert.equal(custom.text('Active'), 'Disponibili');
    assert.equal(translator(() => 'it', area).text('Active'), 'Attive');
    assert.equal(translator(() => 'fr').choice(':count products', 0), '0 produit');
    assert.equal(translator(() => 'de').choice(':count products', 2), '2 Produkte');
});

test('Regional fallback and protected imports keep local overrides and intentional resets', () => {
    const t = translator(
        () => 'pt-br',
        shop,
        () => ({ Cart: 'Sacola' }),
        () => 'en',
    );
    assert.equal(t.text('Cart'), 'Sacola');
    assert.equal(t.text('Password'), 'Password');
    const catalog = {
        one: { legacy: 'Active' },
        two: { legacy: 'Active' },
        three: { legacy: 'Active' },
        four: { legacy: 'Active' },
    };
    const rows = [
        { key: 'Active', value: 'Shared' },
        { key: 'four', value: 'Specific' },
    ];
    const { result, skipped } = mergeRows(
        rows,
        catalog,
        { one: 'Local', two: '' },
        { one: 'Original' },
        () => '',
        true,
    );
    assert.equal(skipped, 2);
    assert.deepEqual(result, { one: 'Local', two: '', three: 'Shared', four: 'Specific' });
});

import { emailError, passwordError, addressLabelError } from '../resources/js/composables/formValidation.ts';

test('Registration, addresses and uploads follow the customer language', () => {
    for (const [locale, email, file] of [
        ['fr', 'Saisissez votre adresse e-mail.', 'Sélectionner un fichier'],
        ['de', 'Geben Sie Ihre E-Mail-Adresse ein.', 'Datei auswählen'],
        ['es', 'Introduce tu correo electrónico.', 'Seleccionar archivo'],
    ]) {
        const { text } = translator(() => locale);
        assert.equal(emailError('', text), email);
        assert.equal(text('Seleziona file', 'Select file'), file);
        assert.notEqual(emailError('x', text), emailError('x'));
        assert.notEqual(passwordError('short', '', text), passwordError('short', ''));
        assert.notEqual(addressLabelError('', text), addressLabelError(''));
    }
});

test('Regional plural rules use published forms and preserve older labels', () => {
    const forms = { ':count products [one]': ':count produto', ':count products [other]': ':count produtos' };
    const pt = translator(
        () => 'pt-br',
        undefined,
        () => forms,
        () => 'en',
    );
    assert.equal(pt.choice(':count products', 0), '0 produto');
    assert.equal(pt.choice(':count products', 1), '1 produto');
    assert.equal(pt.choice(':count products', 3), '3 produtos');
    const partial = translator(
        () => 'en',
        undefined,
        () => ({ ':count products [other]': ':count items' }),
    );
    assert.equal(partial.choice(':count products', 1), '1 product');
    assert.equal(partial.choice(':count products', 2), '2 items');
    const pl = translator(
        () => 'pl',
        undefined,
        () => ({ ':count products [few]': ':count produkty' }),
    );
    assert.equal(pl.choice(':count products', 3), '3 produkty');
    const legacy = translator(
        () => 'it',
        undefined,
        () => ({ products: 'articoli' }),
    );
    assert.equal(legacy.choice(':count products', 2), '2 articoli');
});

import de from '../resources/translations/locales/de.json' with { type: 'json' };
import es from '../resources/translations/locales/es.json' with { type: 'json' };
import errors from '../resources/translations/ui/errors.json' with { type: 'json' };
import pairs from '../resources/translations/locales/pairs.json' with { type: 'json' };
import { errorText } from '../resources/js/pages/errorText.ts';
import { payments, proofs, progress } from '../resources/js/components/orders/customerStatus.ts';
import * as orders from '../resources/js/types/orders.ts';

test('Error pages and recovery notices follow the reader language', () => {
    const titles = {
        it: 'Pagina non trovata',
        en: 'Page not found',
        fr: 'Page introuvable',
        de: 'Seite nicht gefunden',
        es: 'Página no encontrada',
    };
    const lines = { fr, de, es };
    for (const [code, title] of Object.entries(titles)) {
        const { text } = translator(
            () => code,
            errors,
            () => lines[code],
        );
        assert.equal(errorText(404, text, false).title, title);
        if (lines[code]) for (const key of Object.keys(errors)) assert.ok(lines[code][key], `${code}: ${key}`);
    }
});

test('Customer order labels are translated in every storefront language', () => {
    const order = {
        status: 'placed',
        payment_status: 'paid',
        fulfillment_status: 'pending',
        snapshot: { shipping: { kind: 'delivery' }, lines: [{ personalized: true }] },
    };
    const pickup = { ...order, snapshot: { ...order.snapshot, shipping: { kind: 'pickup' } } };
    const match = (italian, english) => Object.keys(italian).map((key) => [italian[key], english[key]]);
    const labels = [
        ...Object.values(payments),
        ...Object.values(proofs),
        ...[order, pickup].flatMap((entry) => progress(entry).map((step) => step.label)),
        ...match(orders.orderStatus, orders.englishOrderStatus),
        ...match(orders.onlinePaymentStatus, orders.englishOnlinePaymentStatus),
        ...match(orders.onlineRefundStatus, orders.englishOnlineRefundStatus),
    ];
    for (const [italian, english] of labels) {
        assert.equal(pairs[english], italian, english);
        for (const [code, lines] of Object.entries({ fr, de, es })) assert.ok(lines[english], `${code}: ${english}`);
    }
});

test('Bilingual phrases interpolate values and shared labels read the current language', async () => {
    const { text } = translator(() => 'fr');
    assert.equal(text('Colore :a', 'Colour :a', { a: 2 }), 'Couleur 2');
    const { mockupLabels } = await import('../resources/js/types/mockups.ts');
    assert.equal(mockupLabels.confirmed, 'Confermato');
    assert.deepEqual(Object.keys({ ...mockupLabels }), [
        'none',
        'to_prepare',
        'awaiting_confirmation',
        'revision',
        'confirmed',
    ]);
});
