import assert from 'node:assert/strict';
import test from 'node:test';
import { assistantIdentity, assistants } from '../resources/js/types/assistantIdentity.ts';
import {
    productFeatures,
    requestedSizes,
    productReference,
    helpTopic,
    printIntent,
    printMatch,
    orderedVariants,
    interpretRequest,
    retryQuery,
    sizeSplit,
    splitWithPrinting,
    quoteTotals,
} from '../resources/js/types/remo.ts';

test('Assistant names follow the selected portrait unless the store sets a custom name', () => {
    assert.equal(assistantIdentity().name, 'Remo');
    assert.equal(assistantIdentity({ assistant_avatar: 'unknown' }).id, 'remo');
    for (const name of ['Remo', 'Mia', 'Zeta', 'Lumo']) {
        const style = { assistant_avatar: name.toLowerCase(), assistant_name: '  ' };
        const original = assistantIdentity(style);
        assert.equal(original.name, name);
        assert.deepEqual(assistantIdentity({ ...style, assistant_name: '  Èlia ' }), { ...original, name: 'Èlia' });
    }
});

test('Each assistant uses its full portrait above the sprite labels, including with a custom name', () => {
    for (const [index, { id, portrait }] of assistants.entries()) {
        const identity = assistantIdentity({ assistant_avatar: id, assistant_name: 'Èlia' });
        const [x, y, width, height] = identity.portrait.split(' ').map(Number);
        assert.equal(identity.portrait, portrait);
        assert.ok(x >= 0 && width > 0 && x + width <= 1536, id);
        assert.equal(Math.floor((x + width / 2) / 384), index, id);
        assert.ok(y >= 0 && height > 0 && y + height <= 600, id);
        assert.ok(!('badge' in identity), id);
    }
});

test('Remo pairs sizes with variants and rejects ambiguous or partial matches', () => {
    const sizes = [
        { id: 2363, size: 'M' },
        { id: 2362, size: 'L' },
    ];
    assert.deepEqual(sizeSplit('50 M e 50 L', sizes), { 2363: 50, 2362: 50 });
    assert.deepEqual(sizeSplit('20 taglia M, 30 l', sizes), { 2363: 20, 2362: 30 });
    for (const q of ['50 M e 50 XL', '50 M e 20 M', 'E per 200?', '50 M e 50 L blu'])
        assert.equal(sizeSplit(q, sizes), undefined);
    assert.equal(sizeSplit('50 M', [...sizes, { id: 5, size: 'M' }]), undefined);
});
test('Remo keeps setup included once and rejects missing print offers', () => {
    const p = {
        quantity: 10,
        goods_net: '11310',
        goods_gross: '13798',
        options: [{ combination_id: 19, net: '1400', gross: '1708', setup_gross: '500', a3_net: null, a3_gross: null }],
    };
    assert.equal(quoteTotals(p, null).gross, 13798n);
    const t = quoteTotals(p, { id: 19, a3: false });
    assert.equal(t.net, 12710n);
    assert.equal(t.gross, 15506n);
    assert.equal(t.vat, 2796n);
    assert.equal(t.average, 1271n);
    assert.equal(quoteTotals(p, { id: 19, a3: true }), null);
    assert.equal(quoteTotals(p, { id: 20, a3: false }), null);
});

test('Remo preserves custom axes and orders clothing sizes', () => {
    const original = ['L', 'S', '3XL', 'XL', 'M', 'XS'];
    assert.deepEqual(
        orderedVariants(original, (s) => s),
        ['XS', 'S', 'M', 'L', 'XL', '3XL'],
    );
    assert.deepEqual(
        orderedVariants(['2/3', '10/11'], (s) => s),
        ['2/3', '10/11'],
    );
});
test('Only one retry on a transient inference failure', async () => {
    const c = new AbortController();
    let count = 0;
    const fail = async (status) => {
        count++;
        throw new Error('test', { cause: status });
    };
    await assert.rejects(interpretRequest(() => fail(503), c.signal));
    assert.equal(count, 2);
    await assert.rejects(interpretRequest(() => fail(429), c.signal));
    assert.equal(count, 3);
    c.abort();
    await assert.rejects(interpretRequest(() => fail(503), c.signal));
    assert.equal(count, 4);
});

test('Remo asks only for missing print details and never invents a combination', () => {
    const options = [
        { combination_id: 1, technique: 'Serigrafia 1 colore', position: 'Lato Cuore' },
        { combination_id: 2, technique: 'Serigrafia 2 colori', position: 'Retro' },
    ];
    assert.equal(printIntent('Cerco 100 magliette bianche').mode, '');
    assert.equal(printIntent('Magliette neutre').mode, 'plain');
    assert.equal(printIntent('senza personalizzazione').mode, 'plain');
    assert.equal(printIntent('Le voglio personalizzate').mode, 'printed');
    const request = printIntent('Serigrafia a due colori sulla schiena');
    assert.equal(printMatch(options, request.technique, request.position).choice.combination_id, 2);
    assert.equal(printMatch(options, 'serigrafia', '').type, '');
    assert.equal(printMatch(options, 'Serigrafia 1 colore', '').choice, undefined);
    assert.equal(printMatch(options, 'Serigrafia 1 colore', 'retro').choice, undefined);
});

