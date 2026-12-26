import test from 'node:test';
import assert from 'node:assert/strict';
import { router } from '@inertiajs/vue3';
import { useAdminFilters } from '../resources/js/composables/adminFilters.ts';

function setup(t) {
    const visits = [];
    t.mock.method(router, 'get', (url, data, options) => {
        options.onStart();
        visits.push({ url, options });
    });
    const form = useAdminFilters({ action: '/admin/catalog/products', only: ['products', 'filters'] });
    const fields = new FormData();
    fields.append('q', '');
    fields.append('per_page', '20');
    form.remember(fields);
    return { form, fields, visits };
}

test('Editing and reverting filters does not visit the server. Submit sends one partial request', (t) => {
    const { form, fields, visits } = setup(t);
    assert.equal(form.dirty.value, false);
    fields.set('q', 'Polo');
    form.inspect(fields);
    assert.equal(form.dirty.value, true);
    fields.set('q', '  ');
    form.inspect(fields);
    assert.equal(form.dirty.value, false);
    form.apply(fields);
    assert.equal(visits.length, 0);
    fields.set('q', '  A+B & C  ');
    fields.set('stock', '0');
    fields.set('print_code_id', '-1');
    form.apply(fields);
    form.apply(fields);
    assert.equal(visits.length, 1);
    const { url, options } = visits[0];
    assert.equal(url, '/admin/catalog/products?q=A%2BB+%26+C&per_page=20&stock=0&print_code_id=-1');
    assert.deepEqual(options.only, ['products', 'filters']);
    assert.ok(options.preserveScroll && form.processing.value);
    options.onSuccess();
    options.onFinish();
    assert.equal(form.processing.value, false);
    assert.equal(form.dirty.value, false);
    form.apply(fields);
    assert.equal(visits.length, 1);
});

test('Page size uses the applied criteria and leaves unsubmitted edits pending', (t) => {
    const { form, fields, visits } = setup(t);
    fields.set('q', 'Blue');
    form.remember(fields);
    fields.set('q', 'Red');
    fields.set('per_page', '50');
    form.apply(fields, true);
    assert.equal(visits[0].url, '/admin/catalog/products?q=Blue&per_page=50');
    assert.equal(visits[0].options.preserveState, true);
    visits[0].options.onSuccess();
    visits[0].options.onFinish();
    assert.equal(form.dirty.value, true);
    form.apply(fields);
    assert.equal(visits[1].url, '/admin/catalog/products?q=Red&per_page=50');
});

test('Empty selections, multiple statuses and retry after interruption', (t) => {
    const { form, fields, visits } = setup(t);
    fields.append('status', '1');
    fields.append('status', '3');
    form.apply(fields);
    assert.match(visits[0].url, /status=1&status=3$/);
    visits[0].options.onFinish();
    assert.equal(form.dirty.value, true);
    form.apply(fields);
    visits[1].options.onSuccess();
    visits[1].options.onFinish();
    fields.delete('status');
    form.apply(fields);
    assert.equal(visits[2].url, '/admin/catalog/products?per_page=20');
});
