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
        description: 'Incassi tramite PayPal, verifica dei pagamenti e rimborsi totali.',
        href: '/admin/settings/payments',
        action: 'Pagamenti',
        icon: 'card',
        tone: 'from-sky-50 to-sky-100 text-sky-800 ring-sky-600/15',
    },
    stripe: {
        description: 'Pagamenti con carta, verifica degli incassi e rimborsi.',
        href: '/admin/settings/payments',
        action: 'Pagamenti',
        icon: 'card',
        tone: 'from-indigo-50 to-indigo-100 text-indigo-700 ring-indigo-600/15',
    },
    'product-configurator': {
        description: 'Preventivi per prodotti con varianti, codici stampa e listini.',
        href: '',
        action: '',
        icon: 'sliders',
        tone: 'from-mare-500/5 to-mare-500/15 text-mare-800 ring-mare-600/15',
    },
    'central-catalog': {
        description: 'Importazione e sincronizzazione per i negozi abilitati, anche senza configuratore.',
        href: '',
        action: '',
        icon: 'box',
        tone: 'from-mare-500/5 to-mare-500/15 text-mare-800 ring-mare-600/15',
    },
    'koala-import': {
        description: 'Prodotti, categorie, marchi e immagini dalla sorgente Koala.',
        href: '/admin/settings/koala',
        action: 'Impostazioni sorgente',
        icon: 'box',
        tone: 'from-amber-50 to-amber-100 text-amber-800 ring-amber-600/15',
    },
};

export function describeModule(id: string, labels: Record<string, string>) {
    const info: ModuleInfo =
        modules[id] ??
        (id.startsWith('payment-')
            ? {
                  description: 'Modulo di pagamento online.',
                  href: '/admin/settings/payments',
                  action: 'Pagamenti',
                  icon: 'card',
                  tone: 'from-zinc-50 to-zinc-100 text-zinc-700 ring-zinc-600/15',
              }
            : {
                  description: 'Modulo opzionale.',
                  href: '',
                  action: '',
                  icon: 'box',
                  tone: 'bg-zinc-50 text-zinc-700',
              });
    return { ...info, name: labels[id] ?? id };
}
