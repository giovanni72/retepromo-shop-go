<script setup lang="ts">
import { computed, shallowRef, watch, watchEffect } from 'vue';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';
import Icon from '../Icon.vue';
import CatalogImage from './CatalogImage.vue';
import type { PhotoPresentation } from './photos';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    items: { url: string; href: string; photo?: PhotoPresentation; color?: string }[];
    selected: string;
    viewer?: boolean;
}>();
const emit = defineEmits<{ choose: [event: MouseEvent, url: string] }>();
const selectedIndex = computed(() => props.items.findIndex((item) => item.url === props.selected));
const thumbnailTrack = shallowRef<HTMLElement>();
const thumbnailList = shallowRef<HTMLElement>();
const thumbnailOverflow = shallowRef(false);
const canScrollLeft = shallowRef(false);
const canScrollRight = shallowRef(false);
let selectedInView = true;
let trackWidth = 0;
let contentWidth = 0;

function updateThumbnailPosition(revealSelected = false) {
    const track = thumbnailTrack.value;
    if (!track?.clientWidth) return;

    // Scroll snapping can fire before ResizeObserver. Preserve a visible selection across that resize.
    const resized = trackWidth !== track.clientWidth || contentWidth !== track.scrollWidth;
    trackWidth = track.clientWidth;
    contentWidth = track.scrollWidth;
    const selected = track.querySelector<HTMLElement>('[aria-current="true"]');
    if (selected) {
        const keepVisible = revealSelected || (resized && selectedInView);
        const first = selected.offsetLeft + selected.offsetWidth - trackWidth;
        const last = selected.offsetLeft;
        selectedInView = track.scrollLeft >= first && track.scrollLeft <= last;
        if (keepVisible) {
            const left = Math.max(first, Math.min(track.scrollLeft, last));
            track.scrollTo({ left, behavior: 'instant' });
            selectedInView = true;
        }
    }

    canScrollLeft.value = track.scrollLeft > 1;
    canScrollRight.value = contentWidth - trackWidth - track.scrollLeft > 1;
}

watchEffect(
    (cleanup) => {
        const nav = thumbnailTrack.value?.parentElement;
        const list = thumbnailList.value;
        if (!nav || !list || typeof ResizeObserver === 'undefined') return;

        const measure = () => {
            thumbnailOverflow.value = list.offsetWidth > nav.clientWidth;
            updateThumbnailPosition();
        };
        const observer = new ResizeObserver(measure);
        observer.observe(nav);
        observer.observe(list);
        measure();
        cleanup(() => observer.disconnect());
    },
    { flush: 'post' },
);

watch(
    [() => props.selected, selectedIndex, () => thumbnailOverflow.value],
    ([selected], [previous], cleanup) => {
        updateThumbnailPosition(true);
        // Chrome may apply one last animation frame after an interrupted smooth scroll.
        const frame = requestAnimationFrame(() => updateThumbnailPosition(true));
        cleanup(() => cancelAnimationFrame(frame));
        const list = thumbnailList.value;
        if (props.viewer && selected !== previous && list?.contains(document.activeElement)) {
            list.querySelector<HTMLElement>('[aria-current="true"]')?.focus({ preventScroll: true });
        }
    },
    { flush: 'post' },
);

function scrollThumbnails(direction: -1 | 1) {
    const track = thumbnailTrack.value;
    if (!track) return;

    track.scrollBy({
        left: direction * track.clientWidth,
        behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth',
    });
}
</script>

