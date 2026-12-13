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
const indicator = ref<{ left: number; width: number }>();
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
    place();
}

function place() {
    const item = active.value;
    const button = item && list.value?.ownerDocument.getElementById(tabId(item));
    indicator.value = button ? { left: button.offsetLeft, width: button.offsetWidth } : undefined;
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
watch(
    [active, overflow],
    () => {
        place();
        reveal();
    },
    { flush: 'post' },
);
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
    <div class="flex min-w-0 flex-col items-start gap-5">
        <div
            v-show="!expanded"
            ref="rail"
            class="inline-flex max-w-full min-w-0 items-center gap-1 rounded-xl border border-zinc-200 bg-white p-1 shadow-xs"
        >
            <button
                v-if="overflow"
                type="button"
                tabindex="-1"
                aria-label="Scorri le schede a sinistra"
                :disabled="!canScrollBack"
                class="grid size-8 shrink-0 place-items-center rounded-lg text-zinc-500 transition-colors enabled:hover:bg-zinc-100 enabled:hover:text-zinc-900 disabled:opacity-30"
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
                class="relative isolate flex min-w-0 items-center gap-1 overflow-x-auto overscroll-x-contain [scrollbar-width:none]"
                @scroll.passive="measure"
            >
                <span
                    v-if="indicator"
                    aria-hidden="true"
                    class="absolute inset-y-0 -z-10 rounded-lg bg-mare-600 shadow-sm transition-[left,width] duration-200 ease-out motion-reduce:transition-none"
                    :style="{ left: `${indicator.left}px`, width: `${indicator.width}px` }"
                ></span>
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
                    class="group inline-flex min-h-9 shrink-0 items-center gap-2 rounded-lg px-3.5 text-sm font-medium whitespace-nowrap transition-colors focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-mare-600 disabled:cursor-not-allowed disabled:opacity-50 motion-reduce:transition-none"
                    :class="
                        active?.id === item.id
                            ? 'text-white'
                            : 'text-zinc-600 enabled:hover:bg-zinc-100 enabled:hover:text-zinc-900'
                    "
                    @click="model = item.id"
                    @keydown="onKeydown($event, item)"
                >
                    <Icon
                        v-if="item.icon"
                        :name="item.icon"
                        size="sm"
                        class="text-zinc-400 transition-colors group-hover:text-zinc-600 group-aria-selected:text-white"
                    />
                    {{ item.label }}
                    <span
                        v-if="item.count !== undefined"
                        class="min-w-5 rounded-full bg-zinc-100 px-1.5 text-center text-xs leading-5 font-semibold text-zinc-600 tabular-nums transition-colors group-aria-selected:bg-white/20 group-aria-selected:text-white"
                        >{{ item.count }}</span
                    >
                    <span
                        v-if="item.indicator"
                        class="size-2 rounded-full ring-2 ring-white"
                        :class="
                            item.indicator === 'error' ? 'bg-corallo-500' : 'bg-cielo-700 motion-safe:animate-pulse'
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
                class="grid size-8 shrink-0 place-items-center rounded-lg text-zinc-500 transition-colors enabled:hover:bg-zinc-100 enabled:hover:text-zinc-900 disabled:opacity-30"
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
    --tab-fade-start: 20px;
}

[data-scroll-end] {
    --tab-fade-end: 20px;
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
