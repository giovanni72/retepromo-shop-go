import assert from 'node:assert/strict';
import test from 'node:test';
import { groupCartLines, variantDescription } from '../resources/js/types/cart.ts';

function line(configuration_id, quantity, gross) {
    return {
        configuration_id,
        quantity,
        code: '63402-L',
        product_code: '63402',
        totals: { gross, net: String(BigInt(gross) - 100n) },
    };
}

test('A configuration keeps its exact total and rounds only the displayed average', () => {
    const groups = groupCartLines([
        line('logo', 2, '1000'),
        line('neutral', 2, '800'),
        line('logo', 1, '601'),
        line('other-logo', 2, '1100'),
        line('', 1, '400'),
        line('', 1, '500'),
    ]);
    assert.equal(groups.length, 5);
    assert.deepEqual(
        groups.map((group) => group.gross),
        ['1601', '800', '1100', '400', '500'],
    );
    assert.equal(groups[0].quantity, 3);
    assert.equal(groups[0].code, '63402');
    assert.equal(groups[0].unit, '534');
    assert.equal(groups[0].net, '1401');
    assert.equal(groups[0].unitNet, '467');
    assert.deepEqual(
        groups[0].members.map(({ index }) => index),
        [0, 2],
    );
});

test('A variant issue prevents a partial configuration price', () => {
    const [group] = groupCartLines([line('a', 1, '800'), { ...line('a', 2, '1000'), issue: 'Stock' }]);
    assert.equal(group.issue, 'Stock');
    assert.equal(group.gross, null);
    assert.equal(group.unit, null);
});

test('A requested print remains personalised even when there is no available print price', () => {
    const groups = groupCartLines([
        { ...line('print', 2, '1000'), personalized: true, issue: 'Minimum' },
        line('neutral', 2, '1000'),
        { ...line('saved', 2, '1000'), prints: [{ technique: 'Serigrafia' }] },
    ]);
    assert.equal(groups[0].personalized, true);
    assert.equal(groups[0].unit, null);
    assert.equal(groups[1].personalized, false);
    assert.equal(groups[2].personalized, true);
});

test('Direct variants keep their labels and stay separate', () => {
    const direct = {
        ...line('', 1, '500'),
        variant_values: [
            { axis: 'Taglia', axis_en: 'Size', name: 'L' },
            { axis: 'Colore', axis_en: 'Colour', name: 'Blu', name_en: 'Blue' },
        ],
    };
    const groups = groupCartLines([direct, line('', 2, '800')]);
    assert.equal(groups.length, 2);
    assert.equal(variantDescription(groups[0].first, 'it'), 'Taglia L · Colore Blu');
    assert.equal(variantDescription(groups[0].first, 'en'), 'Size L · Colour Blue');
});

test('One 50-piece print run and two separate runs preserve their own charges', () => {
    const printed = (id, quantity, goods, fee) => ({
        ...line(id, quantity, String(goods + fee)),
        code: quantity === 30 ? 'MAGLIA-L' : 'MAGLIA-M',
        product_code: 'MAGLIA',
        prints: [{ technique: 'Serigrafia 1 colore', position: 'Fronte', format: 'A4', gross: String(fee) }],
    });
    const combined = groupCartLines([printed('both', 30, 30000, 4800), printed('both', 20, 24000, 3200)]);
    const separate = groupCartLines([printed('blue', 30, 30000, 6200), printed('black', 20, 24000, 4700)]);
    const summary = ({ quantity, gross, unit, personalized }) => [quantity, gross, unit, personalized];
    assert.deepEqual(combined.map(summary), [[50, '62000', '1240', true]]);
    assert.deepEqual(separate.map(summary), [
        [30, '36200', '1207', true],
        [20, '28700', '1435', true],
    ]);
    assert.equal(
        separate.reduce((sum, group) => sum + BigInt(group.gross), 0n),
        64900n,
    );
});
