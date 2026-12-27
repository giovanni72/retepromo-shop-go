<script setup lang="ts">
import { onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from 'vue';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';
import Icon from '../Icon.vue';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    photo: string;
    name: string;
    counter: string;
    color?: string;
    adjacent?: { previous: string; next: string };
}>();
const emit = defineEmits<{ close: []; select: [url: string] }>();
const dialog = useTemplateRef<HTMLDialogElement>('dialog');
const stage = useTemplateRef<HTMLElement>('stage');
const image = useTemplateRef<HTMLImageElement>('image');
const loading = shallowRef(true);
const failed = shallowRef(false);

type Point = { x: number; y: number };
const center = { x: 0, y: 0 };
const maxZoom = 4;
const tapTolerance = 6;
const zoom = shallowRef(1);
const offset = shallowRef(center);
const pointers = new Map<number, Point>();
let start: (Point & { moved: boolean }) | undefined;

function reset() {
    zoom.value = 1;
    offset.value = center;
    pointers.clear();
    start = undefined;
}

watch(
    () => props.photo,
    () => {
        reset();
        loading.value = true;
        failed.value = false;
    },
);

onMounted(() => {
    dialog.value?.showModal();
    window.addEventListener('resize', reset);
});
onBeforeUnmount(() => {
    window.removeEventListener('resize', reset);
    dialog.value?.close();
});

function move(direction: 'previous' | 'next') {
    if (props.adjacent) emit('select', props.adjacent[direction]);
}

function point(event: MouseEvent): Point {
    const box = stage.value!.getBoundingClientRect();
    return { x: event.clientX - box.left - box.width / 2, y: event.clientY - box.top - box.height / 2 };
}

function transform(scale: number, from = center, to = from) {
    if (!stage.value || !image.value || loading.value || failed.value) return;
    const next = Math.max(1, Math.min(maxZoom, scale));
    const ratio = next / zoom.value;
    // Keep the detail under the pointer while zooming, without dragging the image past its edges.
    const limit = (value: number, overflow: number) => {
        const edge = Math.max(0, overflow / 2);
        return Math.max(-edge, Math.min(edge, value));
    };
    offset.value = {
        x: limit(to.x + (offset.value.x - from.x) * ratio, image.value.clientWidth * next - stage.value.clientWidth),
        y: limit(to.y + (offset.value.y - from.y) * ratio, image.value.clientHeight * next - stage.value.clientHeight),
    };
    zoom.value = next;
}

function pointerDown(event: PointerEvent) {
    if (event.button !== 0 || pointers.size >= 2) return;
    stage.value!.setPointerCapture(event.pointerId);
    const position = point(event);
    start = pointers.size === 0 ? { ...position, moved: false } : undefined;
    pointers.set(event.pointerId, position);
}

function pointerMove(event: PointerEvent) {
    const previous = pointers.get(event.pointerId);
    if (!previous) return;
    const current = point(event);
    pointers.set(event.pointerId, current);
    if (pointers.size === 1) {
        if (start && Math.hypot(current.x - start.x, current.y - start.y) >= tapTolerance) start.moved = true;
        if (zoom.value > 1) transform(zoom.value, previous, current);
        return;
    }

    const [a, b] = pointers.values();
    const other = a === current ? b : a;
    const distance = (p: Point) => Math.hypot(p.x - other.x, p.y - other.y);
    const midpoint = (p: Point) => ({ x: (p.x + other.x) / 2, y: (p.y + other.y) / 2 });
    const before = distance(previous);
    if (before) transform((zoom.value * distance(current)) / before, midpoint(previous), midpoint(current));
}

function pointerUp(event: PointerEvent) {
    if (!pointers.delete(event.pointerId) || !start) return;
    const end = point(event);
    const dx = end.x - start.x;
    const dy = end.y - start.y;
    const tapped = !start.moved && Math.hypot(dx, dy) < tapTolerance;
    start = undefined;
    if (tapped) {
        transform(zoom.value > 1 ? 1 : 2, end);
    } else if (zoom.value === 1 && Math.abs(dx) > Math.max(45, Math.abs(dy))) {
        move(dx < 0 ? 'next' : 'previous');
    }
}

function keydown(event: KeyboardEvent) {
    if (event.altKey || event.metaKey || event.ctrlKey) return;
    if (event.key === 'ArrowLeft') move('previous');
    else if (event.key === 'ArrowRight') move('next');
    else if (event.key === '+') transform(zoom.value + 0.5);
    else if (event.key === '-') transform(zoom.value - 0.5);
    else if (event.key === '0') reset();
    else return;
    event.preventDefault();
}
</script>

