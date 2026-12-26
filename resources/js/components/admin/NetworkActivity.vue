<script setup lang="ts">
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { computed, onMounted, ref } from 'vue';
import { jsonRequest } from '../../types/requests';
import FilterActions from './FilterActions.vue';
import Button from '../Button.vue';
import Card from '../Card.vue';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
type Event = { id: number; at: string; domain: string; actor: number; action: string; detail: string };
const rows = ref<Event[]>([]);
const domain = ref('');
const filter = ref('');
const busy = ref(false);
const more = ref(false);
const error = ref('');
const loaded = ref(false);
const changed = computed(() => domain.value.trim().toLowerCase() !== filter.value);
async function load(append = false) {
    if (busy.value) return;
    if (!append) {
        filter.value = domain.value.trim().toLowerCase();
        rows.value = [];
        more.value = false;
        loaded.value = false;
    }
    busy.value = true;
    error.value = '';
    try {
        const before = append ? rows.value.at(-1)?.id : 0;
        const page = await jsonRequest<Event[]>(
            '/admin/shops/activity?domain=' + encodeURIComponent(filter.value) + '&before=' + before,
        );
        rows.value.push(...page);
        more.value = page.length === 50;
        loaded.value = true;
    } catch (e) {
        error.value = e instanceof Error ? e.message : tr('Historic not available.');
    } finally {
        busy.value = false;
    }
}
onMounted(() => load());
</script>
<template>
    <Card
        :title="tr('Historical operations SaaS')"
        :description="tr('Creations, assistants, modules, transfers and deletions recorded by the central panel.')"
        icon="list"
        class="text-sm"
    >
        <form class="flex flex-wrap items-center gap-2" role="search" @submit.prevent="(changed || !loaded) && load()">
            <input
                v-model="domain"
                class="form-field sm:max-w-sm"
                :aria-label="tr('Exact domain')"
                :placeholder="tr('All domains')"
            />
            <FilterActions :dirty="changed || !loaded" :processing="busy">
                <button
                    type="button"
                    class="text-sm font-semibold text-mare-800 hover:underline"
                    :disabled="busy"
                    @click="
                        domain = '';
                        load();
                    "
                >
                    {{ tr('Reset') }}
                </button>
            </FilterActions>
        </form>
        <p v-if="error" role="alert">{{ error }}</p>
        <p v-else-if="loaded && !rows.length">{{ tr('No registered operation.') }}</p>
        <div
            v-for="row in rows"
            :key="row.id"
            class="grid gap-1 border-t border-zinc-100 py-3 break-words md:grid-cols-4"
        >
            <time>{{ new Date(row.at).toLocaleString(formats.locale.value, { timeZone: formats.zone.value }) }}</time>
            <strong>{{ row.domain }}</strong><span>{{ row.action }}</span
            ><span>{{ row.actor ? tr('Proprietario', 'Owner') + ' #' + row.actor : tr('System') }}</span>
            <span v-if="row.detail" class="text-zinc-600 md:col-span-4">{{ row.detail }}</span>
        </div>
        <p v-if="busy" role="status">{{ tr('Loading…') }}</p>
        <Button v-else-if="more" class="w-fit" @click="load(true)">{{ tr('Previous operations') }}</Button>
    </Card>
</template>
