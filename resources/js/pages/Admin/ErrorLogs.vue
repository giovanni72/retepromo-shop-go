<script setup lang="ts">
import { Form, Head, Link } from '@inertiajs/vue3';
import PageHeader from '../../components/PageHeader.vue';
import { computed, ref, watch } from 'vue';

import Button from '../../components/Button.vue';
import Card from '../../components/Card.vue';
import FormSelect from '../../components/FormSelect.vue';
import { useRegionalDate } from '../../composables/regionalDate';

const props = defineProps<{
    journal: {
        dates: string[];
        date: string;
        entries: { time: string; msg: string; details: string }[];
        before: number | null;
        skipped: boolean;
    };
}>();
const title = 'Registro errori';
const path = '/admin/error-logs';
const date = useRegionalDate();
const selectedDay = ref(props.journal.date);
const days = computed(() => props.journal.dates.map((day) => ({ value: day, label: day })));
watch(
    () => props.journal.date,
    (day) => (selectedDay.value = day),
);
</script>

<template>
    <Head :title="title" />
    <PageHeader :title="title" description="Errori dell’applicazione registrati sul server, giorno per giorno." />
    <Card v-if="journal.dates.length">
        <Form :action="path" method="get" class="flex flex-wrap items-end gap-3" v-slot="{ processing }">
            <FormSelect id="error-log-date" v-model="selectedDay" name="date" label="Data (UTC)" :options="days" />
            <Button type="submit" :disabled="processing">Mostra</Button>
            <Link :href="path" class="mb-2 text-sm font-semibold text-mare-800 hover:underline"
                >Errori più recenti</Link
            >
        </Form>
    </Card>
    <Card title="Errori registrati" icon="list">
        <p v-if="journal.skipped" role="status" class="text-sm text-zinc-600">
            Alcune righe incomplete o fuori formato sono state saltate.
        </p>
        <p v-if="!journal.entries.length" class="text-sm text-zinc-600">Nessun errore per questa selezione.</p>
        <ol v-else class="divide-y divide-zinc-100" aria-label="Errori registrati">
            <li v-for="(entry, index) in journal.entries" :key="index" class="min-w-0 py-3 text-sm first:pt-0">
                <time :datetime="entry.time" class="text-zinc-600">{{ date(entry.time) }}</time>
                <p class="mt-1 font-semibold break-words text-zinc-900">{{ entry.msg }}</p>
                <details class="mt-2">
                    <summary class="w-fit cursor-pointer font-medium text-mare-800">Dettagli</summary>
                    <pre
                        tabindex="0"
                        aria-label="Dettagli diagnostici"
                        class="mt-2 max-h-80 max-w-full overflow-auto whitespace-pre-wrap rounded-lg bg-zinc-100 p-3 break-words text-xs text-zinc-800"
                        >{{ entry.details }}</pre>
                </details>
            </li>
        </ol>
        <Link
            v-if="journal.before !== null"
            :href="path"
            :data="{ date: journal.date, before: journal.before }"
            rel="next"
            class="w-fit text-sm font-semibold text-mare-800 hover:underline"
            >Errori precedenti</Link
        >
    </Card>
</template>
