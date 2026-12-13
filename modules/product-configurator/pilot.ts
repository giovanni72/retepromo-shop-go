import { createApp, h, ref } from 'vue';
import './pilot.css';

export function mount(
    root: HTMLElement,
    context: {
        surface: 'product' | 'admin';
        locale: string;
        version: string;
        model: string;
        variants: number;
        theme: string;
        action: (name: 'refresh') => void;
    },
) {
    const build = import.meta.env.PILOT_VERSION;
    if (build && build !== context.version) throw Error('Versione interfaccia incoerente');
    const it = context.locale === 'it';
    const admin = context.surface === 'admin';
    const expanded = ref(false);
    const app = createApp({
        setup: () => () =>
            h('section', { class: 'pilot', 'data-theme': context.theme }, [
                h('div', { class: 'row' }, [
                    h(
                        'strong',
                        admin
                            ? it
                                ? 'Configuratore · Anteprima'
                                : 'Configurator · Preview'
                            : it
                              ? 'Anteprima delle varianti'
                              : 'Variant preview',
                    ),
                    h('small', 'v' + context.version),
                ]),
                h(
                    'p',
                    admin
                        ? it
                            ? 'Il pilota mostra le varianti e lascia invariati i prezzi.'
                            : 'The pilot displays variants and leaves prices unchanged.'
                        : context.model +
                              ' · ' +
                              context.variants +
                              (context.variants === 1
                                  ? it
                                      ? ' variante in catalogo'
                                      : ' catalogue variant'
                                  : it
                                    ? ' varianti in catalogo'
                                    : ' catalogue variants'),
                ),
                h(
                    'button',
                    {
                        type: 'button',
                        'aria-expanded': expanded.value,
                        onClick: () => (expanded.value = !expanded.value),
                    },
                    expanded.value ? (it ? 'Chiudi' : 'Close') : it ? 'Dettagli' : 'Details',
                ),
                expanded.value &&
                    h('div', [
                        h(
                            'p',
                            admin
                                ? it
                                    ? 'API 1 · Interfaccia 1 · Schema 1'
                                    : 'API 1 · UI 1 · Schema 1'
                                : it
                                  ? 'Scegli una variante nella scheda per acquistare senza stampa.'
                                  : 'Select a variant on the product page to buy without printing.',
                        ),
                        h(
                            'button',
                            { type: 'button', onClick: () => context.action('refresh') },
                            it ? 'Aggiorna' : 'Refresh',
                        ),
                    ]),
            ]),
    });
    app.mount(root);
    return () => app.unmount();
}
