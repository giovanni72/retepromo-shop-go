import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
const { chromium } = createRequire(import.meta.url)('playwright');
const origin = process.env.APP_URL;
assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/);
assert.ok(process.env.HOME_EDITOR_PASSWORD);
assert.match(process.env.HOME_EDITOR_SETUP, /^[a-zA-Z0-9_-]{43}$/);
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
try {
    const errors = [];
    const newPage = async () => {
        const context = await browser.newContext({ viewport: { width: 1440, height: 940 } });
        const page = await context.newPage();
        page.setDefaultTimeout(10000);
        page.on('pageerror', (err) => errors.push(err.message));
        page.on('response', (r) => {
            const path = new URL(r.url()).pathname;
            // The optional assistant returns 404 on a standalone installation without AI.
            if (r.status() === 404 && path === '/admin/remo/messages' && r.request().method() === 'GET') return;
            if (r.status() >= 400) errors.push([r.status(), path]);
        });
        return page;
    };
    const page = await newPage();
    page.on('dialog', (dialog) => dialog.accept());
    const button = (name) => page.getByRole('button', { name, exact: true });
    const fits = () => page.waitForFunction(() => document.documentElement.scrollWidth <= window.innerWidth);
    await page.goto(origin + '/admin/setup');
    await page.locator('#token').fill(process.env.HOME_EDITOR_SETUP);
    await page.locator('#name').fill('Editor');
    await page.locator('#email').fill('editor@example.test');
    await page.locator('#password').fill(process.env.HOME_EDITOR_PASSWORD);
    await page.locator('#password_confirmation').fill(process.env.HOME_EDITOR_PASSWORD);
    await page.locator('#store_name').fill('Negozio test');
    await page.locator('input[name=demo]').check();
    await page.locator('form[action="/admin/setup"] button[type=submit]').click();
    await page.waitForURL(origin + '/admin/login');
    await page.locator('#email').fill('editor@example.test');
    await page.locator('#password').fill(process.env.HOME_EDITOR_PASSWORD);
    await page.locator('form[action="/admin/login"] button[type=submit]').click();
    await page.waitForURL(origin + '/admin');
    await page.goto(origin + '/admin/content/home');
    await page.locator('#home-name').waitFor();
    await button('Modelli').click();
    await button('Catalogo professionale').click();
    await page.locator('.home-blocks .store-product-card').first().waitFor();
    await page.locator('.home-blocks a[href^="/catalog/"]').first().waitFor();
    await fits();
    if (process.env.HOME_EDITOR_SCREENSHOT) {
        await page.screenshot({ path: process.env.HOME_EDITOR_SCREENSHOT, animations: 'disabled' });
    }
    await button('Modelli').click();
    await button('Pagina vuota').click();
    await button('Aggiungi').click();
    await button('Testo, immagini e pulsanti').click();
    await page.getByLabel('Titolo', { exact: true }).first().fill('Regali per la tua impresa');
    await page.locator('.home-blocks').getByText('Regali per la tua impresa').waitFor();
    const previewLink = page.getByLabel('Destinazione', { exact: true }).first();
    const partial = page.waitForResponse(
        (r) => r.url().endsWith('/home/preview') && r.request().postData()?.includes('senza-percorso'),
    );
    await previewLink.fill('senza-percorso');
    await page.getByText('Completa il link', { exact: false }).first().waitFor();
    assert.equal((await partial).status(), 200);
    await page.locator('.home-blocks').getByText('Regali per la tua impresa').waitFor();
    assert.equal(await page.locator('.home-blocks a[href="senza-percorso"]').count(), 0);
    await previewLink.fill('');
    await page.locator('.home-blocks').getByText('Regali per la tua impresa').waitFor();
    await button('Duplica').click();
    await page.getByLabel('Titolo', { exact: true }).first().fill('Personalizza con noi');
    await button('Sposta su Personalizza con noi').click();
    await page.locator('.home-blocks h3').first().filter({ hasText: 'Personalizza con noi' }).waitFor();
    await button('Mobile').click();
    await fits();
    await button('Aggiungi').click();
    await button('Prodotti').click();
    await page.locator('#home-source').selectOption('manual');
    await page.getByText('Seleziona prodotti · 0').click();
    await page.getByLabel('Cerca per nome o codice').fill('Atelier');
    await page
        .getByRole('checkbox', { name: /Atelier/i })
        .first()
        .check();
    await page.locator('.home-blocks .store-product-card').waitFor();
    await button('Salva bozza').click();
    await page.getByText('Bozza salvata.', { exact: false }).waitFor();
    const guest = await newPage();
    await guest.goto(origin + '/');
    await guest.locator('h1').first().waitFor({ state: 'attached' });
    assert.equal(await guest.getByText('Personalizza con noi').count(), 0);
    await page.reload();
    await page.locator('.home-blocks').getByText('Personalizza con noi').waitFor();
    await page.setViewportSize({ width: 375, height: 820 });
    await fits();
    const publish = async () => {
        await button('Pubblica').click();
        await button('Conferma').click();
        await page.getByText('Home permanente aggiornata.').waitFor();
    };
    await publish();
    for (const width of [375, 1440]) {
        await guest.setViewportSize({ width, height: 840 });
        await guest.reload();
        await guest.getByText('Regali per la tua impresa').waitFor();
        await guest.locator('.home-blocks .store-product-card').waitFor();
        assert.deepEqual(await guest.locator('.home-blocks .editorial h3').allTextContents(), [
            'Personalizza con noi',
            'Regali per la tua impresa',
        ]);
        assert.ok(await guest.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth));
    }
    await button('Modelli').click();
    await button('Gadget promozionali').click();
    await button('Aggiungi').click();
    await button('Richiedi un preventivo').click();
    await button('Salva bozza').click();
    await page.getByText('Bozza salvata.', { exact: false }).waitFor();
    await button('Nuovi arrivi').click();
    await page.locator('#home-locale').selectOption('en');
    await button('Pubblica').click();
    await button('Conferma').click();
    const invalidLink = page.locator('input[id$="-href"][aria-invalid=true]');
    await invalidLink.waitFor();
    assert.ok(await invalidLink.evaluate((input) => input === document.activeElement));
    assert.equal(await page.locator('#home-locale').inputValue(), 'it');
    const message = 'Sezione 5 · Colonna 1 · IT · Compila il campo Destinazione del pulsante «Richiedi un preventivo».';
    await page.getByText(message, { exact: true }).last().waitFor();
    assert.deepEqual(errors.splice(0), [[422, '/admin/content/home/versions']]);
    await invalidLink.fill('/products/demo-tshirt-atelier');
    await page.getByText(message, { exact: true }).last().waitFor({ state: 'detached' });
    await button('Conferma').click();
    await page.getByText('Home permanente aggiornata.').waitFor();
    await guest.reload();
    await guest.getByRole('link', { name: 'Richiedi un preventivo' }).waitFor();
    await button('Modelli').click();
    await button('Pagina vuota').click();
    await button('Aggiungi').click();
    await button('Richiedi un preventivo').click();
    await page.getByLabel('Destinazione', { exact: true }).first().fill('/products/demo-tshirt-atelier');
    await page.getByText('Aspetto, dispositivi e date').click();
    await button('Mobile').click();
    await page.locator('#home-device').selectOption('desktop');
    await page.getByText('Nessuna sezione visibile', { exact: true }).waitFor();
    await button('Desktop').click();
    await page.locator('.home-blocks').getByText('Richiedi un preventivo').waitFor();
    await publish();
    await guest.reload();
    const quote = guest.locator('.home-blocks a[href="/products/demo-tshirt-atelier"]');
    await quote.waitFor();
    assert.match(await quote.innerText(), /Richiedi un preventivo/);
    await guest.setViewportSize({ width: 640, height: 840 });
    assert.ok(await quote.isVisible());
    await guest.setViewportSize({ width: 639, height: 840 });
    await guest.locator('.home-blocks a[href="/products"]').waitFor();
    assert.equal(await quote.isVisible(), false);
    await guest.setViewportSize({ width: 375, height: 840 });
    await guest.locator('.home-blocks a[href="/products"]').waitFor();
    assert.equal(await quote.isVisible(), false);
    await button('Versioni').click();
    await button('Apri copia').last().click();
    await page.getByText('Composizione caricata', { exact: false }).waitFor();
    await publish();
    await guest.reload();
    await guest.getByText('Personalizza con noi').waitFor();
    await button('Modelli').click();
    await button('Ripristina la home standard').click();
    await button('Conferma').click();
    await page.getByText('Home permanente aggiornata.').waitFor();
    await guest.reload();
    await guest.locator('#home-featured').waitFor();
    assert.equal(await guest.locator('.home-blocks').count(), 0);
    await button('Modelli').click();
    await button('Pagina vuota').click();
    await button('Aggiungi').click();
    await button('Testo, immagini e pulsanti').click();
    await button('Nascondi').click();
    await button('Aggiungi').click();
    await button('Testo, immagini e pulsanti').first().click();
    const chooseImage = async (label, file) => {
        await page
            .getByRole('group', { name: label, exact: true })
            .getByRole('button', { name: 'Scegli dalla libreria' })
            .click();
        const dialog = page.getByRole('dialog');
        await dialog.getByRole('button', { name: 'Tutte le immagini' }).first().click();
        await dialog.getByRole('button', { name: file }).click();
        await button('Usa immagine').click();
    };
    await chooseImage('Immagine mobile facoltativa', 'mug.png');
    await button('Pubblica').click();
    await button('Conferma').click();
    await page.locator('button[aria-invalid=true]').waitFor();
    await chooseImage('Immagine principale', 'notebook.png');
    await button('Conferma').click();
    const invalidAlt = page.locator('input[id$="-alt"][aria-invalid=true]');
    await invalidAlt.waitFor();
    assert.ok(await invalidAlt.evaluate((input) => input === document.activeElement));
    assert.deepEqual(errors.splice(0), [
        [422, '/admin/content/home/versions'],
        [422, '/admin/content/home/versions'],
    ]);
    await invalidAlt.fill('Gadget aziendali');
    await button('Conferma').click();
    await page.getByText('Home permanente aggiornata.').waitFor();
    await guest.reload();
    await guest.getByAltText('Gadget aziendali').waitFor();
    assert.equal(await guest.getByAltText('Gadget aziendali').getAttribute('loading'), 'eager');
    const mobileSet = await guest.locator('.home-blocks picture source').getAttribute('srcset');
    assert.match(mobileSet, /\/catalog-media\/\d+\/(small|thumbnail|card|detail) \d+w/);
    const mobileSource = mobileSet.match(/^\/catalog-media\/\d+\//)[0];
    await guest.waitForFunction((src) => {
        const img = document.querySelector('.home-blocks picture img');
        return img.naturalWidth > 0 && img.currentSrc.includes(src);
    }, mobileSource);
    await guest.setViewportSize({ width: 1440, height: 900 });
    await guest.waitForFunction((src) => {
        const img = document.querySelector('.home-blocks picture img');
        return img.naturalWidth > 0 && !img.currentSrc.includes(src);
    }, mobileSource);
    await button('Modelli').click();
    await button('Pagina vuota').click();
    await button('Aggiungi').click();
    await button('FAQ').click();
    await page.getByLabel('Domanda', { exact: true }).first().fill('Come posso ordinare?');
    await button('Pubblica').click();
    await button('Conferma').click();
    const invalidAnswer = page.locator('textarea[aria-invalid=true]');
    await invalidAnswer.waitFor();
    await page.getByText('Domanda 1 · IT', { exact: false }).first().waitFor();
    assert.ok(await invalidAnswer.evaluate((input) => input === document.activeElement));
    assert.deepEqual(errors.splice(0), [[422, '/admin/content/home/versions']]);
    await invalidAnswer.fill('Apri il catalogo.');
    await button('Salva bozza').click();
    await page.getByText('Bozza salvata.', { exact: false }).waitFor();
    await button('Versioni').click();
    await button('Elimina').first().click();
    await page.getByText('Versione rimossa.').waitFor();
    await page.getByText('Modifiche da salvare').waitFor();
    assert.equal(await page.getByLabel('Risposta', { exact: true }).first().inputValue(), 'Apri il catalogo.');
    await page.clock.install();
    await button('Programma').click();
    const localTime = (minutes) => {
        const date = new Date(Date.now() + minutes * 60000);
        return new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
    };
    const start = localTime(5),
        end = localTime(10);
    await page.getByLabel('Inizio', { exact: true }).fill(start);
    await page.getByLabel('Fine', { exact: true }).fill(end);
    await button('Conferma').click();
    await page.getByText('Campagna programmata.').waitFor();
    const campaign = page.getByText('È attiva una campagna.', { exact: false });
    assert.equal(await campaign.count(), 0);
    await page.clock.fastForward(360000);
    await campaign.waitFor();
    await page.clock.fastForward(300000);
    await campaign.waitFor({ state: 'detached' });
    await page.reload();
    await button('Versioni').click();
    await button('Modifica campagna').click();
    await page.getByText('Confermando sostituirai', { exact: false }).waitFor();
    assert.equal(await page.getByLabel('Inizio', { exact: true }).inputValue(), start);
    assert.equal(await page.getByLabel('Fine', { exact: true }).inputValue(), end);
    await page.locator('#home-name').fill('Campagna corretta');
    await button('Conferma').click();
    await page.getByText('Campagna programmata.').waitFor();
    await button('Versioni').click();
    await page.getByText('Sostituita', { exact: false }).first().waitFor();
    await page.goto(origin + '/admin/settings/translations/home?locale=en');
    await page.getByText('Sezione 1 · Colonna 1 · Nascosta').first().waitFor();
    await page.locator('#title-3').fill('Business gifts');
    await button('Pubblica traduzioni').click();
    await page.waitForURL(/translations\/home\?locale=en&version=\d+/);
    await guest.goto(origin + '/en');
    await guest.locator('.home-blocks').getByText('Business gifts').waitFor();
    await page.goto(origin + '/admin/content/home');
    await page.locator('#home-name').fill('Recuperata da questa scheda');
    const other = await page.context().newPage();
    await other.goto(origin + '/admin/content/home');
    await other.locator('#home-name').fill('Altra scheda');
    await other.getByRole('button', { name: 'Salva bozza', exact: true }).click();
    await other.getByText('Bozza salvata.', { exact: false }).waitFor();
    await other.close();
    await button('Salva bozza').click();
    await button('Salva come bozza personale').waitFor();
    assert.deepEqual(errors.splice(0), [[422, '/admin/content/home/versions']]);
    await page.reload();
    await button('Salva come bozza personale').waitFor();
    assert.equal(await page.locator('#home-name').inputValue(), 'Recuperata da questa scheda');
    await button('Salva come bozza personale').click();
    await page.getByText('Bozza salvata.', { exact: false }).waitFor();
    await page.reload();
    assert.equal(await page.locator('#home-name').inputValue(), 'Recuperata da questa scheda');
    assert.deepEqual(errors, []);
    console.log(
        'Home editor OK. Draft recovery, conflicts, preview, ordering, quote, FAQ, responsive images, translations, publication, history and campaign replacement verified.',
    );
} finally {
    await browser.close();
}
