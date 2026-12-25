import { interfaceText as t } from '../../composables/interfaceText.ts';
import type { IconName } from '../icons';

type ModuleInfo = {
    description: string;
    href: string;
    action: string;
    icon: IconName;
    tone: string;
};

const modules: Record<string, ModuleInfo> = {
    'payment-paypal': {
        get description() {
            return t(
                'Incassi tramite PayPal, verifica dei pagamenti e rimborsi totali.',
                'PayPal payments, payment checks and full refunds.',
            );
        },
        href: '/admin/settings/payments',
        get action() {
            return t('Pagamenti', 'Payments');
        },
        icon: 'card',
        tone: 'from-sky-50 to-sky-100 text-sky-800 ring-sky-600/15',
    },
    stripe: {
        get description() {
            return t(
                'Pagamenti con carta, verifica degli incassi e rimborsi.',
                'Card payments, payment checks and refunds.',
            );
        },
        href: '/admin/settings/payments',
        get action() {
            return t('Pagamenti', 'Payments');
        },
        icon: 'card',
        tone: 'from-indigo-50 to-indigo-100 text-indigo-700 ring-indigo-600/15',
    },
    'product-configurator': {
        get description() {
            return t(
                'Preventivi per prodotti con varianti, codici stampa e listini.',
                'Quotes for products with variants, print codes and price lists.',
            );
        },
        href: '',
        action: '',
        icon: 'sliders',
        tone: 'from-mare-500/5 to-mare-500/15 text-mare-800 ring-mare-600/15',
    },
    'ai-assistant': {
        get description() {
            return t(
                'Modello AI locale configurato dal centrale per ogni negozio.',
                'Local AI model configured centrally for each store.',
            );
        },
        href: '/admin/shops',
        get action() {
            return t('Negozi', 'Stores');
        },
        icon: 'sliders',
        tone: 'from-mare-500/5 to-mare-500/15 text-mare-800 ring-mare-600/15',
    },
    'central-catalog': {
        get description() {
            return t(
                'Importazione e sincronizzazione per i negozi abilitati, anche senza configuratore.',
                'Import and synchronization for enabled stores, even without the configurator.',
            );
        },
        href: '',
        action: '',
        icon: 'box',
        tone: 'from-mare-500/5 to-mare-500/15 text-mare-800 ring-mare-600/15',
    },
    suppliers: {
        get description() {
            return t(
                'Cataloghi, listini e disponibilità dei fornitori del centrale.',
                'Supplier catalogues, price lists and stock for the central catalogue.',
            );
        },
        href: '/admin/suppliers',
        get action() {
            return t('Gestione fornitori', 'Manage suppliers');
        },
        icon: 'box',
        tone: 'from-teal-50 to-teal-100 text-teal-800 ring-teal-600/15',
    },
    'koala-import': {
        get description() {
            return t(
                'Prodotti, categorie, marchi e immagini dalla sorgente Koala.',
                'Products, categories, brands and images from the Koala source.',
            );
        },
        href: '/admin/settings/koala',
        get action() {
            return t('Impostazioni sorgente', 'Source settings');
        },
        icon: 'box',
        tone: 'from-amber-50 to-amber-100 text-amber-800 ring-amber-600/15',
    },
};

export function describeModule(id: string, labels: Record<string, string>) {
    const info: ModuleInfo =
        modules[id] ??
        (id.startsWith('payment-')
            ? {
                  get description() {
                      return t('Modulo di pagamento online.', 'Online payment module.');
                  },
                  href: '/admin/settings/payments',
                  get action() {
                      return t('Pagamenti', 'Payments');
                  },
                  icon: 'card',
                  tone: 'from-zinc-50 to-zinc-100 text-zinc-700 ring-zinc-600/15',
              }
            : {
                  get description() {
                      return t('Modulo opzionale.', 'Optional module.');
                  },
                  href: '',
                  action: '',
                  icon: 'box',
                  tone: 'bg-zinc-50 text-zinc-700',
              });
    return { ...info, name: labels[id] ?? id };
}
