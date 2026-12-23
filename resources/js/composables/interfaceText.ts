import { usePage } from '@inertiajs/vue3';
import { translator } from './translator.ts';

const props = () => usePage().props ?? {};
export const interfaceLocale = () => props().adminLocale ?? props().storeLocale ?? 'it';

/** Testo nella lingua corrente per moduli e costanti fuori dai componenti. */
export const interfaceText = translator(
    interfaceLocale,
    undefined,
    () => props().phrases?.[props().adminLocale ? 'admin' : 'shop'],
    () => props().languageFallback,
).text;
