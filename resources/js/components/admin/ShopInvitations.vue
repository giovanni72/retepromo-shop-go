<script setup lang="ts">
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { ref, watch } from 'vue';
import { jsonRequest } from '../../types/requests';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{ domain: string; revision?: number }>();
type Entry = { id: number; action: string; detail: string; at: string };
const entries = ref<Entry[]>([]);
const failed = ref(false);
watch(
    () => [props.domain, props.revision],
    async (_, __, cleanup) => {
        if (typeof window === 'undefined') return;
        const controller = new AbortController();
        cleanup(() => controller.abort());
        failed.value = false;
        entries.value = [];
        try {
            entries.value = await jsonRequest<Entry[]>(
                '/admin/shops/activity?invitations=true&domain=' + encodeURIComponent(props.domain),
                'get',
                undefined,
                controller.signal,
            );
        } catch {
            if (!controller.signal.aborted) failed.value = true;
        }
    },
    { immediate: true },
);
</script>
<template>
    <div class="grid gap-1 text-sm break-words">
        <p v-if="failed">{{ tr('Historic invitations not available.') }}</p>
        <template v-else-if="entries.length">
            <strong
                >{{ entries[0].action }} ·
                {{
                    new Date(entries[0].at).toLocaleString(formats.locale.value, { timeZone: formats.zone.value })
                }}</strong
            >
            <p>{{ entries[0].detail }}</p>
            <details v-if="entries.length > 1">
                <summary class="cursor-pointer font-medium text-mare-800">
                    {{ tr('Previous historical invitation') }}
                </summary>
                <p class="mt-2" v-for="item in entries.slice(1)" :key="item.id">
                    {{ new Date(item.at).toLocaleString(formats.locale.value, { timeZone: formats.zone.value }) }} ·
                    {{ item.action }} · {{ item.detail }}
                </p>
            </details>
        </template>
        <p v-else>{{ tr('No registered email invitation.') }}</p>
    </div>
</template>
