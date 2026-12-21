const form = document.querySelector('#preventivo');
const euro = new Intl.NumberFormat('it-IT', { style: 'currency', currency: 'EUR' });
function update() {
    const qty = Number(form.querySelector('#qty').value);
    const colors = Number(form.querySelector('#print').value);
    const [small, medium, large, print, plate] = JSON.parse(form.dataset.prices);
    const goods = qty * { 50: small, 100: medium, 250: large }[qty];
    const ink = qty * colors * print;
    const setup = colors * plate;
    for (const [key, cents] of Object.entries({ goods, ink, setup, sum: goods + ink + setup })) {
        form.querySelector('#' + key).textContent = euro.format(cents / 100);
    }
}
if (form) {
    form.addEventListener('change', update);
    window.addEventListener('pageshow', update);
}
