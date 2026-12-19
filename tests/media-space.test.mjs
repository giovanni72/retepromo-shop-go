import test from 'node:test';
import assert from 'node:assert/strict';
import { mediaSize, spaceSummary } from '../resources/js/components/dashboard/mediaSpace.ts';

test('La dashboard distingue quota libera, prossima al limite, piena e superata', () => {
    const limit = 10000;
    const at = (used) => spaceSummary({ used, limit });
    assert.deepEqual(at(0), { available: limit, percent: 0, state: 'normal' });
    assert.equal(at(8999).state, 'normal');
    assert.deepEqual(at(9000), { available: 1000, percent: 90, state: 'warning' });
    assert.deepEqual(at(9999), { available: 1, percent: 99, state: 'warning' });
    assert.deepEqual(at(limit), { available: 0, percent: 100, state: 'full' });
    assert.deepEqual(at(limit + 1), { available: 0, percent: 100, state: 'over' });
    assert.deepEqual(spaceSummary({ used: limit, limit: 0 }), { available: null, percent: null, state: 'unlimited' });
});

test('Il residuo viene visualizzato anche sotto un MiB', () => {
    assert.equal(mediaSize(0), '0 B');
    assert.equal(mediaSize(1), '1 B');
    assert.equal(mediaSize(1536), '1,5 KiB');
    assert.equal(mediaSize(1024 ** 3), '1 GiB');
});
