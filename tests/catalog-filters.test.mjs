import assert from 'node:assert/strict';
import test from 'node:test';
import { router } from '@inertiajs/vue3';
import { effectScope, reactive, nextTick } from 'vue';
import { useCatalogFilters } from '../resources/js/composables/catalogFilters.ts';

function setup(t, scope = 'category') {
    t.mock.timers.enable({ apis: ['setTimeout'] });
    const visits = [];
    t.mock.method(router, 'get', (url, data, options) => {
        const cancel = t.mock.fn(options.onFinish);
        options.onCancelToken({ cancel });
        visits.push({ url, options, cancel });
    });
    const props = reactive({
        scope,
        basePath: { category: '/catalog/borse', brand: '/brands/logo', search: '/search/penna' }[scope],
        products: { per_page: 42 },
        filters: {
            category: scope === 'category' ? 'borse' : '',
            brand: scope === 'brand' ? 'logo' : '',
            q: scope === 'search' ? 'penna' : '',
            view: 'list',
            available: false,
            color: '',
        },
    });
    const lifecycle = effectScope();
    t.after(() => lifecycle.stop());
    const sidebar = lifecycle.run(() => useCatalogFilters(props, (url) => '/en' + url));
    function type(q) {
        sidebar.filters.value.q = q;
        sidebar.search();
    }
    return { ...sidebar, props, type, visits, lifecycle };
}

test('Only the last term triggers a request after three characters and 350 ms', (t) => {
    const { type, visits, lifecycle } = setup(t);
    type('  ab ');
    t.mock.timers.tick(500);
    type('abc');
    t.mock.timers.tick(300);
    type('abcd');
    t.mock.timers.tick(349);
    assert.equal(visits.length, 0);
    t.mock.timers.tick(1);
    assert.equal(visits[0].url, '/en/catalog/borse?q=abcd&view=list&per_page=42');
    type('abcde');
    assert.equal(visits[0].cancel.mock.callCount(), 1);
    lifecycle.stop();
    t.mock.timers.tick(500);
    assert.equal(visits.length, 1);
});

test('Immediate selections combine pending filters and cancel the debounce', (t) => {
    const { type, visits, filters, apply, selectColor } = setup(t, 'brand');
    type('blu');
    filters.value.category = 'borse';
    apply();
    assert.equal(visits.length, 1);
    filters.value.available = true;
    selectColor('blue');
    t.mock.timers.tick(500);
    assert.equal(visits.length, 2);
    assert.equal(visits[1].url, '/en/brands/logo?q=blu&category=borse&available=true&color=blue&view=list&per_page=42');
    assert.ok(visits[1].options.preserveState && visits[1].options.preserveScroll);
});

test('Short drafts survive another filter, Enter submits and clearing removes the search path', async (t) => {
    const { type, visits, props, filters, apply } = setup(t, 'search');
    type('XL');
    t.mock.timers.tick(500);
    assert.equal(visits.length, 0);
    filters.value.available = true;
    apply();
    assert.equal(visits[0].url, '/en/search/penna?available=true&view=list&per_page=42');
    props.filters = { ...props.filters, available: true };
    await nextTick();
    visits[0].options.onFinish();
    assert.equal(filters.value.q, 'XL');
    apply(true);
    assert.equal(visits[1].url, '/en/search/XL?available=true&view=list&per_page=42');
    type('caffè / tè');
    t.mock.timers.tick(350);
    assert.match(visits[2].url, /caff%C3%A8%20%2F%20t%C3%A8/);
    type('');
    assert.equal(visits[3].url, '/en/products?available=true&view=list&per_page=42');
});

test('View and page size carry the pending search without sending an extra visit', (t) => {
    const { type, listingUrl, listingQuery, pageSizeAction, clearTimer, visits } = setup(t, 'search');
    type('borsa blu');
    assert.equal(listingUrl({ view: 'grid' }), '/en/search/borsa%20blu?view=grid&per_page=42');
    assert.equal(pageSizeAction.value, '/en/search/borsa%20blu');
    assert.equal(listingQuery().toString(), 'view=list');
    clearTimer();
    t.mock.timers.tick(500);
    assert.equal(visits.length, 0);
});

test('A selection keeps a short code submitted before the response arrives', (t) => {
    const { type, apply, selectColor, visits } = setup(t, 'search');
    type('XL');
    apply(true);
    selectColor('red');
    assert.equal(visits[1].url, '/en/search/XL?color=red&view=list&per_page=42');
    assert.equal(visits[0].cancel.mock.callCount(), 1);
});

test('Header words and size survive paging and independent filter changes', (t) => {
    const { filters, listingUrl, listingQuery } = setup(t, 'search');
    Object.assign(filters.value, { size: 'XL', words: true });
    assert.equal(listingUrl({ color: 'blue' }), '/en/search/penna?words=true&size=XL&color=blue&view=list&per_page=42');
    assert.equal(listingUrl({ size: '' }), '/en/search/penna?words=true&view=list&per_page=42');
    filters.value.q = 'codice';
    assert.equal(listingQuery().has('words'), false);
});
