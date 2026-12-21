const form = document.querySelector('#preventivo');
const euro = new Intl.NumberFormat('it-IT', { style: 'currency', currency: 'EUR' });
function update() {
    const qty = Number(form.querySelector('#qty').value);
    const colors = Number(form.querySelector('#print').value);
    const goods = qty * { 50: 230, 100: 200, 250: 170 }[qty];
    const ink = qty * colors * 45;
    const setup = colors * 2000;
    for (const [key, cents] of Object.entries({ goods, ink, setup, sum: goods + ink + setup })) {
        form.querySelector('#' + key).textContent = euro.format(cents / 100);
    }
}
form.addEventListener('change', update);
window.addEventListener('pageshow', update);
