<script setup lang="ts">
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import Alert from '../Alert.vue';
import { onMounted, ref } from 'vue';
import Button from '../Button.vue';
import Card from '../Card.vue';
import { jsonRequest } from '../../types/requests';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{ domains: string[]; initialDomain: string }>();
const emit = defineEmits<{ close: [] }>();
const outcomes = {
    created: tr('Database creato', 'Database created'),
    updated: tr('Aggiornato', 'Database updated'),
    current: tr('Già in linea', 'Already up to date'),
    failed: tr('Errore', 'Error'),
    incomplete: tr('Esito non registrato', 'Outcome not recorded'),
};
type Entry = {
    id: number;
    domain: string;
    startedAt: string;
    release: string;
    target: number;
    outcome: keyof typeof outcomes;
    report: null | {
        checkedAt: string;
        applied: number;
        added: number;
        migrations?: string[];
        next?: string;
        failure?: string;
        backup?: string;
    };
};
const domain = ref(props.initialDomain);
const outcome = ref('');
const entries = ref<Entry[]>([]);
const before = ref(0);
const loading = ref(false);
const error = ref(false);
const panel = ref<HTMLElement>();
const date = new Intl.DateTimeFormat(formats.locale.value, {
    dateStyle: 'short',
    timeStyle: 'medium',
    timeZone: formats.zone.value,
});

async function load(older = false) {
    if (loading.value) return;
    loading.value = true;
    error.value = false;
    const params = new URLSearchParams();
    if (domain.value) params.set('domain', domain.value);
    if (outcome.value) params.set('outcome', outcome.value);
    if (older) params.set('before', String(before.value));
    else {
        entries.value = [];
        before.value = 0;
    }
    try {
        const result = await jsonRequest<{ entries: Entry[]; before: number }>(
            `/admin/shops/database-history?${params}`,
        );
        entries.value.push(...result.entries);
        before.value = result.before;
    } catch {
        error.value = true;
    } finally {
        loading.value = false;
    }
}

onMounted(() => {
    panel.value?.focus();
    void load();
});
</script>
<template>
    <Card :title="tr('Historical database updates')" icon="list">
        <template #actions><Button size="sm" variant="text" @click="emit('close')">{{ tr('Close') }}</Button></template>
        <div ref="panel" tabindex="-1" class="grid scroll-mt-32 gap-4 outline-none" :aria-busy="loading">
            <fieldset
                :disabled="loading"
                class="grid min-w-0 items-end gap-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto]"
            >
                <label class="min-w-0"
                    >{{ tr('Store') }}
                    <select v-model="domain" class="form-field mt-1" @change="load()">
                        <option value="">{{ tr('All shops') }}</option>
                        <option v-for="host in domains" :key="host" :value="host">{{ host }}</option>
                    </select>
                </label>
                <label class="min-w-0"
                    >{{ tr('Outcome') }}
                    <select v-model="outcome" class="form-field mt-1" @change="load()">
                        <option value="">{{ tr('All results') }}</option>
                        <option v-for="(label, key) in outcomes" :key="key" :value="key">{{ label }}</option>
                    </select>
                </label>
                <Button variant="secondary" @click="load()">{{ tr('Reload') }}</Button>
            </fieldset>
            <p v-if="!entries.length && !loading && !error" role="status" class="text-zinc-600">
                {{ tr('No event for selected filters.') }}
            </p>
            <article v-for="event in entries" :key="event.id" class="grid min-w-0 gap-1 border-t border-zinc-100 pt-4">
                <div class="flex flex-wrap items-center justify-between gap-2">
                    <strong class="break-all">{{ event.domain }}</strong>
                    <span
                        class="rounded-md px-2 py-1 text-xs font-medium"
                        :class="{
                            'bg-red-50 text-red-800': event.outcome === 'failed',
                            'bg-amber-50 text-amber-900': event.outcome === 'incomplete',
                            'bg-green-50 text-green-800': event.outcome === 'updated' || event.outcome === 'created',
                            'bg-zinc-100 text-zinc-700': event.outcome === 'current',
                        }"
                        >{{ outcomes[event.outcome] }}</span
                    >
                </div>
                <div class="flex flex-wrap gap-x-3 gap-y-1 text-xs text-zinc-600">
                    <time :datetime="event.startedAt">{{ date.format(new Date(event.startedAt)) }}</time>
                    <span>{{ tr('Version') }} {{ event.release }}</span>
                    <span v-if="event.report && event.report.applied"
                        >{{ event.report.applied }}/{{ event.target }} {{ tr('migration') }}
                        <strong v-if="event.report.added">(+{{ event.report.added }})</strong></span
                    >
                </div>
                <p v-if="event.report?.failure" class="text-red-700">{{ event.report.failure }}</p>
                <p v-if="!event.report" class="text-amber-900">
                    {{ tr('The control has started, but the final result is missing. Check the next control.') }}
                </p>
                <p v-if="event.report?.next" class="break-all text-xs">
                    {{ tr('To be applied ·') }} {{ event.report.next }}
                </p>
                <details v-if="event.report?.migrations?.length || event.report?.backup" class="mt-1 text-xs">
                    <summary class="cursor-pointer font-medium text-mare-800">{{ tr('Details update') }}</summary>
                    <ul class="mt-2 grid gap-1 break-all">
                        <li v-for="name in event.report.migrations" :key="name"><code>{{ name }}</code></li>
                        <li v-if="event.report.backup">{{ tr('Verified backup ·') }} {{ event.report.backup }}</li>
                    </ul>
                </details>
            </article>
            <Alert v-if="error" tone="error"> {{ tr('Historic not available. Try to load the events.') }} </Alert>
            <p v-if="loading" role="status">{{ tr('Loading the historical…') }}</p>
            <Button v-else-if="before" variant="secondary" @click="load(true)">{{ tr('Show previous events') }}</Button>
        </div>
    </Card>
</template>
