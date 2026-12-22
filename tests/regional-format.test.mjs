import test from 'node:test';
import assert from 'node:assert/strict';
import { formatLocale, minorMoney } from '../resources/js/types/catalog.ts';
import { displayPrice } from '../resources/js/types/priceDisplay.ts';
test('Formatting keeps cents exact for credits, large integers and regional digits', () => {
    for (const language of ['it', 'en', 'fr', 'de', 'es', 'pt-br', 'ar-eg']) {
        const locale = formatLocale(language);
        const native = new Intl.NumberFormat(locale, { currency: 'EUR', style: 'currency' });
        for (const n of [0, 1, 10, 101, 123456, -1, -50, -192]) {
            assert.equal(minorMoney(n, 'EUR', locale), native.format(n / 100));
        }
    }
    assert.equal(minorMoney('900719925474099312', 'EUR', 'en-GB'), '€9,007,199,254,740,993.12');
    assert.equal(formatLocale('pt-br'), 'pt-BR');
    assert.equal(formatLocale('xx-xx', 'en'), 'en-GB');
    assert.equal(formatLocale('invalid/region'), 'it-IT');
});
test('Translated VAT labels preserve display mode, net and gross', () => {
    assert.deepEqual(displayPrice('both', false, '100', '122', { excluded: '+ TVA', included: 'TTC' }), [
        { amount: '100', tax: '+ TVA' },
        { amount: '122', tax: 'TTC' },
    ]);
});

import { formatRegionalDate } from '../resources/js/types/regionalDate.ts';
test('Store dates retain the configured order, time zone and calendar through DST and language changes', () => {
    const options = { time_zone: 'Europe/Rome', date_format: 'dmy' };
    assert.equal(formatRegionalDate('2026-03-29T00:59:59Z', options, true, 'fr-FR'), '29/03/2026 01:59:59');
    assert.equal(formatRegionalDate('2026-03-29T01:00:00Z', options, true, 'en-GB'), '29/03/2026 03:00:00');
    assert.equal(
        formatRegionalDate('2026-03-29T01:00:00Z', { ...options, date_format: 'ymd' }, false, 'ar-EG'),
        '٢٠٢٦-٠٣-٢٩',
    );
    assert.equal(
        formatRegionalDate('2026-03-29T01:00:00Z', { time_zone: 'Invalid', date_format: 'mdy' }, false),
        '03/29/2026 UTC',
    );
    assert.equal(formatRegionalDate('invalid', options), '—');
});
