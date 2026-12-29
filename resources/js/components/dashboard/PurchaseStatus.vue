<script setup lang="ts">
import { computed } from 'vue';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';
import { useRegionalDate } from '../../composables/regionalDate';
import type { CheckSummary } from '../../types/purchases';
import { Link } from '@inertiajs/vue3';
import Icon from '../Icon.vue';

const tr = useInterfaceLanguage(messagesIT);
const date = useRegionalDate();
const props = defineProps<{ check: CheckSummary; dashboard?: boolean; completed?: boolean }>();
const state = computed(() => (props.check.stale ? 'unknown' : props.check.status));
const labels = {
    unknown: tr('Check due'),
    incomplete: tr('Check due'),
    ready: tr('Operational'),
    limited: tr('Limited sales'),
    blocked: tr('Sales blocked'),
};
const styles = {
    unknown: 'bg-zinc-100 text-zinc-700',
    incomplete: 'bg-zinc-100 text-zinc-700',
    ready: 'bg-mare-500/10 text-mare-800',
    limited: 'bg-sabbia-200 text-sabbia-900',
    blocked: 'bg-red-100 text-red-800',
};
</script>
<template>
    <section
        class="text-sm"
        :class="
            dashboard ? 'grid gap-2 p-5' : 'surface-frame flex flex-wrap items-center justify-between gap-3 px-5 py-3'
        "
    >
        <div class="flex flex-wrap items-center gap-x-4 gap-y-2" :class="dashboard && 'justify-between'" role="status">
            <h2 class="font-semibold text-zinc-900">{{ tr('Purchase check') }}</h2>
            <span
                class="inline-flex items-center gap-2 rounded-full px-3 py-1 text-xs font-semibold"
                :class="styles[state]"
                ><span class="size-2 rounded-full bg-current"></span>{{ labels[state] }}</span
            >
            <span v-if="check.checked_at" class="text-xs text-zinc-600" :class="dashboard && 'basis-full'">
                <time :datetime="check.checked_at">{{ date(check.checked_at) }}</time>
                <template v-if="check.stale"> · {{ tr('Previous result') }} · {{ labels[check.status] }}</template>
                <template v-if="check.issues"> · {{ tr('Issues to review') }} · {{ check.issues }}</template>
            </span>
            <span v-else class="text-xs text-zinc-600" :class="dashboard && 'basis-full'">{{
                tr('No checks yet')
            }}</span>
        </div>
        <Link
            v-if="dashboard"
            href="/admin/diagnostics"
            class="flex w-fit items-center gap-1.5 text-[13px] font-medium text-mare-800 hover:underline"
        >
            {{
                check.checked_at
                    ? tr('View results')
                    : completed
                      ? tr('Check how the store works')
                      : tr('Purchase check')
            }}
            <Icon name="arrow-right" size="sm" class="rtl:rotate-180" />
        </Link>
        <slot />
    </section>
</template>
