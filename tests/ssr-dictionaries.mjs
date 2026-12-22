import assert from 'node:assert/strict';
import { readFile, readdir } from 'node:fs/promises';

const root = new URL('../resources/translations/', import.meta.url);
const assets = new URL('../bootstrap/ssr/assets/', import.meta.url);
const read = async (file) => JSON.parse(await readFile(new URL(file, root), 'utf8'));
const ui = await readdir(new URL('ui/', root));
const files = await readdir(assets);

for (const locale of ['fr', 'de', 'es']) {
    const source = await read('locales/' + locale + '.json');
    const chunks = files.filter((f) => f.startsWith(locale + '-') && f.endsWith('.js'));
    assert.equal(chunks.length, 2);
    const dictionaries = await Promise.all(chunks.map(async (file) => (await import(new URL(file, assets))).default));
    const shared = dictionaries.find((d) => Object.hasOwn(d, 'Sign in'));
    assert.ok(shared);
    const admin = dictionaries.find((d) => d !== shared);
    for (const key of Object.keys(admin)) assert.ok(!Object.hasOwn(shared, key), key);
    const combined = { ...shared, ...admin };
    for (const file of [
        'common.json',
        'login.json',
        'locales/pairs.json',
        ...ui.filter((f) => f.endsWith('.json') && f !== 'configurator.json').map((f) => 'ui/' + f),
    ]) {
        const dict = file.startsWith('ui/admin') ? combined : shared;
        for (const [k, v] of Object.entries(await read(file))) {
            if (typeof v.en === 'object') continue;
            const key = v.id ?? k;
            assert.ok(source[key], locale + ' ' + key);
            assert.equal(dict[key], source[key], locale + ' ' + key);
        }
    }
    console.log(locale, Object.keys(shared).length, Object.keys(admin).length);
}
