import test from 'node:test';
import assert from 'node:assert/strict';
import { createSSRApp, h, ref } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { translator } from '../resources/js/composables/translator.ts';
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