<template>
    <nav
        class="flex min-w-0 justify-between gap-2"
        :class="viewer ? 'viewer-strip' : 'product-strip'"
        :aria-label="tr('Product photos')"
    >
        <button
            v-if="thumbnailOverflow"
            type="button"
            :aria-label="tr('Scroll product photos left')"
            :disabled="!viewer && !canScrollLeft"
            :aria-disabled="!canScrollLeft"
            class="scroll-button"
            @click="scrollThumbnails(-1)"
        >
            <Icon name="chevron-down" class="rotate-90" />
        </button>
        <div
            ref="thumbnailTrack"
            class="relative min-w-0 flex-1 overflow-x-auto overscroll-x-contain"
            :class="{ 'thumbnail-pages': thumbnailOverflow }"
            @scroll.passive="updateThumbnailPosition()"
        >
            <div ref="thumbnailList" class="flex w-max" :class="{ 'mx-auto': viewer }">
                <a
                    v-for="(item, i) in items"
                    :key="item.url"
                    :href="item.href"
                    class="flex w-(--thumb-step) shrink-0 snap-start flex-col items-center gap-1 rounded-xl p-1"
                    :class="{
                        'focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-white': viewer,
                    }"
                    :aria-label="
                        item.color || tr('Show photo :value0 of :value1', { value0: i + 1, value1: items.length })
                    "
                    :title="viewer ? item.color : undefined"
                    :aria-current="item.url === selected ? 'true' : undefined"
                    :tabindex="viewer && item.url !== selected ? -1 : undefined"
                    @click="emit('choose', $event, item.url)"
                >
                    <CatalogImage
                        :url="item.url"
                        :photo="item.photo"
                        slot-size="preview"
                        alt=""
                        class="aspect-square w-full shrink-0 bg-white object-contain"
                        loading="lazy"
                    />
                    <span
                        v-if="!viewer && item.color"
                        class="w-full text-center text-xs leading-tight wrap-anywhere text-zinc-700"
                        >{{ item.color }}</span
                    >
                </a>
            </div>
        </div>
        <button
            v-if="thumbnailOverflow"
            type="button"
            :aria-label="tr('Scroll product photos right')"
            :disabled="!viewer && !canScrollRight"
            :aria-disabled="!canScrollRight"
            class="scroll-button"
            @click="scrollThumbnails(1)"
        >
            <Icon name="chevron-down" class="-rotate-90" />
        </button>
    </nav>
</template>

<style scoped>
@reference "../../../css/app.css";

.product-strip {
    @apply items-start [--thumb-step:4.5rem] sm:[--thumb-step:5.5rem];
}
.viewer-strip {
    @apply items-center [--thumb-step:3.5rem] sm:[--thumb-step:4rem] lg:[--thumb-step:4.5rem];
}
.product-strip img {
    @apply rounded-xl border border-zinc-200 p-1 hover:border-zinc-400;
}
.product-strip [aria-current] img {
    @apply border-mare-600 ring-2 ring-mare-600;
}
.viewer-strip img {
    @apply rounded-lg opacity-75 transition-opacity hover:opacity-100;
}
.viewer-strip [aria-current] img {
    @apply opacity-100 ring-2 ring-cyan-300 ring-offset-2 ring-offset-zinc-950;
}
.scroll-button {
    @apply grid size-10 shrink-0 place-items-center rounded-full focus-visible:outline-2 focus-visible:outline-offset-2 aria-disabled:opacity-40;
}
.product-strip .scroll-button {
    @apply mt-4 border border-zinc-200 bg-white text-zinc-700 enabled:hover:border-mare-600 enabled:hover:text-mare-800 focus-visible:outline-mare-600 sm:mt-6;
}
.viewer-strip .scroll-button {
    @apply border border-white/25 bg-white/10 text-white focus-visible:outline-white aria-[disabled=false]:cursor-pointer aria-[disabled=false]:hover:bg-zinc-600;
}
.thumbnail-pages {
    /* Two 2.5rem buttons and their gaps leave room for whole thumbnails. */
    max-width: max(var(--thumb-step), round(down, 100% - 6rem, var(--thumb-step)));
    scroll-snap-type: x mandatory;
    scrollbar-width: none;
}
.thumbnail-pages::-webkit-scrollbar {
    display: none;
}
</style>
