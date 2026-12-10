<script setup lang="ts">
import { Link } from '@inertiajs/vue3';
import { computed } from 'vue';

import type { PageInfo } from '../../types/catalog';
import Icon from '../Icon.vue';

const props = withDefaults(
    defineProps<{
        page: PageInfo;
        label: string;
        locale?: 'it' | 'en';
        preserveState?: boolean;
        preserveScroll?: boolean;
        pageKey?: string;
    }>(),
    { preserveScroll: true, pageKey: 'page' },
);
const english = computed(() => props.locale === 'en');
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
    { url: props.page.prev_page_url, title: english.value ? 'Previous' : 'Precedente', side: 'prev' },
    { url: props.page.next_page_url, title: english.value ? 'Next' : 'Successiva', side: 'next' },
]);
</script>
<template>
    <nav
        v-if="page.total"
        :aria-label="label"
        class="flex flex-wrap items-center justify-between gap-3 border-t border-zinc-200 py-3 text-sm text-zinc-700"
    >
        <p class="tabular-nums">
            <strong>{{ page.from }}–{{ page.to }}</strong> {{ english ? 'of' : 'di' }} {{ page.total }}
        </p>
        <div v-if="page.last_page > 1" class="flex flex-wrap items-center gap-1">
            <template v-for="control in controls" :key="control.side">
                <component
                    :is="control.url ? Link : 'span'"
                    :href="control.url || undefined"
                    :preserve-scroll="preserveScroll"
                    :preserve-state="preserveState"
                    :aria-disabled="!control.url"
                    class="inline-flex min-h-10 items-center gap-1 rounded-full border border-zinc-200 bg-white px-2 font-medium hover:border-brand-600 aria-disabled:opacity-40 sm:px-3"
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
                        <span v-if="!n" aria-hidden="true">…</span>
                        <span
                            v-else-if="n === page.current_page"
                            aria-current="page"
                            :aria-label="(english ? 'Page ' : 'Pagina ') + n"
                            class="pager-number bg-brand-800 text-white"
                            >{{ n }}</span
                        >
                        <Link
                            v-else
                            :href="href(n)"
                            :preserve-state="preserveState"
                            :preserve-scroll="preserveScroll"
                            :aria-label="(english ? 'Page ' : 'Pagina ') + n"
                            class="pager-number hover:bg-brand-50"
                            >{{ n }}</Link
                        >
                    </template>
                </template>
            </template>
        </div>
    </nav>
</template>
<style scoped>
.pager-number {
    display: inline-grid;
    place-items: center;
    min-width: 2rem;
    height: 2.5rem;
    border-radius: 0.75rem;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
}
</style>
