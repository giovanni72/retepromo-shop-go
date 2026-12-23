<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminCatalog.json';

import Alert from '../../../components/Alert.vue';
import { Head, Link, useForm, usePoll } from '@inertiajs/vue3';
import PageHeader from '../../../components/PageHeader.vue';
import { computed, onMounted, watch } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import {
    itemStates,
    jobStates,
    type ImportItem,
    type ImportJob,
    type ItemState,
    type MediaState,
} from '../../../types/catalog-import';
import type { Page } from '../../../types/catalog';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    resumeBlocked?: boolean;
    job: ImportJob;
    items: Page<ImportItem>;
    totals: Record<ItemState, number>;
    mediaTotals: Record<MediaState, number>;
    itemMedia: Partial<Record<number, { state: MediaState; problem: string }>>;
}>();
const path = '/admin/catalog/products/import/jobs';
const active = computed(() => props.job.state === 'queued' || props.job.state === 'running');
const entryLabel = computed(
    () => ({ products: 'articolo', categories: 'categoria', brands: 'marchio' })[props.job.kind],
);
const mediaLabel = computed(() => (props.job.kind === 'brands' ? tr('Trademark logos') : tr('Images for product')));
const mediaStates: Record<MediaState, string> = {
    pending: tr('In attesa', 'Pending'),
    completed: tr('Completati', 'Completed items'),
    warning: tr('Parziali', 'Partial'),
    failed: tr('Errori', 'Errors'),
};
const pauseMessages: Record<string, string> = {
    product_limit: tr(
        'Limite prodotti raggiunto. Libera un posto o aumenta la quota e riprendi questo lotto. La riga in attesa è stata conservata.',
        'Product limit reached. Free up a place or raise the quota, then resume this batch. The pending row has been kept.',
    ),
    pricing: tr('Le impostazioni fiscali del lotto sono cambiate.', 'The tax settings of the batch have changed.'),
    permission: tr(
        'L’operatore che ha avviato il lotto ha perso l’accesso all’importazione.',
        'The operator who started the batch no longer has access to imports.',
    ),
    source: tr(
        'La sorgente è cambiata. Ripristina la configurazione usata per il lotto.',
        'The source has changed. Restore the configuration used for the batch.',
    ),
    source_read: tr(
        'Il database della sorgente non è raggiungibile. Verifica la connessione e riprendi il lotto.',
        'The source database is unreachable. Check the connection and resume the batch.',
    ),
    source_language: tr(
        'La lingua configurata non è disponibile nella sorgente.',
        'The configured language is not available in the source.',
    ),
    ftp_source: tr(
        'La sorgente immagini è cambiata. Ripristina la configurazione FTPS usata per il lotto.',
        'The image source has changed. Restore the FTPS configuration used for the batch.',
    ),
    ftp_read: tr(
        'Il trasferimento delle immagini è interrotto. Verifica la connessione FTPS e riprendi il lotto.',
        'Image transfer is interrupted. Check the FTPS connection and resume the batch.',
    ),
    target_brand: tr(
        'Il marchio locale del lotto non è più attivo.',
        'The local brand of the batch is no longer active.',
    ),
};
const form = useForm({ generation: props.job.generation, paused: false });
const poll = usePoll(2500, { only: ['job', 'totals', 'mediaTotals', 'itemMedia', 'items'] }, { autoStart: false });
onMounted(() => watch(active, (enabled) => (enabled ? poll.start() : poll.stop()), { immediate: true }));

function changeState(paused: boolean) {
    form.generation = props.job.generation;
    form.paused = paused;
    form.put(`${path}/${props.job.id}`, { preserveScroll: true });
}
</script>

