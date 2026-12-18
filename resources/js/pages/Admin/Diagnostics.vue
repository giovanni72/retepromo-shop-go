<script setup lang="ts">
import { Head, router } from '@inertiajs/vue3';
import Alert from '../../components/Alert.vue';
import PageHeader from '../../components/PageHeader.vue';
import { computed, ref } from 'vue';

import Badge from '../../components/Badge.vue';
import Button from '../../components/Button.vue';
import Card from '../../components/Card.vue';
import { useRegionalDate } from '../../composables/regionalDate';

type Check = { label: string; status: 'ok' | 'attention' | 'error'; message: string };

const props = defineProps<{ report: { infrastructure: Check[]; commerce: Check[]; checked_at: string } }>();

const refreshing = ref(false);
const refreshFailed = ref(false);
const regionalDate = useRegionalDate();
const sections = computed(() => [
    { title: 'Infrastruttura', checks: props.report.infrastructure },
    { title: 'Configurazione di vendita', checks: props.report.commerce },
]);
const outcomes = {
    ok: { text: 'OK', variant: 'cielo' },
    attention: { text: 'Da verificare', variant: 'sabbia' },
    error: { text: 'Errore', variant: 'secondary' },
} as const;

function refresh() {
    if (refreshing.value) return;
    refreshing.value = true;
    refreshFailed.value = false;
    const showFailure = () => {
        refreshFailed.value = true;
        return false;
    };
    router.reload({
        only: ['report', 'storeRegional'],
        onNetworkError: showFailure,
        onHttpException: showFailure,
        onFinish: () => (refreshing.value = false),
    });
}
</script>

<template>
    <Head title="Diagnostica" />

    <div class="grid gap-4" :aria-busy="refreshing">
        <PageHeader title="Diagnostica">
            <template #description>
                Stato del database, dell’archivio immagini e delle impostazioni di vendita.
                <span role="status" class="block">
                    Ultima verifica
                    <time :datetime="report.checked_at">{{ regionalDate(report.checked_at) }}</time>
                </span>
            </template>
            <template #actions>
                <Button variant="secondary" icon="refresh" :disabled="refreshing" @click="refresh">
                    {{ refreshing ? 'Verifica in corso…' : 'Ripeti controlli' }}
                </Button>
            </template>
        </PageHeader>

        <Alert v-if="refreshFailed" tone="error">
            Verifica non riuscita. Sono visibili i risultati dell’ultima verifica completata.
        </Alert>

        <Card v-for="section in sections" :key="section.title" :title="section.title" icon="check">
            <p v-if="!section.checks.length" class="text-sm text-zinc-600">
                Ripeti i controlli dopo aver ripristinato database e schema.
            </p>
            <dl v-else class="divide-y divide-zinc-100">
                <div
                    v-for="check in section.checks"
                    :key="check.label"
                    class="grid grid-cols-[minmax(0,1fr)_auto] items-baseline gap-x-4 gap-y-1 py-3 first:pt-0 last:pb-0 sm:grid-cols-[minmax(10rem,1fr)_minmax(0,3fr)_auto]"
                >
                    <dt class="text-sm font-semibold text-zinc-900">{{ check.label }}</dt>
                    <dd class="col-span-2 row-start-2 text-sm text-zinc-600 sm:col-span-1 sm:row-start-auto">
                        {{ check.message }}
                    </dd>
                    <dd class="col-start-2 row-start-1 sm:col-start-3">
                        <Badge :variant="outcomes[check.status].variant" dot>{{ outcomes[check.status].text }}</Badge>
                    </dd>
                </div>
            </dl>
            <p
                v-if="section.title === 'Configurazione di vendita' && section.checks.length"
                class="text-xs text-zinc-500"
            >
                Il checkout verifica soglie, costi e limiti dei provider sul singolo carrello.
            </p>
        </Card>
    </div>
</template>