test('Remo distinguishes catalogue models without mistaking quantities for product numbers', () => {
    const cards = [
        { model: 'CMC-JEZT180', name: "ADULTS' CLASSIC T-SHIRT" },
        { model: 'CMC-JEZT180B', name: "CHILDREN'S CLASSIC T-SHIRT" },
    ];
    assert.deepEqual(productFeatures(cards[1].name), ['junior']);
    assert.deepEqual(productFeatures('da bambino'), ['junior']);
    assert.deepEqual(productFeatures("MEN'S CLASSIC LONGSLEEVE"), ['men', 'long']);
    assert.equal(productReference('la seconda', cards), 1);
    assert.equal(productReference('JEZT180', cards), 0);
    assert.equal(productReference('100', cards), -1);
});

test('Initial request retains the size split separately from print colours', () => {
    assert.equal(requestedSizes('100 magliette bianche 50 M e 50 L con serigrafia 2 colori'), '50 M, 50 L');
    assert.equal(requestedSizes('100 magliette bianche con logo 2 colori'), '');
});

test('Remo preserves a full size split with printing instructions', () => {
    const variants = [
        { id: 1, size: 'M' },
        { id: 2, size: 'L' },
    ];
    const message = '50 M e 50 L con serigrafia a un colore lato cuore';
    assert.deepEqual(splitWithPrinting(message, variants), { 1: 50, 2: 50 });
    assert.equal(printIntent(message).position, 'lato cuore');
    assert.equal(splitWithPrinting('50 M e 50 XL con ricamo', variants), undefined);
    assert.equal(splitWithPrinting('50 M con stampa e 30 L', variants), undefined);
    assert.equal(splitWithPrinting('50 M con 50 L', variants), undefined);
});

test('Retry changes only the introductory words and retains all search constraints', async () => {
    const q = 'Cerco 100 magliette bianche Russell';
    const calls = [];
    const result = await interpretRequest(async (retry) => {
        calls.push(retry ? retryQuery(q) : q);
        if (!retry) throw new Error('test', { cause: 503 });
        return 100;
    }, new AbortController().signal);
    assert.deepEqual(calls, [q, '100 magliette bianche Russell']);
    assert.equal(result, 100);
    assert.equal(retryQuery('50 M e 50 L'), '50 M e 50 L');
});

test('Remo and classic share position IDs, A3 and all printing costs without duplicates', async () => {
    const { transferPrint, classicSelections } = await import('../resources/js/types/quoteTransfer.ts');
    const p = {
        quantity: 100,
        goods_net: '24800',
        goods_gross: '30256',
        options: [
            {
                position_id: 7,
                position: 'Lato Cuore',
                technique: 'Serigrafia',
                combination_id: 18,
                net: '9000',
                gross: '10980',
            },
            {
                position_id: 12,
                position: 'Retro',
                technique: 'DTF',
                combination_id: 37,
                net: '1000',
                gross: '1220',
                a3_net: '2000',
                a3_gross: '2440',
            },
        ],
    };
    const [front, back] = p.options.map((o, i) => transferPrint(o, i === 1));
    const native = classicSelections([front, back]);
    assert.deepEqual(native, { 7: { id: 18, a3: false }, 12: { id: 37, a3: true } });
    assert.equal(quoteTotals(p, native[7], [native[12]]).gross, 43676n);
    assert.equal(quoteTotals(p, front, [front]), null);
    assert.equal(quoteTotals({ ...p, options: p.options.slice(0, 1) }, front, [back]), null);
    assert.equal(quoteTotals(p, null).gross, 30256n);
});

test('Remo offers only unused positions and makes a removed position available again', async () => {
    const { remainingPrints } = await import('../resources/js/types/remo.ts');
    const options = [
        { combination_id: 7, position_id: 11 },
        { combination_id: 8, position_id: 11 },
        { combination_id: 9, position_id: 12 },
        { combination_id: 10, position_id: 13 },
    ];
    assert.deepEqual(remainingPrints(options, { id: 7 }, [{ id: 9 }]), options.slice(3));
    assert.deepEqual(remainingPrints(options, { id: 8 }, []), options.slice(2));
    assert.deepEqual(remainingPrints(options, null, []), options);
});

test('Remo distinguishes help from requests for items with a logo', () => {
    assert.equal(helpTopic('Come faccio un preventivo?'), 'quote');
    assert.equal(helpTopic('Che differenza c’è tra neutro e personalizzato?'), 'supply');
    assert.equal(helpTopic('Dove posso caricare il file?'), 'artwork');
    assert.equal(helpTopic('Cerco 50 polo con logo'), undefined);
});

test('Grouped quantities stay with their sizes and decimal fragments are ignored', () => {
    const variants = [
        { id: 1, size: 'M' },
        { id: 2, size: 'L' },
    ];
    for (const [q, locale] of [
        ['1.000 M e 500 L', 'it'],
        ['1,000 M and 500 L', 'en'],
        ['1 000 M et 500 L', 'fr'],
    ]) {
        assert.equal(requestedSizes(q, locale), '1000 M, 500 L');
        assert.deepEqual(sizeSplit(q, variants, locale), { 1: 1000, 2: 500 });
    }
    assert.equal(requestedSizes('1.25 M e 500 L'), '');
    assert.equal(requestedSizes('1.000.000 M'), '');
});
