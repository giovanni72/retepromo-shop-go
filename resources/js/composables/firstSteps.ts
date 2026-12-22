import type { InertiaConfig } from '@inertiajs/core';
export type SetupState = NonNullable<InertiaConfig['sharedPageProps']['firstSteps']>;
export type SetupProgress = {
    identity: boolean;
    logo: boolean;
    email: boolean;
    emailPending: boolean;
    draft: { id: number; name: string } | null;
    shipping: boolean;
    payment: boolean;
    product: boolean;
};
export function setupSteps(
    progress: SetupProgress,
    state: SetupState,
    centralCatalogEnabled = false,
    localize: <T>(value: T) => T = (value) => value,
) {
    const draft = progress.draft;
    const offerImport = centralCatalogEnabled && !progress.product && !draft;
    return localize([
        { key: 'created', label: 'Creazione del negozio', done: true },
        {
            key: 'identity',
            label: 'Dati aziendali e contatti',
            done: progress.identity,
            href: '/admin/settings?section=general&guide=identity',
            hint: 'Nome del negozio, ragione sociale ed email di contatto.',
        },
        {
            key: 'logo',
            label: 'Logo del negozio',
            done: progress.logo || state.logoSkipped,
            href: '/admin/settings?section=general&guide=logo',
            hint: 'Personalizza il marchio o salta questo passaggio.',
            action: progress.logo ? undefined : state.logoSkipped ? 'restore-logo' : 'skip-logo',
            button: state.logoSkipped ? 'Ripristina' : 'Salta',
        },
        {
            key: 'taxes',
            label: 'Impostazioni fiscali',
            done: state.taxesVerified,
            href: '/admin/settings?section=taxes&guide=taxes',
            hint: 'Controlla IVA e prezzi, poi conferma la verifica.',
            action: state.taxesVerified ? 'review-taxes' : 'verify-taxes',
            button: state.taxesVerified ? 'Da rivedere' : 'Ho verificato',
        },
        {
            key: 'email',
            label: 'Email del negozio',
            done: progress.email,
            href: '/admin/settings/email?view=transport&guide=email',
            hint: 'Invia un messaggio di prova con il trasporto SMTP attuale.',
        },
        {
            key: 'shipping',
            label: 'Spedizioni e ritiro',
            done: progress.shipping,
            href: '/admin/settings/shipping?guide=shipping',
            hint: 'Attiva una consegna o il ritiro per un paese abilitato.',
        },
        {
            key: 'payment',
            label: 'Metodi di pagamento',
            done: progress.payment,
            href: '/admin/settings/payments?guide=payment',
            hint: 'Abilita un pagamento per un paese servito.',
        },
        {
            key: 'product',
            label: 'Primo prodotto pubblicato',
            done: progress.product,
            href: progress.product
                ? '/admin/catalog/products?guide=product'
                : draft
                  ? `/admin/catalog/products/${draft.id}?section=organization&guide=product`
                  : offerImport
                    ? '/admin/catalog/central?guide=product'
                    : '/admin/catalog/products/new?guide=product',
            linkLabel: offerImport ? 'Scegli dal catalogo centrale' : draft ? 'Riprendi bozza' : 'Configura',
            hint: draft
                ? 'Riprendi la bozza «:name» e scegli Organizzazione → Stato → Pubblicato.'
                : offerImport
                  ? 'Importa un prodotto dal catalogo centrale, controlla la bozza e pubblicala nel tuo negozio.'
                  : 'Aggiungi un prodotto al di fuori del catalogo demo.',
        },
    ]).map((step) =>
        step.key === 'product' && draft ? { ...step, hint: step.hint?.replace(':name', () => draft.name) } : step,
    );
}
