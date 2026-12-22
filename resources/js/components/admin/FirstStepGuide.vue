<script setup lang="ts">
import { useGuideLanguage } from '../../composables/guideLanguage';
const guideText = useGuideLanguage();
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { Link, router, usePage } from '@inertiajs/vue3';
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import { setupSteps, type SetupProgress, type SetupState } from '../../composables/firstSteps';
import { jsonRequest } from '../../types/requests';
import Alert from '../Alert.vue';
import Button from '../Button.vue';
import ButtonLink from '../ButtonLink.vue';

const tr = useInterfaceLanguage(messagesIT);
const page = usePage();
const storageKey = 'shop:first-step';
const active = ref('');
const snapshot = ref<{ state: SetupState; progress: SetupProgress }>();
const busy = ref(false);
const failed = ref(false);
let request: AbortController | undefined;
let timer: number | undefined;
let deadline = 0;
const timedOut = ref(false);
function stopRefresh() {
    window.clearTimeout(timer);
    request?.abort();
}
const steps = computed(() =>
    snapshot.value
        ? setupSteps(snapshot.value.progress, snapshot.value.state, page.props.centralCatalogEnabled, guideText)
        : [],
);
const current = computed(() => steps.value.find((step) => step.key === active.value));
const next = computed(() => steps.value.find((step) => !step.done));
const instructions: Record<string, string> = {
    identity: 'In Generale inserisci il nome del negozio, la ragione sociale e l’email di contatto, poi salva.',
    logo: 'In Generale, alla voce Marchio, scegli il logo del negozio e salva. Puoi anche aggiungerlo più avanti.',
    taxes: 'Controlla IVA e prezzi nella scheda Fiscalità. Salva eventuali modifiche prima di confermare la verifica.',
    email: 'Salva il trasporto SMTP, poi in Anteprime accoda un’email di prova. Il Registro invii mostra l’esito.',
    shipping: 'Crea o modifica un metodo di consegna o ritiro. Attivalo per almeno un paese abilitato e salva.',
    payment: 'Attiva e salva un metodo di pagamento per almeno un paese già coperto da una spedizione o dal ritiro.',
    product:
        'Controlla i dati e la classe fiscale in Prezzo e disponibilità. Scegli Organizzazione → Stato → Pubblicato e salva. Le bozze e i prodotti demo iniziali sono esclusi.',
};

function matches(key: string, url: URL) {
    const path = url.pathname;
    switch (key) {
        case 'identity':
        case 'logo':
            return path === '/admin/settings' && (url.searchParams.get('section') ?? 'general') === 'general';
        case 'taxes':
            return path === '/admin/settings' && url.searchParams.get('section') === 'taxes';
        case 'email':
            return path === '/admin/settings/email';
        case 'shipping':
            return /^\/admin\/settings\/shipping(?:\/(?:new|\d+))?$/.test(path);
        case 'payment':
            return /^\/admin\/settings\/payments(?:\/(?:new|\d+))?$/.test(path);
        case 'product':
            return (
                (path === '/admin/catalog/central' && !!page.props.centralCatalogEnabled) ||
                /^\/admin\/catalog\/products(?:\/(?:new|\d+))?$/.test(path)
            );
        default:
            return false;
    }
}

function syncGuide() {
    const url = new URL(page.url, window.location.origin);
    let key = url.searchParams.get('guide');
    // Native form redirects drop the query. Only carry the step within this tab and section.
    try {
        key ??= sessionStorage.getItem(storageKey);
        sessionStorage.removeItem(storageKey);
        if (key && matches(key, url)) sessionStorage.setItem(storageKey, key);
    } catch {
        /* Explicit guide links also work without storage. */
    }
    stopRefresh();
    deadline = 0;
    timedOut.value = false;
    active.value = key && matches(key, url) ? key : '';
    snapshot.value = undefined;
    failed.value = false;
    if (active.value) void refresh();
}

