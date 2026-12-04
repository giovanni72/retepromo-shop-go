<script setup lang="ts">
import { Link } from '@inertiajs/vue3';
import { computed, ref, watch } from 'vue';

import CatalogImage from './CatalogImage.vue';
import type { PhotoPresentation } from './photos';
import Button from '../Button.vue';
import { useStoreLanguage } from '../../composables/storeLanguage';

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
const { text, bannerPath } = useStoreLanguage();
const current = ref(0);
const slide = computed(() => props.slides[current.value]);
watch(
    () => props.slides,
    () => {
        current.value = 0;
    },
);
function move(step: number) {
    current.value = (current.value + step + props.slides.length) % props.slides.length;
}
</script>
<template>
    <section v-if="slide" :aria-label="text('Banner in evidenza', 'Featured banners')" class="grid min-w-0 gap-3">
        <div class="relative overflow-hidden rounded-xl border border-zinc-200 bg-white">
            <component
                :is="slide.href ? (slide.href.startsWith('/') ? Link : 'a') : 'div'"
                :href="slide.href ? bannerPath(slide.href) : undefined"
                class="group block focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-brand-800"
            >
                <CatalogImage
                    :key="slide.id"
                    :url="slide.image"
                    :photo="slide.photo"
                    slot-size="banner"
                    :alt="slide.alt"
                    class="aspect-[16/7] w-full object-contain motion-safe:transition-transform motion-safe:group-hover:scale-[1.02]"
                    fetchpriority="high"
                />
            </component>
        </div>
        <div v-if="slides.length > 1" class="flex items-center justify-center gap-3">
            <Button variant="sabbia" @click="move(-1)">{{ text('Precedente', 'Previous') }}</Button>
            <p class="text-sm tabular-nums text-zinc-600" aria-live="polite">{{ current + 1 }} / {{ slides.length }}</p>
            <Button variant="sabbia" @click="move(1)">{{ text('Successivo', 'Next') }}</Button>
        </div>
    </section>
</template>