<template>
    <Head :title="tr('Lotto :a', 'Batch :a', { a: job.id })" />
    <PageHeader
        :title="tr('Lotto :a', 'Batch :a', { a: job.id })"
        :back-href="path"
        :back-label="tr('Storico importazioni', 'Import history')"
        :description="job.source_label || job.source"
    >
        <template #badges>
            <Badge :variant="job.state === 'completed' ? 'cielo' : 'sabbia'" dot>{{ jobStates[job.state] }}</Badge>
        </template>
    </PageHeader>
    <Card :title="`${job.source_label || job.source} · Lotto ${job.id}`" icon="list">
        <div class="flex flex-wrap items-center gap-3">
            <Button
                v-if="active"
                :disabled="form.processing"
                type="button"
                size="sm"
                variant="secondary"
                @click="changeState(true)"
            >
                {{ tr('Suspend') }}
            </Button>
            <span v-else-if="resumeBlocked && job.state === 'paused'">{{ tr('Imports Koala disabled') }}</span>
            <Button
                v-else-if="job.state === 'paused'"
                :disabled="form.processing"
                type="button"
                size="sm"
                @click="changeState(false)"
            >
                {{ tr('Resume') }}
            </Button>
        </div>
        <p v-if="pauseMessages[job.pause_reason]" class="text-sm text-zinc-700">
            {{ pauseMessages[job.pause_reason] }}
        </p>
        <p v-else-if="job.state === 'queued' && job.source_pending" class="text-sm text-zinc-700">
            {{ tr('The lot is in the queue for reading the source.') }}
        </p>
        <p v-else-if="active && job.source_pending" class="text-sm text-zinc-700">
            {{ tr('The source is read. The total will be available at the end.') }}
        </p>
        <Alert v-if="form.errors.generation" tone="error">{{ form.errors.generation }}</Alert>
        <dl class="grid grid-cols-2 gap-3 rounded-lg bg-sabbia-100 px-4 py-3 sm:grid-cols-4">
            <div v-for="(label, state) in itemStates" :key="state">
                <dt class="text-sm text-zinc-700">{{ label }}</dt>
                <dd class="text-xl font-semibold tabular-nums text-zinc-900">{{ totals[state] }}</dd>
            </div>
        </dl>
    </Card>
    <Card v-if="job.imports_media" :title="mediaLabel" icon="image">
        <dl class="grid grid-cols-2 gap-3 text-sm sm:grid-cols-4">
            <div v-for="(label, state) in mediaStates" :key="state">
                <dt class="text-zinc-700">{{ label }}</dt>
                <dd class="text-xl font-semibold tabular-nums text-zinc-900">{{ mediaTotals[state] }}</dd>
            </div>
        </dl>
    </Card>
    <Card :title="tr('Esito per :a', 'Outcome by :a', { a: entryLabel })" icon="list">
        <ul class="divide-y divide-zinc-100">
            <li
                v-for="item in items.data"
                :key="item.id"
                class="flex flex-wrap items-start justify-between gap-2 py-3 text-sm"
            >
                <div class="min-w-0">
                    <Link
                        v-if="item.product_id"
                        :href="`/admin/catalog/products/${item.product_id}`"
                        class="font-semibold break-words text-mare-800 hover:underline"
                    >
                        {{ item.name }} · {{ item.model }}
                    </Link>
                    <p v-else class="font-semibold break-words">
                        {{ item.name }}<span v-if="item.model"> · {{ item.model }}</span>
                    </p>
                    <p class="mt-1 text-zinc-600">{{ item.source_id }}</p>
                    <p
                        v-if="item.problem"
                        class="mt-1 break-words"
                        :class="item.state === 'failed' ? 'text-red-700' : 'text-zinc-700'"
                    >
                        {{ item.problem }}
                    </p>
                    <p v-if="itemMedia[item.id]?.problem" class="mt-1 break-words text-zinc-700">
                        {{ itemMedia[item.id]?.problem }}
                    </p>
                </div>
                <Badge :variant="item.state === 'imported' ? 'cielo' : 'sabbia'">
                    {{
                        item.state === 'imported'
                            ? tr('Imported')
                            : item.state === 'skipped'
                              ? tr('Already received')
                              : item.state === 'failed'
                                ? tr('Error')
                                : tr('Pending')
                    }}
                </Badge>
            </li>
        </ul>
        <CatalogPager :page="items" :label="tr('Pages of results')" />
    </Card>
</template>