async function refresh(action?: string) {
    stopRefresh();
    request = new AbortController();
    const { signal } = request;
    busy.value = true;
    failed.value = false;
    try {
        if (action) await jsonRequest('/admin/first-steps', 'post', { action }, signal);
        const data = await jsonRequest<NonNullable<typeof snapshot.value>>(
            '/admin/first-steps',
            'get',
            undefined,
            signal,
        );
        if (signal.aborted) return;
        const wasPending = snapshot.value?.progress.emailPending;
        snapshot.value = data;
        if (active.value !== 'email') return;
        if (data.progress.emailPending) {
            deadline ||= Date.now() + 120_000;
            timedOut.value = Date.now() >= deadline;
            if (!timedOut.value) timer = window.setTimeout(() => refresh(), 5000);
        } else if (wasPending && page.props.view === 'log') {
            router.reload({ only: ['log', 'attempts'] });
        }
    } catch {
        if (!signal.aborted) failed.value = true;
    } finally {
        if (!signal.aborted) busy.value = false;
    }
}
onMounted(syncGuide);
watch(() => page.props, syncGuide, { flush: 'post' });
onUnmounted(stopRefresh);
</script>

<template>
    <aside
        v-if="active && (current || failed)"
        :aria-label="tr('Configuration Guide')"
        class="surface-frame grid gap-3 bg-linear-to-r from-mare-500/10 to-white p-4 text-sm sm:p-5"
    >
        <div class="flex flex-wrap items-center justify-between gap-2">
            <h2 class="font-semibold text-zinc-900">{{ tr('First steps ·') }} {{ current?.label }}</h2>
            <Link href="/admin?first_steps=1" class="font-semibold text-mare-800 hover:underline">{{
                tr('Back to Primi steps')
            }}</Link>
        </div>
        <Alert v-if="failed" tone="error">{{ tr("It's impossible to update progress.") }}</Alert>
        <div v-else-if="current?.done" class="flex flex-wrap items-center justify-between gap-3" aria-live="polite">
            <p>
                {{
                    !next
                        ? tr('You have completed all the steps.')
                        : current.action === 'restore-logo'
                          ? tr('Logo postponed.')
                          : tr('Passage completed.')
                }}
            </p>
            <ButtonLink v-if="next?.href" :href="next.href" size="sm" icon="arrow-right"
                >{{ tr('Continue ·') }} {{ next.label }}</ButtonLink
            >
            <ButtonLink v-else href="/admin" size="sm">{{ tr('Go to the dashboard') }}</ButtonLink>
        </div>
        <template v-else>
            <p v-if="active === 'email' && snapshot?.progress.emailPending" role="status" class="text-zinc-700">
                {{
                    timedOut
                        ? tr('Please check the Register send or update the status manually.')
                        : tr('Test emails in progress. Automatic control every 5 seconds for a maximum of 2 minutes.')
                }}
            </p>
            <template v-else-if="active === 'product' && page.component === 'Admin/Catalog/Central'">
                <template v-if="snapshot?.progress.draft && current?.href">
                    <p class="text-zinc-700">{{ current.hint }}</p>
                    <ButtonLink :href="current.href" size="sm" class="justify-self-start">{{
                        tr('Open the draft')
                    }}</ButtonLink>
                </template>
                <template v-else>
                    <p class="text-zinc-700">
                        {{
                            tr(
                                'In New Import, select a product and choose «Import in draft». Check the price, the tax class and the category before posting it.',
                            )
                        }}
                    </p>
                    <Link
                        href="/admin/catalog/products/new?guide=product"
                        class="justify-self-start font-semibold text-mare-800 hover:underline"
                    >
                        {{ tr('Create a product from scratch') }}
                    </Link>
                </template>
            </template>
            <p v-else class="text-zinc-700">{{ instructions[active] }}</p>
            <Button
                v-if="current?.action"
                class="justify-self-start"
                variant="secondary"
                size="sm"
                :disabled="busy"
                @click="refresh(current.action)"
                >{{ current.button }}</Button
            >
            <ButtonLink
                v-if="active === 'payment' && !snapshot?.progress.shipping"
                href="/admin/settings/shipping?guide=shipping"
                class="justify-self-start"
                size="sm"
                >{{ tr('Configure shipments') }}</ButtonLink
            >
        </template>
        <Button
            v-if="failed || (active === 'email' && !current?.done)"
            class="justify-self-start"
            size="sm"
            variant="secondary"
            :disabled="busy"
            @click="refresh()"
            >{{ tr('Refresh status') }}</Button
        >
    </aside>
</template>