<template>
    <dialog
        ref="dialog"
        :aria-label="tr('Product gallery')"
        class="product-photo-viewer fixed inset-0 m-0 h-dvh max-h-none w-full max-w-none overflow-hidden bg-zinc-950 text-white backdrop:bg-zinc-950"
        @close="emit('close')"
        @keydown="keydown"
    >
        <div
            class="grid h-full grid-cols-[minmax(0,1fr)_auto] grid-rows-[auto_minmax(0,1fr)_auto_auto] pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)] min-[540px]:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)]"
        >
            <div class="col-start-1 row-start-1 min-w-0 self-center px-4 sm:px-7">
                <p class="truncate text-sm font-semibold sm:text-base">{{ name }}</p>
                <p role="status" class="truncate text-sm text-zinc-300">
                    {{ counter }}<template v-if="color"> · {{ color }}</template>
                </p>
            </div>
            <button
                type="button"
                class="control col-end-[-1] row-start-1 my-3 mr-4 place-self-center justify-self-end bg-white/10 sm:mr-7"
                :aria-label="tr('Close')"
                autofocus
                @click="dialog?.close()"
            >
                <Icon name="close" />
            </button>
            <div class="relative col-span-full row-start-2 min-h-0">
                <div
                    ref="stage"
                    class="flex size-full touch-none items-center justify-center overflow-hidden select-none"
                    :class="zoom > 1 ? 'cursor-grab active:cursor-grabbing' : 'cursor-zoom-in'"
                    @pointerdown="pointerDown"
                    @pointermove="pointerMove"
                    @pointerup="pointerUp"
                    @lostpointercapture="pointers.delete($event.pointerId)"
                    @wheel.prevent="transform(zoom - Math.sign($event.deltaY) * 0.25, point($event))"
                >
                    <span v-if="failed" role="status">{{ tr('Image unavailable') }}</span>
                    <template v-else>
                        <span v-if="loading" class="absolute text-sm text-zinc-300">{{ tr('Loading…') }}</span>
                        <img
                            ref="image"
                            :key="photo"
                            :src="photo"
                            :alt="name"
                            draggable="false"
                            class="max-h-full max-w-full shrink-0 bg-white"
                            :class="{ invisible: loading }"
                            :style="{ transform: `translate(${offset.x}px, ${offset.y}px) scale(${zoom})` }"
                            @load="loading = false"
                            @error="failed = true"
                        />
                    </template>
                </div>
                <button
                    v-for="(url, direction) in adjacent"
                    :key="direction"
                    type="button"
                    class="control absolute top-1/2 -translate-y-1/2 border border-white/25 bg-zinc-900/75 shadow-sm"
                    :class="direction === 'previous' ? 'left-2 sm:left-7' : 'right-2 sm:right-7'"
                    :aria-label="direction === 'previous' ? tr('Previous photo') : tr('Next photo')"
                    @click="emit('select', url)"
                >
                    <Icon name="chevron-down" :class="direction === 'previous' ? 'rotate-90' : '-rotate-90'" />
                </button>
            </div>
            <!-- Keep focus inside the dialog when a zoom control reaches its limit. -->
            <div
                class="col-span-full row-start-3 my-2 flex place-self-center items-center rounded-full bg-white/10 p-1 min-[540px]:col-span-1 min-[540px]:col-start-2 min-[540px]:row-start-1 sm:my-3"
            >
                <button
                    type="button"
                    class="control"
                    :aria-label="tr('Zoom out')"
                    :aria-disabled="zoom <= 1"
                    @click="transform(zoom - 0.5)"
                >
                    <Icon name="minus" />
                </button>
                <span class="w-16 text-center text-sm font-medium tabular-nums" aria-live="polite"
                    >{{ Math.round(zoom * 100) }}%</span
                >
                <button
                    type="button"
                    class="control"
                    :aria-label="tr('Zoom in')"
                    :aria-disabled="loading || zoom >= maxZoom"
                    @click="transform(zoom + 0.5)"
                >
                    <Icon name="plus" />
                </button>
                <span class="mx-1 h-5 w-px bg-white/20"></span>
                <button
                    type="button"
                    class="control"
                    :aria-label="tr('Reset zoom')"
                    :title="tr('Reset zoom')"
                    :aria-disabled="zoom === 1"
                    @click="reset"
                >
                    <Icon name="shrink" />
                </button>
            </div>
            <div v-if="adjacent" class="col-span-full row-start-4 min-w-0 px-3 pb-3 min-[540px]:pt-3 sm:px-7 sm:pb-4">
                <slot />
            </div>
        </div>
    </dialog>
</template>

<style scoped>
@reference "../../../css/app.css";

:global(html:has(dialog.product-photo-viewer[open])) {
    overflow: hidden;
}

.control {
    @apply grid size-11 shrink-0 cursor-pointer place-items-center rounded-full transition-colors hover:bg-zinc-600 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white aria-disabled:cursor-default aria-disabled:opacity-40 aria-disabled:hover:bg-transparent;
}
</style>
