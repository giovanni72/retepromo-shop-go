<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useId, useTemplateRef, watch } from 'vue';

import Icon from './Icon.vue';
import type { IconName } from './icons';

export interface TabItem {
    id: string;
    label: string;
    icon?: IconName;
    count?: number;
    indicator?: 'changes' | 'error';
    disabled?: boolean;
}

const props = defineProps<{ label: string; items: readonly TabItem[]; expanded?: boolean }>();
const model = defineModel<string>();
defineSlots<{ [K in `panel-${string}`]?: () => unknown }>();

const id = useId();
const rail = useTemplateRef<HTMLDivElement>('rail');
const list = useTemplateRef<HTMLDivElement>('list');
const enabled = computed(() => props.items.filter((item) => !item.disabled));
const active = computed(() => enabled.value.find((item) => item.id === model.value) ?? enabled.value[0]);
const overflow = ref(false);
const canScrollBack = ref(false);
const canScrollForward = ref(false);
let observer: ResizeObserver | undefined;
let invalidPanel: HTMLElement | undefined;
let validationTimer: ReturnType<typeof setTimeout> | undefined;

function tabId(item: TabItem) {
    return `${id}-tab-${item.id}`;
}

function panelId(item: TabItem) {
    return `${id}-panel-${item.id}`;
}

function measure() {
    if (!rail.value || !list.value) return;

    const style = getComputedStyle(rail.value);
    const available = rail.value.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
    overflow.value = list.value.scrollWidth > available + 1;
    canScrollBack.value = list.value.scrollLeft > 1;
    canScrollForward.value = list.value.scrollWidth - list.value.clientWidth - list.value.scrollLeft > 1;
}

function reveal() {
    const track = list.value;
    const item = active.value;
    if (!track || !item) return;
    const button = track.ownerDocument.getElementById(tabId(item));
    if (!button) return;

    const bounds = track.getBoundingClientRect();
    const tab = button.getBoundingClientRect();
    const padding = 8;
    if (tab.left < bounds.left + padding) {
        track.scrollBy({ left: tab.left - bounds.left - padding, behavior: 'instant' });
    } else if (tab.right > bounds.right - padding) {
        track.scrollBy({ left: tab.right - bounds.right + padding, behavior: 'instant' });
    }
}

function scroll(direction: number) {
    if (!list.value) return;
    list.value.scrollBy({
        left: direction * Math.max(list.value.clientWidth * 0.8, 120),
        behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth',
    });
}

function onKeydown(event: KeyboardEvent, item: TabItem) {
    if (event.altKey || event.ctrlKey || event.metaKey) return;

    const items = enabled.value;
    const index = items.indexOf(item);
    const moves: Record<string, number> = {
        ArrowLeft: (index + items.length - 1) % items.length,
        ArrowRight: (index + 1) % items.length,
        Home: 0,
        End: items.length - 1,
    };
    const next = items[moves[event.key] ?? -1];
    if (!next) return;

    event.preventDefault();
    model.value = next.id;
    list.value?.ownerDocument.getElementById(tabId(next))?.focus({ preventScroll: true });
}

function onInvalid(event: Event, item: TabItem) {
    const panel = event.currentTarget as HTMLElement;
    if (invalidPanel) {
        if (invalidPanel !== panel) event.preventDefault();
        return;
    }

    invalidPanel = panel;
    validationTimer = setTimeout(() => {
        invalidPanel = undefined;
    }, 0);
    if (active.value?.id === item.id) return;

    // Native validation focuses the field before Vue updates the panels.
    panel.hidden = false;
    model.value = item.id;
}

onMounted(() => {
    if (typeof ResizeObserver !== 'undefined') {
        observer = new ResizeObserver(measure);
        if (rail.value) observer.observe(rail.value);
        if (list.value) observer.observe(list.value);
    }
    measure();
    reveal();
});
onBeforeUnmount(() => {
    observer?.disconnect();
    clearTimeout(validationTimer);
});
watch(() => props.items, measure, { deep: true, flush: 'post' });
watch([active, overflow], reveal, { flush: 'post' });
watch(
    () => props.expanded,
    () => {
        measure();
        reveal();
    },
    { flush: 'post' },
);
</script>

