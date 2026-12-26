import test from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { join, relative } from 'node:path';
import { iconPaths } from '../resources/js/components/icons.ts';

const root = new URL('../resources/js/', import.meta.url).pathname;
const pagesDir = join(root, 'pages/Admin');

// Standalone pages do not mount AdminLayout.
const outsideAdminLayout = [
    'Login',
    'Support',
    'ForgotPassword',
    'ResetPassword',
    'AssistedReset',
    'Setup',
    'ShopGuide',
];
const moduleViews = ['Catalog/Customizations', 'Catalog/ProductCustomizations'];
// Partials rendered inside another admin page.
const partials = ['Taxes/TaxNav', 'Taxes/Zones', 'Taxes/Coverage'];
// Full-height consoles carry their title in their own toolbar.
const consoles = ['Plans', 'Shops'];

function vueFiles(dir) {
    return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
        const path = join(dir, entry.name);
        if (entry.isDirectory()) return vueFiles(path);
        return entry.name.endsWith('.vue') ? [path] : [];
    });
}

const pages = vueFiles(pagesDir).map((path) => ({
    path,
    name: relative(pagesDir, path).replace(/\.vue$/, ''),
    source: readFileSync(path, 'utf8'),
}));
const adminPages = pages.filter(({ name }) => ![...outsideAdminLayout, ...moduleViews, ...partials].includes(name));
const adminSources = [
    ...pages.filter(({ name }) => !outsideAdminLayout.includes(name)),
    ...['components/admin', 'components/media']
        .flatMap((dir) => vueFiles(join(root, dir)))
        .map((path) => ({
            path,
            name: relative(root, path),
            source: readFileSync(path, 'utf8'),
        })),
];

function offenders(list, check) {
    return list.filter(check).map(({ name }) => name);
}

test('Sidebar links, groups and actions use distinct icons across all optional modules', () => {
    const layout = readFileSync(join(root, 'layouts/AdminLayout.vue'), 'utf8');
    const menu = layout.slice(layout.indexOf('const items ='), layout.indexOf('function showLink'));
    const names = [...menu.matchAll(/\bicon: '([^']+)'/g)].map(([, name]) => name);
    assert.ok(names.length > 0);
    assert.equal(names.length, menu.match(/\blabel:/g).length);

    const sidebar = layout.slice(layout.indexOf('<aside'), layout.indexOf('</aside>'));
    const actions = sidebar.slice(sidebar.indexOf('class="mt-auto'));
    for (const [, icon, link] of actions.matchAll(/<Icon name="([^"]+)"|icon: '([^']+)'/g)) {
        names.push(icon ?? link);
    }

    const used = new Map();
    for (const name of names) {
        const path = iconPaths[name];
        assert.ok(path, `Missing sidebar icon: ${name}`);
        assert.ok(!used.has(path), `Sidebar icons ${used.get(path)} and ${name} share the same drawing`);
        used.set(path, name);
    }
});

test('Standalone admin routes match the Inertia layout configuration', () => {
    const source = readFileSync(join(root, 'app.ts'), 'utf8');
    const standalone = source.match(/const standalonePages = \[([^\]]*)\]/)?.[1] ?? '';
    const names = [...standalone.matchAll(/['"]Admin\/([^'"]+)['"]/g)].map((match) => match[1]);
    assert.deepEqual(new Set(names), new Set(outsideAdminLayout));
});

test('Every admin page starts from PageHeader', () => {
    assert.deepEqual(
        offenders(adminPages, ({ name, source }) =>
            consoles.includes(name) ? !source.includes('<h1') : !source.includes('<PageHeader'),
        ),
        [],
    );
});

test('Admin pages leave the top bar to the breadcrumb', () => {
    assert.deepEqual(
        offenders(adminPages, ({ source }) => /setLayoutProps\(\{\s*title|layout:\s*(\{\s*title|\()/.test(source)),
        [],
    );
});

test('Admin messages go through Alert instead of hand-coloured boxes', () => {
    const handMade =
        /<(p|div|ul)\b[^>]*\brole="(alert|status)"[^>]*\bclass="[^"]*\b(bg-(emerald|red|amber)-50|text-red-[0-9]+|text-corallo-[0-9]+)/;
    const allowed = new Set([
        // Inline hint inside the markup field; the save bar error must stay focusable text.
        'Catalog/Central',
        'Catalog/ProductForm',
    ]);
    assert.deepEqual(
        offenders(adminSources, ({ name, source }) => !allowed.has(name) && handMade.test(source)),
        [],
    );
});

test('Admin pages use the admin accent, not the storefront brand colour', () => {
    assert.deepEqual(
        offenders(adminSources, ({ source }) => /\b(text|bg|border|ring|outline|accent)-brand-\d+/.test(source)),
        [],
    );
});

test('Admin buttons keep cielo and sabbia for badges, not actions', () => {
    const accentButton = /<Button\b[^>]*\bvariant="[^"]*\b(cielo|sabbia)\b/;
    assert.deepEqual(
        offenders(
            adminSources.filter(({ name }) => name !== 'Components'),
            ({ source }) => accentButton.test(source),
        ),
        [],
    );
});

test('Create actions are buttons, not text links', () => {
    const textLink = /<Link\b[^>]*hover:underline[^>]*>\s*(\{\{\s*t\(')?(Nuovo|Nuova)\b/;
    assert.deepEqual(
        offenders(adminSources, ({ source }) => textLink.test(source)),
        [],
    );
});
