import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
const { chromium } = createRequire(import.meta.url)('playwright');
const [url, id, product, label] = process.argv.slice(2);
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
const page = await browser.newPage();
page.setDefaultTimeout(4500);
const errors = [];
const images = new Set();
page.on('pageerror', (err) => {
    errors.push(err.message);
    console.error(err.message);
});
page.on('response', (res) => {
    if (/^\/module-assets\/product-configurator\/[^/]+\/\d{3}\.(webp|jpg|png)$/.test(new URL(res.url()).pathname))
        images.add(res.url());
    if (res.status() >= 400 && res.url().startsWith(url)) console.log(res.status(), res.url());
});
const go = async (path) => {
    await page.goto(url + path, { waitUntil: 'domcontentloaded' });
};
const button = (name) => page.getByRole('button', { name, exact: true });
const submit = async (name, path) => {
    const request = page.waitForResponse((r) => r.request().method() !== 'GET' && new URL(r.url()).pathname === path);
    await button(name).click();
    const response = await request;
    assert.ok([302, 303].includes(response.status()), path + ' ' + response.status());
    if (path === '/admin/settings') {
        assert.ok(new URLSearchParams(response.request().postData()).get('configurator_version'));
    } else assert.ok(response.request().headers()['x-configurator-version']);
};
if (label) {
    try {
        await go(product);
        await page.getByRole('link', { name: label, exact: true }).waitFor();
        assert.deepEqual(errors, []);
        console.log(label, 'OK');
    } finally {
        await browser.close();
    }
} else
    try {
        const catalog = '/admin/catalog/customizations';
        const checkPricingGuide = async () => {
            await page.getByRole('heading', { name: 'Come si applica il minimo garantito' }).waitFor();
            await page.getByText('Se gli scaglioni sono cambiati', { exact: true }).waitFor();
            await page.getByText(/quante lavorazioni perderanno la disponibilità/).waitFor();
            await page.getByText(/Con un minimo di 12 €.*17 €/).waitFor();
        };
        await go(catalog + '/lists');
        assert.equal(await page.locator('header a[href="' + catalog + '/matrix"]').count(), 0);
        const guide = page.getByRole('heading', { name: 'Come funzionano i listini condivisi' });
        await button('Leggi la guida').waitFor();
        assert.equal(await guide.isVisible(), false);
        await button('Leggi la guida').press('Enter');
        await guide.waitFor();
        await checkPricingGuide();
        await page.getByText('Accorpa selezione', { exact: true }).waitFor();
        await button('Chiudi la guida').click();
        await guide.waitFor({ state: 'hidden' });
        console.log('Print list guide OK');
        await go(catalog);
        await page.locator('#matrix-code').waitFor();
        const directoryGuides = {
            types: 'Come configurare le tecniche di stampa',
            positions: 'Come configurare le posizioni di stampa',
            tiers: 'Come funzionano gli scaglioni di quantità',
        };
        for (const section of [...Object.keys(directoryGuides), 'codes']) {
            const link = page.locator('aside a[href="' + catalog + '/' + section + '"]');
            await link.click();
            await page.waitForURL(url + catalog + '/' + section);
            assert.equal(await link.getAttribute('aria-current'), 'page');
            await button('Aggiungi').waitFor();
            if (section === 'codes') continue;
            const help = button('Leggi la guida');
            const panel = page.getByRole('region', { name: directoryGuides[section] });
            assert.equal(await help.getAttribute('aria-controls'), 'print-' + section + '-guide');
            assert.equal(await help.getAttribute('aria-expanded'), 'false');
            assert.equal(await panel.isVisible(), false);
            await help.press('Enter');
            await panel.waitFor();
            assert.equal(await panel.getByRole('heading', { level: 4, name: /^[123]\. / }).count(), 3);
            if (section === 'tiers') await checkPricingGuide();
            await panel.getByText('Esempio.', { exact: true }).waitFor();
            await button('Chiudi la guida').click();
            await panel.waitFor({ state: 'hidden' });
            console.log(section, 'guide OK');
        }
        const codeGuide = page.getByRole('region', { name: 'Come creare un codice stampa e scegliere le lavorazioni' });
        const codeHelp = button('Leggi la guida');
        assert.equal(await codeHelp.getAttribute('aria-controls'), 'print-code-guide');
        assert.equal(await codeHelp.getAttribute('aria-expanded'), 'false');
        assert.equal(await codeGuide.isVisible(), false);
        const background = await codeHelp.evaluate((el) => getComputedStyle(el).backgroundColor);
        assert.notEqual(background, 'rgba(0, 0, 0, 0)');
        await codeHelp.press('Enter');
        await codeGuide.getByRole('heading', { name: '2. Abbina posizioni e tecniche' }).waitFor();
        await button('Chiudi la guida').click();
        await codeGuide.waitFor({ state: 'hidden' });
        await button('Aggiungi').click();
        await page.locator('#print-code').fill('P4');
        await page.locator('#print-name').fill('Prova modulo');
        await codeHelp.click();
        await codeGuide.waitFor();
        await button('Chiudi la guida').click();
        assert.equal(await page.locator('#print-code').inputValue(), 'P4');
        console.log('Code guide and form OK');
        await submit('Salva', catalog + '/codes');
        await page.waitForURL(/code=\d+/);
        const code = new URL(page.url()).searchParams.get('code');
        await go(catalog + '/matrix?code=' + code);
        const manage = page.getByRole('link', { name: 'Gestisci combinazioni' });
        await manage.waitFor();
        assert.equal(
            await page.locator('button[aria-controls="matrix-guide"] + a').getAttribute('href'),
            catalog + '/codes?edit=' + code,
        );
        assert.equal(await page.locator('header a[href="' + catalog + '/lists"]').count(), 0);
        assert.equal(await button('Aggiungi lavorazione').count(), 0);
        assert.equal(await button('Aggiungi combinazioni').count(), 0);
        await manage.click();
        await page.locator('#print-code').waitFor();
        assert.equal(await page.locator('#print-code').inputValue(), 'P4');
        await button('Annulla').click();
        await page.waitForURL(url + catalog + '/matrix?code=' + code);
        await manage.click();
        const front = page
            .locator('details')
            .filter({ has: page.locator('summary').filter({ hasText: /^\s*Fronte\s/ }) });
        await front.locator('summary').click();
        await front.getByLabel('Serigrafia 1 colore', { exact: true }).check();
        await submit('Salva', catalog + '/codes/' + code);
        await page.waitForURL(url + catalog + '/matrix?code=' + code);
        await button('Apri').click();
        for (const field of await page.locator('input[id^=print-unit-]').all()) await field.fill('1,50');
        const update = page.waitForResponse(
            (r) => r.request().method() === 'PUT' && r.url().includes(catalog + '/combinations/'),
        );
        await button('Salva listino').click();
        assert.ok([302, 303].includes((await update).status()));
        await button('Apri').waitFor();
        await page.locator('#select-type').selectOption('0');
        const matrixGuide = page.getByRole('region', { name: 'Come usare i listini nella Matrice' });
        const readGuide = button('Leggi la guida');
        assert.equal(await readGuide.getAttribute('aria-expanded'), 'false');
        assert.equal(await matrixGuide.isVisible(), false);
        await readGuide.press('Enter');
        await matrixGuide.waitFor();
        await checkPricingGuide();
        for (const name of ['Assegnare un listino', 'Copiare i prezzi', 'Scollegare un listino']) {
            await matrixGuide.getByRole('heading', { name }).waitFor();
        }
        await button('Chiudi la guida').click();
        await matrixGuide.waitFor({ state: 'hidden' });
        assert.equal(await readGuide.getAttribute('aria-expanded'), 'false');
        assert.equal(await page.locator('#select-type').inputValue(), '0');
        console.log('Matrix guide and selection OK');
        await button('Crea e assegna nuovo listino').click();
        await page.locator('#list-code').fill('P4-STD');
        await page.locator('#list-name').fill('Standard');
        await button('Incolla da Excel').click();
        const count = await page.locator('input[id^=print-unit-]').count();
        await page.locator('textarea').fill(Array(count).fill('1,25\t0').join('\n'));
        await button('Applica al modulo').click();
        await button('Variazione %').click();
        await page.locator('input[placeholder="-5"]').fill('20');
        await button('Applica al modulo').click();
        assert.equal(await page.locator('input[id^=print-unit-]').first().inputValue(), '1.50');
        page.once('dialog', (dialog) => dialog.accept());
        await submit('Salva listino', catalog + '/lists');
        await page.getByText('P4-STD', { exact: true }).waitFor();
        await manage.waitFor();
        assert.equal(await button('Aggiungi combinazioni').count(), 0);
        await go(catalog + '/lists');
        await page.getByText('P4-STD', { exact: true }).waitFor();
        await button('Apri').click();
        const lastPrice = page.locator('input[id^=print-unit-]').last();
        await lastPrice.fill('');
        const warning = page.waitForEvent('dialog');
        const clickSave = button('Salva listino').click();
        const dialog = await warning;
        const message = dialog.message();
        await dialog.dismiss();
        await clickSave;
        assert.match(message, /indisponibili per tutte le quantità: 1\b/);
        await button('Chiudi').click();
        await button('Apri').click();
        assert.equal(await lastPrice.inputValue(), '1.50');
        console.log('Code editor, independent prices, shared list and loss warning OK');
        const assignment = '/admin/catalog/products/' + id + '/customizations';
        await go(assignment + '?code=' + code);
        await page.locator('#product-print-minimum').fill('1');
        await submit('Salva personalizzazioni', assignment);
        await page.waitForURL(url + assignment);
        const editor = '/admin/catalog/products/' + id;
        const commerce = editor + '?section=commerce#panel-commerce';
        await go(commerce);
        const technique = page.getByRole('switch', { name: 'Serigrafia 1 colore', exact: true });
        const codeField = page.locator('#product-print-code');
        assert.equal(await codeField.inputValue(), code);
        await codeField.selectOption('0');
        await page.locator('#product-print-minimum').waitFor({ state: 'detached' });
        await codeField.selectOption(code);
        assert.equal(await technique.isChecked(), true);
        await technique.press('Space');
        assert.equal(await technique.isChecked(), false);
        const minimum = page.locator('#product-print-minimum');
        await minimum.fill('2');
        await codeField.selectOption('0');
        await codeField.selectOption(code);
        assert.equal(await technique.isChecked(), false);
        assert.equal(await minimum.inputValue(), '2');
        await minimum.fill('1');
        await page.locator('summary').filter({ hasText: 'Promozione sulla merce' }).click();
        await page.getByRole('switch', { name: 'Attiva promozione' }).press('Space');
        await page.locator('#promotion_mode').selectOption('percent');
        await page.locator('#promotion_value').fill('20');
        await submit('Salva prodotto', editor);
        await button('Salva prodotto').waitFor();
        await go(product);
        await page.getByText('−20%', { exact: true }).first().waitFor();
        await go(commerce);
        await technique.waitFor();
        assert.equal(await page.locator('#promotion_value').inputValue(), '20,00');
        await page.getByRole('switch', { name: 'Attiva promozione' }).press('Space');
        assert.equal(await technique.isChecked(), false);
        await button('Ripristina tutte (1)').click();
        assert.equal(await technique.isChecked(), true);
        await submit('Salva prodotto', editor);
        await button('Salva prodotto').waitFor();
        console.log('Admin list and product assignment OK');
        await go('/admin/settings?section=storefront');
        await page.locator('#artwork-required').selectOption('false');
        await page.locator('#quantity-layout').selectOption('table');
        await submit('Salva impostazioni', '/admin/settings');
        for (const printed of [false, true]) {
            await page.setViewportSize({ width: printed ? 390 : 1440, height: 850 });
            await go(product);
            await page.getByRole('link', { name: /Calcola preventivo/ }).click();
            const wizard = page.locator('#product-quote');
            const supply = wizard.getByRole('button', {
                name: printed ? /Fornitura personalizzata/ : /Fornitura neutra/,
            });
            await supply.waitFor();
            if (printed) {
                const top = async () => wizard.evaluate((el) => el.getBoundingClientRect().top);
                const start = await top();
                await supply.press('Enter');
                await wizard.locator('input[type=number]').first().fill('2');
                await wizard.getByRole('button', { name: 'Ricomincia' }).click();
                await supply.waitFor();
                assert.ok(Math.abs((await top()) - start) < 2, 'restart scroll');
                assert.ok(await supply.evaluate((el) => el.getRootNode().activeElement.contains(el)));
            }
            await supply.press('Enter');
            await wizard.locator('input[type=number]').first().fill('2');
            const next = wizard.getByRole('button', { name: /Avanti/ });
            assert.equal(images.size, 0, 'unexpected image before printing');
            if (printed) {
                await next.click();
                const image = wizard.locator('img[src$="/003.webp"]');
                await image.scrollIntoViewIfNeeded();
                await image.evaluate((img) => img.decode());
                assert.equal(images.size, 1, 'expected only the selected position');
                await wizard.locator('select').first().selectOption({ index: 1 });
                await next.click();
            }
            const cart = wizard.getByRole('button', { name: 'Aggiungi al carrello' });
            await cart.waitFor();
            assert.ok(await wizard.evaluate((el) => el.scrollWidth <= el.clientWidth + 1), 'wizard width');
            const added = page.waitForResponse((r) => r.url().endsWith('/cart/configurations'));
            await cart.click();
            assert.ok([302, 303].includes((await added).status()));
            await page.waitForURL(/\/cart\?/);
            console.log(printed ? 'Printed' : 'Plain', 'cart OK');
        }
        await go('/admin/modules');
        await button('Disabilita').click();
        const confirmation = page.getByRole('dialog', { name: /Disabilita · Configuratore prodotti/ });
        await confirmation.waitFor();
        assert.equal(await page.evaluate(() => document.activeElement.id), 'module-owner-password');
        await page.getByText(/Carrelli attivi coinvolti 1 · Configurazioni 2/).waitFor();
        await confirmation.getByRole('button', { name: 'Annulla' }).click();
        await confirmation.waitFor({ state: 'hidden' });
        console.log('Disable impact OK');
        await go('/admin/settings?section=storefront');
        await page.locator('#artwork-required').selectOption('true');
        let writes = 0;
        page.on('request', (req) => {
            if (req.method() === 'POST' && req.url().endsWith('/admin/settings')) writes++;
        });
        await page.route('**/module-assets/product-configurator/*/current', (route) => route.fulfill({ status: 409 }));
        await button('Salva impostazioni').click();
        await page.getByRole('alert').filter({ hasText: 'Ricarica la pagina' }).waitFor();
        assert.equal(writes, 0);
        console.log('Stale page blocked before write');
        assert.deepEqual(errors, []);
    } catch (err) {
        console.error(page.url());
        console.error((await page.locator('body').ariaSnapshot()).slice(-1200));
        throw err;
    } finally {
        await browser.close();
    }
