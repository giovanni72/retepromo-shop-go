const form = document.querySelector('#preventivo');
if (form) {
    const euro = new Intl.NumberFormat(document.documentElement.lang, { style: 'currency', currency: 'EUR' });
    const unitPrice = 1131;
    const tiers = [1, 10, 20, 30, 40, 50, 100, 200, 500, 1000];
    const front = {
        'Serigrafia 1 colore': [250, 230, 210, 190, 170, 150, 130, 110, 90, 70],
        'Serigrafia 2 colori': [350, 320, 290, 260, 230, 200, 170, 140, 110, 80],
        'Stampa digitale': [400, 370, 340, 310, 280, 250, 220, 190, 160, 130],
        'DTF quadricromia': [350, 320, 290, 260, 230, 200, 170, 140, 110, 80],
    };
    const rates = {
        cuore: {
            'Serigrafia 1 colore': [150, 140, 130, 120, 110, 100, 90, 80, 70, 60],
            Ricamo: [300, 280, 260, 240, 220, 200, 180, 160, 140, 120],
            'Stampa digitale': [250, 230, 210, 190, 170, 150, 130, 110, 90, 70],
            'DTF quadricromia': [220, 200, 180, 160, 140, 120, 100, 80, 60, 50],
        },
        fronte: front,
        retro: front,
        manica: { 'Serigrafia 2 colori': [150, 130, 110, 90, 70, 50, 40, 30, 25, 20] },
    };
    const lightColors = ['#ffffff', '#f0e1bd', '#9da1a5'];
    const find = (selector) => form.querySelector(selector);
    const all = (selector) => [...form.querySelectorAll(selector)];
    const swatches = all('[data-color]');
    const sizes = all('[data-size]');
    const stocks = sizes.map((input) => Number(input.parentElement.querySelector('small span').textContent));
    const selects = all('[data-position]');
    const next = find('#sim-next');
    const back = find('#sim-back');
    const quantities = new Map(swatches.map((swatch) => [swatch, sizes.map(() => 0)]));
    let color, mode, step;

    const sum = (values) => values.reduce((total, value) => total + value, 0);
    const pieces = () => sum([...quantities.values()].map(sum));
    const lastStep = () => (mode === 'print' ? 3 : 1);

    function element(tag, text) {
        const node = document.createElement(tag);
        node.textContent = text;
        return node;
    }

    function selectedPrints(count) {
        const tier = tiers.findLastIndex((minimum) => count >= minimum);
        return selects
            .filter((select) => mode === 'print' && select.value)
            .map((select) => ({
                name:
                    select.parentElement.firstChild.textContent.trim() + ' · ' + select.selectedOptions[0].textContent,
                cents: count ? count * rates[select.dataset.position][select.value][tier] : 0,
            }));
    }

    function drawGarment() {
        const light = lightColors.includes(color.dataset.color);
        for (const garment of all('[data-garment]')) garment.setAttribute('fill', color.dataset.color);
        for (const ink of all('[data-ink]')) ink.setAttribute('fill', light ? '#184de5' : '#ffffff');
        for (const select of selects) {
            const mark = find(`[data-mark="${select.dataset.position}"]`);
            mark.toggleAttribute('hidden', mode !== 'print' || !select.value);
            mark.dataset.technique = select.value;
        }
    }

    function render() {
        const count = pieces();
        const prints = selectedPrints(count);
        const goods = count * unitPrice;
        const total = goods + sum(prints.map((print) => print.cents));
        const missingPrint = mode === 'print' && !prints.length;
        const complete = count > 0 && !missingPrint;

        for (const [swatch, values] of quantities) {
            const badge = swatch.querySelector('b');
            badge.textContent = sum(values) || '';
            badge.hidden = !sum(values);
            swatch.setAttribute('aria-pressed', swatch === color);
        }
        for (const button of all('[data-mode]')) button.setAttribute('aria-pressed', button.dataset.mode === mode);
        for (const panel of all('[data-panel]')) panel.hidden = Number(panel.dataset.panel) !== step;
        for (const button of all('[data-step]')) {
            const index = Number(button.dataset.step);
            button.disabled = index > step;
            button.parentElement.hidden = index > lastStep();
            if (index === step) button.setAttribute('aria-current', 'step');
            else button.removeAttribute('aria-current');
        }
        drawGarment();

        const rows = [
            [
                `${form.dataset.items ?? 'Articoli'} · ${count} ${count === 1 ? (form.dataset.piece ?? 'pezzo') : (form.dataset.pieces ?? 'pezzi')}`,
                count ? euro.format(goods / 100) : '—',
            ],
            ...prints.map(({ name, cents }) => [name, count ? euro.format(cents / 100) : '—']),
            [form.dataset.unit ?? 'Prezzo al pezzo', complete ? euro.format(total / count / 100) : '—'],
        ];
        find('#lines').replaceChildren(...rows.flatMap(([name, value]) => [element('dt', name), element('dd', value)]));
        find('#artwork').replaceChildren(...prints.map(({ name }) => element('li', name)));
        find('#sum').textContent = complete ? euro.format(total / 100) : '—';
        find('#sim-hint').textContent = !count
            ? (form.dataset.empty ?? 'Inserisci le quantità per vedere il totale.')
            : missingPrint
              ? (form.dataset.missing ?? 'Seleziona la tecnica per almeno una posizione.')
              : (form.dataset.vat ?? 'IVA esclusa.');
        back.disabled = step === 0;
        next.hidden = step === lastStep();
        next.disabled = (step === 1 && !count) || (step === 2 && missingPrint);
    }

    function selectColor(swatch) {
        color = swatch;
        find('#color-name').textContent = swatch.getAttribute('aria-label');
        sizes.forEach((input, index) => {
            input.value = quantities.get(swatch)[index] || '';
            input.parentElement.querySelector('small span').textContent =
                (stocks[index] + swatches.indexOf(swatch) * 37) % 150;
        });
        render();
    }

    function goTo(index) {
        step = index;
        render();
        find(`[data-panel="${index}"] h4`).focus();
    }

    swatches.forEach((swatch) => swatch.addEventListener('click', () => selectColor(swatch)));
    sizes.forEach((input, index) => {
        quantities.get(swatches[0])[index] = Number(input.value);
        input.addEventListener('input', () => {
            quantities.get(color)[index] = Math.min(9999, Math.max(0, Math.floor(Number(input.value))));
            render();
        });
        input.addEventListener('change', () => (input.value = quantities.get(color)[index] || ''));
    });
    selects.forEach((select) => select.addEventListener('change', render));
    all('[data-mode]').forEach((button) =>
        button.addEventListener('click', () => {
            mode = button.dataset.mode;
            goTo(1);
        }),
    );
    all('[data-step]').forEach((button) => button.addEventListener('click', () => goTo(Number(button.dataset.step))));
    back.addEventListener('click', () => goTo(step - 1));
    next.addEventListener('click', () => goTo(step + 1));

    mode = 'print';
    step = 1;
    selectColor(swatches[0]);
}

const stage = document.querySelector('.print-stage');
if (stage) {
    const replay = document.querySelector('.replay');
    function printLogos() {
        stage.classList.remove('printing');
        stage.getBoundingClientRect();
        stage.classList.add('printing');
        replay.hidden = false;
    }
    replay.addEventListener('click', printLogos);
    if ('IntersectionObserver' in window) {
        const observer = new IntersectionObserver(
            ([entry]) => {
                if (entry.intersectionRatio >= 0.3) {
                    observer.disconnect();
                    printLogos();
                }
            },
            { threshold: 0.3 },
        );
        observer.observe(stage);
    } else printLogos();
}
