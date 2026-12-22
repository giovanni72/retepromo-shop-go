<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';

import { Link } from '@inertiajs/vue3';
import { computed, onMounted, onBeforeUnmount, ref, watch } from 'vue';

import CatalogImage from './CatalogImage.vue';
import type { PhotoPresentation } from './photos';
import Icon from '../Icon.vue';
import { useStoreLanguage } from '../../composables/storeLanguage';

const tr = useInterfaceLanguage(messagesIT);
export type Slide = {
    id: number;
    image: string;
    alt: string;
    href: string;
    width: number;
    height: number;
    photo: PhotoPresentation;
};
const props = defineProps<{ slides: Slide[] }>();
const { bannerPath } = useStoreLanguage();
const current = ref(0);
const backwards = ref(false);
const paused = ref(false);
const hidden = ref(false);
const focused = ref(false);
const playing = computed(() => props.slides.length > 1 && !paused.value && !hidden.value && !focused.value);

function updateVisibility() {
    hidden.value = document.hidden;
}

onMounted(() => {
    paused.value = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    updateVisibility();
    document.addEventListener('visibilitychange', updateVisibility);
    watch(
        [playing, current],
        ([enabled], _, cleanup) => {
            if (!enabled) return;
            const timer = window.setTimeout(() => move(1), 5000);
            cleanup(() => window.clearTimeout(timer));
        },
        { immediate: true },
    );
});
onBeforeUnmount(() => document.removeEventListener('visibilitychange', updateVisibility));

const slide = computed(() => props.slides[current.value]);
watch(
    () => props.slides,
    () => {
        current.value = 0;
    },
);
function move(step: number) {
    backwards.value = step < 0;
    current.value = (current.value + step + props.slides.length) % props.slides.length;
}
</script>
<template>
    <section v-if="slide" :aria-label="tr('Featured banners')" class="grid min-w-0 gap-3">
        <div class="relative overflow-hidden rounded-xl border border-zinc-200 bg-white">
            <Transition :name="backwards ? 'back' : 'forward'">
                <component
                    :key="slide.id"
                    @focus="focused = true"
                    @blur="focused = false"
                    :is="slide.href ? (slide.href.startsWith('/') ? Link : 'a') : 'div'"
                    :href="slide.href ? bannerPath(slide.href) : undefined"
                    class="block focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-brand-800"
                >
                    <CatalogImage
                        :url="slide.image"
                        :photo="slide.photo"
                        slot-size="banner"
                        :alt="slide.alt"
                        class="aspect-[16/7] w-full object-contain"
                        fetchpriority="high"
                    />
                </component>
            </Transition>
        </div>
        <div v-if="slides.length > 1" class="flex flex-wrap items-center justify-center gap-2 sm:gap-3">
            <button type="button" class="banner-control" :aria-label="tr('Previous')" @click="move(-1)">
                <Icon name="arrow-right" size="md" class="rotate-180" />
            </button>
            <p class="text-sm tabular-nums text-zinc-600" :aria-live="playing ? 'off' : 'polite'">
                {{ current + 1 }} / {{ slides.length }}
            </p>
            <button type="button" class="banner-control" :aria-label="tr('Next')" @click="move(1)">
                <Icon name="arrow-right" size="md" />
            </button>
            <button
                type="button"
                class="banner-control"
                :aria-label="paused ? tr('Resume') : tr('Pause')"
                @click="paused = !paused"
            >
                <Icon :name="paused ? 'play' : 'pause'" size="md" class="fill-current" />
            </button>
        </div>
    </section>
</template>

<style scoped>
@reference "../../../css/app.css";

.banner-control {
    @apply relative grid size-8 before:absolute before:-inset-1 cursor-pointer place-items-center rounded-full border border-zinc-300 bg-white text-zinc-900 transition-colors hover:border-zinc-900 hover:bg-zinc-900 hover:text-white focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-800;
}

.forward-leave-active,
.back-leave-active {
    position: absolute;
    inset: 0;
    pointer-events: none;
}
@media (prefers-reduced-motion: no-preference) {
    .forward-enter-active,
    .forward-leave-active,
    .back-enter-active,
    .back-leave-active {
        transition: transform 450ms ease-in-out;
    }
    .forward-enter-from,
    .back-leave-to {
        transform: translateX(100%);
    }
    .forward-leave-to,
    .back-enter-from {
        transform: translateX(-100%);
    }
}
</style>
