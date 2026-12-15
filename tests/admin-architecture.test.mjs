import test from 'node:test';
import assert from 'node:assert/strict';
import { ref, createSSRApp, h } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { describeModule } from '../resources/js/components/admin/moduleInfo.ts';
import { folderRows, useMediaFolders } from '../resources/js/composables/mediaFolders.ts';
import { useOrderForms } from '../resources/js/composables/orderForms.ts';
import { sectionHasErrors } from '../resources/js/composables/productTabs.ts';
import { useConfiguratorSteps } from '../modules/product-configurator/ui/useConfiguratorSteps.ts';

test('A new module uses the server label without inheriting a payment action', () => {
    const info = describeModule('sample', { sample: 'Prova' });
    assert.equal(info.name, 'Prova');
    assert.equal(info.href, '');
    assert.equal(describeModule('payment-extra', {}).href, '/admin/catalog/checkout-methods');
});
test('Media navigation excludes descendants when moving folders', () => {
    const folders = ref([
        { id: 1, parent_id: null },
        { id: 2, parent_id: 1 },
        { id: 3, parent_id: 2 },
    ]);
    const current = ref(2);
    const tree = useMediaFolders(folders, current, (f) => String(f.id));
    assert.deepEqual(
        tree.parentOptions.value.map((o) => o.value),
        ['1'],
    );
    current.value = 3;
    assert.deepEqual(
        tree.crumbs.value.map((f) => f.id),
        [1, 2, 3],
    );
    folders.value[0].parent_id = 3;
    assert.equal(tree.crumbs.value.length, 3);
});
test('Folder search reveals nested matches and preserves collapsed branches', () => {
    const folders = [
        { id: 3, parent_id: 2, name: 'Atlantis' },
        { id: 1, parent_id: null, name: 'Library' },
        { id: 2, parent_id: 1, name: 'Koala' },
        { id: 4, parent_id: 1, name: 'Banners' },
    ];
    const expanded = new Set([1]);
    const rows = (search) => folderRows(folders, expanded, search, (folder) => folder.name);
    assert.deepEqual(
        rows(' ATLan ').map((row) => [row.id, row.depth]),
        [
            [1, 0],
            [2, 1],
            [3, 2],
        ],
    );
    assert.deepEqual(rows('missing'), []);
    assert.deepEqual(
        rows('').map((row) => row.id),
        [1, 2, 4],
    );
    expanded.add(2);
    assert.deepEqual(
        rows('').map((row) => row.id),
        [1, 2, 3, 4],
    );
});
test('Validation errors stay on the correct form and product tab', () => {
    const form = useOrderForms({
        order: { id: 5 },
        orderForms: { failed: 'payment', stale: true, input: { reason: 'x' }, errors: { reason: 'y' } },
    });
    assert.equal(form.blocked('payment'), true);
    assert.equal(form.oldInput('note', 'reason'), undefined);
    assert.deepEqual(form.errors('note', {}), {});
    assert.equal(sectionHasErrors(['gallery'], { 'gallery.0.key': 'x' }), true);
    assert.equal(sectionHasErrors(['gallery'], { gallery_other: 'x' }), false);
});
test('Print steps respect readiness and the initial quantity-only mode', async () => {
    let nav;
    let ready = false;
    const min = ref(10);
    await renderToString(
        createSSRApp({
            setup() {
                nav = useConfiguratorSteps(
                    () => min.value,
                    () => ready,
                );
                return () => h('div');
            },
        }),
    );
    nav.choose('print');
    nav.advance();
    assert.equal(nav.step.value, 'quantity');
    ready = true;
    nav.advance();
    assert.equal(nav.step.value, 'print');
    nav.back();
    assert.equal(nav.step.value, 'quantity');
    min.value = null;
    nav.mode.value = nav.initialMode();
    assert.deepEqual(nav.steps.value, ['quantity']);
});
