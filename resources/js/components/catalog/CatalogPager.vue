<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import { Link } from '@inertiajs/vue3';
import { computed } from 'vue';

import type { PageInfo } from '../../types/catalog';
import Icon from '../Icon.vue';

const props = withDefaults(
    defineProps<{
        page: PageInfo;
        label: string;
        locale?: import('../../composables/storeLanguage').StoreLocale;
        preserveState?: boolean;
        preserveScroll?: boolean;
        pageKey?: string;
        compact?: boolean;
        only?: string[];
    }>(),
    { preserveScroll: true, pageKey: 'page' },
);
const t = useInterfaceLanguage({});
const steps = computed(() => {
    const { current_page: current, last_page: last } = props.page;
    const start = Math.max(2, Math.min(current - 1, last - 3));
    const numbers = [1];
    for (let n = start; n <= Math.min(start + 2, last - 1); n++) numbers.push(n);
    if (last > 1) numbers.push(last);
    return numbers.flatMap((n, i) => (i && n - numbers[i - 1]! > 1 ? [0, n] : [n]));
});
function href(n: number) {
    const url = new URL(props.page.next_page_url || props.page.prev_page_url || '/', 'http://localhost');
    url.searchParams.set(props.pageKey, String(n));
    return url.pathname + url.search + url.hash;
}
const controls = computed(() => [
    { url: props.page.prev_page_url, title: t('Precedente', 'Previous'), side: 'prev' },
    { url: props.page.next_page_url, title: t('Successiva', 'Next'), side: 'next' },
]);
</script>
<template>
    <nav
        v-if="page.total"
        :aria-label="label"
        class="border-t border-zinc-200 pt-1 text-sm"
        :class="compact ? 'grid items-center gap-1 pb-1 md:grid-cols-[1fr_auto_1fr]' : 'pb-3'"
    >
        <div
            v-if="page.last_page > 1"
            class="flex items-center gap-1"
            :class="compact && 'justify-self-center md:col-start-2 md:row-start-1'"
        >
            <template v-for="control in controls" :key="control.side">
                <component
                    :is="control.url ? Link : 'span'"
                    :href="control.url || undefined"
                    :preserve-scroll="preserveScroll"
                    :only="only"
                    :preserve-state="preserveState"
                    :aria-disabled="!control.url"
                    class="pager-step text-brand-800 hover:text-brand-600 aria-disabled:pointer-events-none aria-disabled:opacity-35"
                    :class="control.side === 'prev' ? 'me-auto' : 'ms-auto'"
                >
                    <Icon
                        name="chevron-down"
                        size="sm"
                        :class="control.side === 'prev' ? 'rotate-90' : 'order-last -rotate-90'"
                    />
                    <span class="sr-only sm:not-sr-only">{{ control.title }}</span>
                </component>
                <template v-if="control.side === 'prev'">
                    <template v-for="(n, i) in steps" :key="i">
                        <span v-if="!n" aria-hidden="true" class="pager-number border-transparent text-zinc-400"
                            >…</span
                        >
                        <span
                            v-else-if="n === page.current_page"
                            aria-current="page"
                            :aria-label="t('Pagina', 'Page') + ' ' + n"
                            class="pager-number border-brand-800 text-brand-800"
                            >{{ n }}</span
                        >
                        <Link
                            v-else
                            :href="href(n)"
                            :only="only"
                            :preserve-state="preserveState"
                            :preserve-scroll="preserveScroll"
                            :aria-label="t('Pagina', 'Page') + ' ' + n"
                            class="pager-number border-transparent text-zinc-500 hover:border-brand-200 hover:text-brand-800"
                            >{{ n }}</Link
                        >
                    </template>
                </template>
            </template>
        </div>
        <p
            class="text-xs text-zinc-500 tabular-nums"
            :class="compact ? 'text-left md:col-start-1 md:row-start-1' : 'mt-2 text-center'"
        >
            {{ page.from }}–{{ page.to }} {{ t('di', 'of') }} {{ page.total }}
        </p>
    </nav>
</template>
<style scoped>
.pager-step {
    display: inline-flex;
    align-items: center;
    gap: 0.375rem;
    min-height: 2.75rem;
    font-weight: 600;
    transition: color 150ms;
}
.pager-number {
    display: inline-grid;
    place-items: center;
    min-width: 2rem;
    height: 2.75rem;
    border-bottom-width: 2px;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    transition:
        color 150ms,
        border-color 150ms;
}
</style>
