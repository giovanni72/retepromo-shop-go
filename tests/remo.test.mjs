import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { assistantIdentity, assistants } from '../resources/js/types/assistantIdentity.ts';
import {
    catalogueQuery,
    comparison,
    proposalCosts,
    budgetBalance,
    mostPieces,
    selectedProposal,
    proposalIntent,
    proposalReferences,
    productDetail,
    createConsultation,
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

test('Remo compares only the selected real lots and honours both budget caps including ties and VAT', () => {
    const a = { estimate: { quantity: 500, gross: 11590, net: 9500 } };
    const b = { estimate: { quantity: 500, gross: 12810, net: 10500 } };
    const brief = { quantity: 500, limits: { total: 60000, unit: 200 } };
    assert.equal(proposalCosts(brief, [a, b]).remaining, 48410);
    assert.equal(proposalCosts({ ...brief, net_budget: true }, [b, a]).remaining, 50500);
    assert.equal(proposalCosts({ ...brief, limits: { unit: 24 } }, [a]).remaining, 410);
    assert.equal(proposalCosts({ ...brief, limits: { total: 11590 } }, [a]).remaining, 0);
    assert.equal(proposalCosts({ ...brief, limits: {} }, [a]).remaining, undefined);
    assert.equal(proposalCosts(brief, [a, b, { ...a }]).cheapest.length, 2);
    assert.equal(proposalCosts(brief, [b]).low, 12810);
    assert.equal(proposalCosts(brief, []), undefined);
    assert.equal(proposalCosts(brief, [a, { estimate: { ...b.estimate, quantity: 600 } }]), undefined);
    assert.equal(proposalCosts(brief, [{ estimate: { ...a.estimate, example: true } }]), undefined);
    assert.equal(proposalCosts({ ...brief, quantity: 0 }, [a, b]), undefined);
});

test('Remo compares affordable quantities and keeps the selected printing quote separate from the original', () => {
    const a = {
        estimate: { quantity: 155, gross: 49922, net: 40920, combination: 506 },
        image: 'orange',
        techniques: [{ quantity: 122, gross: 49713, net: 40748, combination: 507, image: 'green' }],
    };
    const b = { estimate: { quantity: 142, gross: 49720, net: 40754 } };
    assert.equal(mostPieces([b, a], false), a);
    const alternative = selectedProposal(a, 507);
    assert.equal(alternative.price_cents, 407);
    assert.equal(alternative.image, 'green');
    assert.equal(alternative.estimate.quantity, 122);
    assert.equal(mostPieces([alternative, b], false), b);
    assert.equal(selectedProposal(a, 506), a);
    assert.equal(a.estimate.quantity, 155);
    assert.equal(selectedProposal(a, 999), a);
    const equal = { estimate: { quantity: 155, gross: 49713, net: 40748 } };
    assert.equal(mostPieces([a, equal], true), equal);
});

test('Remo uses the smaller cap and keeps the VAT basis in the live quote', () => {
    assert.equal(budgetBalance({ total: 50000, net: false }, 155, 40920n, 49922n), 78n);
    assert.equal(budgetBalance({ total: 50000, unit: 320, net: false }, 155, 40920n, 49922n), -322n);
    assert.equal(budgetBalance({ total: 40920, net: true }, 155, 40920n, 49922n), 0n);
    assert.equal(budgetBalance({ unit: 0, net: true }, 155, 40920n, 49922n), -40920n);
    assert.equal(budgetBalance({ net: true }, 155, 40920n, 49922n), undefined);
});

test('Remo keeps contextual actions local but forwards changed requirements to the assistant', () => {
    assert.equal(proposalIntent('Quale mi consigli?'), 'value');
    assert.equal(proposalIntent('Mostrami alternative'), 'more');
    assert.equal(proposalIntent('Confrontale!'), 'compare');
    assert.equal(proposalIntent('Quale mi consigli per una fiera?'), undefined);
    assert.equal(proposalIntent('Mostrami alternative a 2 euro'), undefined);
    const models = ['Penna', 'Borraccia', 'Tazza'].map((name, i) => ({ model: 'SKU-' + i, name }));
    assert.deepEqual(proposalReferences('Confronta la prima e la terza', models), [models[0], models[2]]);
    assert.deepEqual(proposalReferences('Perché la seconda?', models), [models[1]]);
    assert.deepEqual(proposalReferences('Perché scegliere SKU-2?', models), [models[2]]);
    assert.deepEqual(proposalReferences('Confronta il primo e il primo', models), []);
    assert.deepEqual(proposalReferences('Confronta la prima con la quarta', models), []);
    assert.deepEqual(proposalReferences('Perché la seconda costa così tanto?', models), []);
    assert.equal(productDetail('Tazza in ceramica   tecnica di stampa consigliata: UV'), 'Tazza in ceramica');
    assert.equal(productDetail(), '');
});

test('Remo compares only totals for equal quantities, with ties left unranked', () => {
    const row = { quantity: 100, gross: 1120 };
    assert.equal(comparison([]), undefined);
    assert.equal(comparison([row, row]), undefined);
    assert.equal(comparison([row, { quantity: 50, gross: 620 }]), undefined);
    assert.deepEqual(comparison([row, { quantity: 100, gross: 900 }, row]), { min: 900, difference: 220 });
});

test('Remo remembers the verified response and retries without storing failed checks', async () => {
    let attempts = 0;
    const consult = createConsultation(
        async () => ({ reply: 'Indicazione da verificare', search: 'tazze con logo', families: 'Tazze' }),
        assert.fail,
        async (input, advice, query) => {
            assert.equal(query, 'tazze');
            assert.equal(advice.families, 'Tazze');
            if (++attempts === 1) throw new Error('Offline');
            if (attempts === 2) assert.deepEqual(input.history, []);
            else assert.deepEqual(input.history, [{ customer: '80 tazze', answer: 'Verifico 96 pezzi?' }]);
            return attempts === 2 ? 'Verifico 96 pezzi?' : 'Tre alternative';
        },
    );
    await assert.rejects(consult.ask('80 tazze', 'it'), /Offline/);
    assert.equal(await consult.ask('80 tazze', 'it'), 'Verifico 96 pezzi?');
    assert.equal(await consult.ask('96 pezzi', 'it'), 'Tre alternative');
});

test('Remo only passes successful catalogue edits to the next AI turn', async () => {
    const calls = [];
    const consult = createConsultation(async (request) => {
        calls.push(request);
        return { reply: 'Nuove idee', search: '' };
    }, assert.fail);
    await assert.rejects(
        consult.ask('Verifica 100 pezzi', 'it', async () => {
            throw new Error('Offline');
        }),
        /Offline/,
    );
    const edit = await consult.ask('Verifica 200 pezzi', 'it', async (input) => {
        assert.deepEqual(input.history, []);
        return 'Due offerte verificate';
    });
    assert.equal(edit, 'Due offerte verificate');
    await consult.ask('E per una scuola?', 'it', async () => undefined);
    assert.equal(calls.length, 1);
    assert.deepEqual(calls[0].history, [{ customer: 'Verifica 200 pezzi', answer: edit }]);
});

test('Remo keeps a bounded private conversation, with the original brief and the latest corrections', async () => {
    const calls = [];
    const consult = createConsultation(async (request) => {
        calls.push(request);
        return { reply: 'Risposta ' + request.message, search: '' };
    }, assert.fail);
    await consult.ask('Gadget con logo', 'it');
    for (let i = 1; i <= 10; i++) await consult.ask(String(i), 'it');
    assert.deepEqual(calls[0], { locale: 'it', message: 'Gadget con logo', history: [] });
    assert.deepEqual(
        calls.at(-1).history.map((e) => e.customer),
        ['Gadget con logo', '3', '4', '5', '6', '7', '8', '9'],
    );
    assert.equal(calls.at(-1).history.at(-1).answer, 'Risposta 9');
    consult.reset();
    await consult.ask('Nuovo progetto', 'it');
    assert.deepEqual(calls.at(-1).history, []);
});

test('Remo keeps printing out of the product filters without losing quantities or formats', () => {
    assert.equal(catalogueQuery('polo verdi, 50 pezzi, personalizzate con logo'), 'polo verdi, 50 pezzi');
    assert.equal(
        catalogueQuery('borracce in acciaio, 28 pezzi, personalizzazione logo'),
        'borracce in acciaio, 28 pezzi',
    );
    assert.equal(catalogueQuery('taccuini A5, 85 pezzi, con logo per ufficio'), 'taccuini A5, 85 pezzi, per ufficio');
    assert.equal(catalogueQuery('shopper in cotone con il logo 200 pezzi'), 'shopper in cotone 200 pezzi');
    assert.equal(catalogueQuery('magliette nere XL 25 pezzi'), 'magliette nere XL 25 pezzi');
    assert.equal(catalogueQuery('borracce 1,5 l con logo, 50 pezzi'), 'borracce 1,5 l, 50 pezzi');
});

test('Both selected oMLX profiles preserve the ten recorded product choices in the catalogue query', () => {
    const read = (file) => readFileSync(new URL('../docs/modulo-ai/' + file, import.meta.url), 'utf8');
    const choices = JSON.parse(read('conversazioni.json')).filter((item) => item.search);
    assert.equal(choices.length, 10);
    for (const [model, file] of [
        ['qwen4-35b', 'conversazioni-omlx.jsonl'],
        ['NemoChonk-Nano-95B-A7B-Preview-oQ4e-mtp', 'conversazioni-iniziali-omlx.jsonl'],
    ]) {
        const turns = read(file)
            .trim()
            .split('\n')
            .map((line) => JSON.parse(line));
        for (const choice of choices) {
            const turn = turns.find((t) => t.id === choice.id && t.model === model && t.turn === 3);
            const query = catalogueQuery(turn.advice.search);
            assert.doesNotMatch(query, /logo|personalizza/i);
            for (const pattern of [choice.search, ...choice.want])
                assert.match(query, new RegExp(pattern, 'i'), model + ' ' + choice.id);
        }
    }
});

test('Remo commits only the catalogue outcome after an explicit choice and keeps context on error', async () => {
    let queries = 0;
    let previous;
    const consult = createConsultation(
        async ({ message, history }) => {
            previous = history;
            if (message === 'errore') throw new Error('test');
            if (message === 'Cercami le shopper')
                return { reply: 'Ci sono 200 shopper disponibili.', search: '200 shopper con logo' };
            return { reply: 'Per la fiera suggerisco le shopper.', search: '' };
        },
        async (query, message) => {
            assert.equal(query, '200 shopper');
            assert.equal(message, 'Cercami le shopper');
            if (!queries++) throw new Error('catalogue offline');
            return 'Nessun risultato';
        },
    );
    assert.equal(await consult.ask('200 gadget per la fiera', 'it'), 'Per la fiera suggerisco le shopper.');
    await assert.rejects(consult.ask('errore', 'it'));
    await assert.rejects(consult.ask('Cercami le shopper', 'it'), /catalogue offline/);
    assert.equal(await consult.ask('Cercami le shopper', 'it'), 'Nessun risultato');
    assert.equal(previous.length, 1);
    await consult.ask('Alternative?', 'it');
    assert.deepEqual(previous[1], { customer: 'Cercami le shopper', answer: 'Nessun risultato' });
    assert.equal(queries, 2);
});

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
    for (const change of [
        'senza il logo',
        'niente logo',
        'togli la stampa',
        'rinuncio al logo',
        'rinuncio alla stampa',
    ])
        assert.equal(printIntent(change).mode, 'plain');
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
