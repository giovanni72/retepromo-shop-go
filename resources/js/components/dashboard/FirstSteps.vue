<script setup lang="ts">
import { Link, router, usePage } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import { jsonRequest } from '../../types/requests';
import Alert from '../Alert.vue';
import Button from '../Button.vue';
import ButtonLink from '../ButtonLink.vue';
import Icon from '../Icon.vue';

export type SetupProgress = {
    identity: boolean;
    logo: boolean;
    email: boolean;
    shipping: boolean;
    payment: boolean;
    product: boolean;
};
const props = defineProps<{ progress: SetupProgress }>();
const page = usePage();
const state = computed(() => page.props.firstSteps!);
const review = computed(() => new URL(page.url, 'http://localhost').searchParams.get('first_steps') === '1');
const busy = ref(false);
const error = ref('');
const steps = computed(() => [
    { label: 'Creazione del negozio', done: true },
    {
        label: 'Dati aziendali e contatti',
        done: props.progress.identity,
        href: '/admin/settings?section=general',
        hint: 'Nome del negozio, ragione sociale ed email di contatto.',
    },
    {
        label: 'Logo del negozio',
        done: props.progress.logo || state.value.logoSkipped,
        href: '/admin/settings?section=general#marchio',
        hint: 'Personalizza il marchio o salta questo passaggio.',
        action: props.progress.logo ? undefined : state.value.logoSkipped ? 'restore-logo' : 'skip-logo',
        button: state.value.logoSkipped ? 'Ripristina' : 'Salta',
    },
    {
        label: 'Impostazioni fiscali',
        done: state.value.taxesVerified,
        href: '/admin/settings?section=taxes',
        hint: 'Controlla IVA e prezzi, poi conferma qui la verifica.',
        action: state.value.taxesVerified ? 'review-taxes' : 'verify-taxes',
        button: state.value.taxesVerified ? 'Da rivedere' : 'Ho verificato',
    },
    {
        label: 'Email del negozio',
        done: props.progress.email,
        href: '/admin/settings/email?view=transport',
        hint: 'Invia un messaggio di prova con il trasporto SMTP attuale.',
    },
    {
        label: 'Spedizioni e ritiro',
        done: props.progress.shipping,
        href: '/admin/settings/shipping',
        hint: 'Attiva una consegna o il ritiro per un paese abilitato.',
    },
    {
        label: 'Metodi di pagamento',
        done: props.progress.payment,
        href: '/admin/settings/payments',
        hint: 'Abilita un pagamento per un paese servito.',
    },
    {
        label: 'Primo prodotto pubblicato',
        done: props.progress.product,
        href: props.progress.product ? '/admin/catalog/products' : '/admin/catalog/products/new',
        hint: 'Aggiungi un prodotto al di fuori del catalogo demo.',
    },
]);
const done = computed(() => steps.value.filter((s) => s.done).length);
const next = computed(() => steps.value.find((s) => !s.done));
async function update(action: string) {
    if (busy.value) return;
    busy.value = true;
    error.value = '';
    try {
        await jsonRequest('/admin/first-steps', 'post', { action });
        router.visit(action === 'hide' || action === 'show' ? '/admin' : page.url, {
            preserveScroll: true,
            replace: true,
            onFinish: () => {
                busy.value = false;
            },
        });
    } catch {
        error.value = 'Salvataggio non riuscito. Riprova tra poco.';
        busy.value = false;
    }
}
</script>
<template>
    <section
        v-if="review || (!state.hidden && next)"
        aria-labelledby="first-steps-title"
        class="surface-frame overflow-hidden text-sm"
    >
        <div class="grid gap-4 bg-linear-to-r from-mare-500/10 to-white p-5 sm:p-6">
            <div class="flex flex-wrap items-center justify-between gap-3">
                <div>
                    <h2 id="first-steps-title" class="text-lg font-semibold text-zinc-900">Primi passi</h2>
                    <p class="text-zinc-600">
                        {{ next ? 'Completa la configurazione del negozio.' : 'Hai completato tutti i passaggi.' }}
                    </p>
                </div>
                <ButtonLink v-if="next?.href" :href="next.href" icon="arrow-right" size="sm"
                    >Continua la configurazione</ButtonLink
                >
            </div>
            <div class="flex items-center gap-4">
                <div
                    role="progressbar"
                    aria-label="Configurazione negozio"
                    :aria-valuenow="done"
                    :aria-valuemax="steps.length"
                    class="h-2 grow overflow-hidden rounded-full bg-zinc-200"
                >
                    <div
                        class="h-full rounded-full bg-mare-600"
                        :style="{ width: (done / steps.length) * 100 + '%' }"
                    ></div>
                </div>
                <span class="font-semibold whitespace-nowrap text-mare-800 tabular-nums"
                    >{{ done }} di {{ steps.length }} ·
                    {{ ((done / steps.length) * 100).toLocaleString('it-IT') }}%</span
                >
            </div>
        </div>
        <ol class="divide-y divide-zinc-100 px-5 sm:px-6">
            <li v-for="step in steps" :key="step.label" class="flex flex-wrap items-center gap-x-4 gap-y-2 py-3">
                <div class="flex min-w-0 grow items-center gap-3">
                    <span
                        :class="step.done ? 'bg-mare-600 text-white' : 'border border-zinc-300'"
                        class="grid size-5 shrink-0 place-items-center rounded-full"
                        ><Icon v-if="step.done" name="check" size="sm"
                    /></span>
                    <div>
                        <span class="sr-only">{{ step.done ? 'Completato' : 'Da completare' }}</span>
                        <span class="font-medium text-zinc-900">{{ step.label }}</span>
                        <span v-if="step.action === 'restore-logo'" class="ml-2 text-xs text-zinc-500">Saltato</span>
                        <p v-if="!step.done" class="mt-0.5 text-xs text-zinc-600">{{ step.hint }}</p>
                    </div>
                </div>
                <div class="ml-auto flex items-center gap-3">
                    <Button
                        v-if="step.action"
                        size="sm"
                        variant="secondary"
                        :disabled="busy"
                        @click="update(step.action)"
                        >{{ step.button }}</Button
                    >
                    <Link v-if="step.href" :href="step.href" class="font-semibold text-mare-800 hover:underline"
                        >{{ step.done ? 'Modifica' : 'Configura' }}<span class="sr-only"> {{ step.label }}</span></Link
                    >
                </div>
            </li>
        </ol>
        <footer class="flex flex-wrap items-center justify-between gap-2 border-t border-zinc-100 px-5 py-3 sm:px-6">
            <span class="text-xs text-zinc-600">Riapri l’elenco da Impostazioni negozio → Primi passi.</span>
            <Button
                v-if="next"
                size="sm"
                variant="text"
                :disabled="busy"
                @click="update(state.hidden ? 'show' : 'hide')"
                >{{ state.hidden ? 'Mostra nella dashboard' : 'Nascondi suggerimenti' }}</Button
            >
            <ButtonLink v-else href="/admin" size="sm" variant="text">Chiudi</ButtonLink>
            <Alert v-if="error" tone="error">{{ error }}</Alert>
        </footer>
    </section>
</template>