<template>
    <div class="flex min-w-0 flex-col items-start gap-4">
        <div v-show="!expanded" ref="rail" class="surface-frame inline-flex max-w-full min-w-0 items-center gap-1">
            <button
                v-if="overflow"
                type="button"
                tabindex="-1"
                aria-label="Scorri le schede a sinistra"
                :disabled="!canScrollBack"
                class="grid size-8 shrink-0 place-items-center rounded-md border border-sabbia-700/40 bg-white/70 text-mare-800 transition-colors enabled:hover:bg-cielo-200 focus-visible:outline-2 focus-visible:outline-mare-800 disabled:opacity-40"
                @mousedown.prevent
                @click="scroll(-1)"
            >
                <Icon name="chevron-down" size="sm" class="rotate-90" />
            </button>
            <div
                ref="list"
                role="tablist"
                :aria-label="label"
                :data-scroll-start="canScrollBack ? '' : undefined"
                :data-scroll-end="canScrollForward ? '' : undefined"
                class="flex min-w-0 items-center gap-1 overflow-x-auto overscroll-x-contain px-1 py-1 [scrollbar-width:none]"
                @scroll.passive="measure"
            >
                <button
                    v-for="item in items"
                    :id="tabId(item)"
                    :key="item.id"
                    type="button"
                    role="tab"
                    :aria-selected="active?.id === item.id"
                    :aria-controls="panelId(item)"
                    :tabindex="active?.id === item.id ? 0 : -1"
                    :disabled="item.disabled"
                    class="group inline-flex min-h-11 shrink-0 items-center gap-2 rounded-lg border px-3 text-sm font-semibold whitespace-nowrap transition-[background-color,color,box-shadow] focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-mare-800 aria-selected:border-mare-800/80 aria-selected:bg-linear-to-b aria-selected:from-mare-600 aria-selected:to-mare-800 aria-selected:text-white aria-selected:shadow-[0_2px_0_var(--color-mare-800),inset_0_1px_0_rgb(255_255_255/0.22)] aria-selected:focus-visible:outline-white disabled:cursor-not-allowed disabled:opacity-50 motion-reduce:transition-none"
                    :class="
                        active?.id === item.id
                            ? ''
                            : 'border-transparent text-sabbia-900 enabled:hover:border-sabbia-700/25 enabled:hover:bg-white/70'
                    "
                    @click="model = item.id"
                    @keydown="onKeydown($event, item)"
                >
                    <Icon
                        v-if="item.icon"
                        :name="item.icon"
                        size="sm"
                        class="text-sabbia-900/80 group-aria-selected:text-cielo-200"
                    />
                    {{ item.label }}
                    <span
                        v-if="item.count !== undefined"
                        class="min-w-5 rounded-full border border-sabbia-700/30 bg-white/75 px-1.5 text-center text-xs leading-5 tabular-nums group-aria-selected:border-transparent group-aria-selected:bg-cielo-200 group-aria-selected:text-cielo-900"
                        >{{ item.count }}</span
                    >
                    <span
                        v-if="item.indicator"
                        class="size-2 rounded-full"
                        :class="
                            item.indicator === 'error'
                                ? 'bg-corallo-800 group-aria-selected:bg-corallo-200'
                                : 'bg-mare-600 group-aria-selected:bg-cielo-200'
                        "
                    ></span>
                    <span v-if="item.indicator" class="sr-only">{{
                        item.indicator === 'error' ? 'Contiene errori' : 'Modifiche da salvare'
                    }}</span>
                </button>
            </div>
            <button
                v-if="overflow"
                type="button"
                tabindex="-1"
                aria-label="Scorri le schede a destra"
                :disabled="!canScrollForward"
                class="grid size-8 shrink-0 place-items-center rounded-md border border-sabbia-700/40 bg-white/70 text-mare-800 transition-colors enabled:hover:bg-cielo-200 focus-visible:outline-2 focus-visible:outline-mare-800 disabled:opacity-40"
                @mousedown.prevent
                @click="scroll(1)"
            >
                <Icon name="chevron-down" size="sm" class="-rotate-90" />
            </button>
        </div>
        <section
            v-for="item in items"
            :id="panelId(item)"
            :key="item.id"
            :role="expanded ? undefined : 'tabpanel'"
            :aria-labelledby="expanded ? undefined : tabId(item)"
            :hidden="!expanded && active?.id !== item.id"
            :tabindex="expanded ? undefined : 0"
            class="w-full min-w-0 rounded-lg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mare-800"
            @invalid.capture="onInvalid($event, item)"
        >
            <slot v-if="!item.disabled" :name="`panel-${item.id}`" />
        </section>
    </div>
</template>

<style scoped>
[data-scroll-start] {
    --tab-fade-start: 8px;
}

[data-scroll-end] {
    --tab-fade-end: 8px;
}

[data-scroll-start],
[data-scroll-end] {
    mask-image: linear-gradient(
        to right,
        transparent,
        black var(--tab-fade-start, 0),
        black calc(100% - var(--tab-fade-end, 0)),
        transparent
    );
}
</style>
