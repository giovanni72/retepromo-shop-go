<script setup lang="ts">
import { Link } from '@inertiajs/vue3';
import { computed } from 'vue';
import { useStoreLanguage } from '../../composables/storeLanguage';
import type { RenderedBlock } from '../../types/homepage';
import StoreBanners from './StoreBanners.vue';
import ProductCards from './ProductCards.vue';
import CatalogImage from './CatalogImage.vue';
import { photoAttributes, type PhotoPresentation } from './photos';
import Icon from '../Icon.vue';

const props = defineProps<{ blocks: RenderedBlock[]; preview?: boolean; mobile?: boolean; selected?: number }>();
const emit = defineEmits<{ select: [position: number] }>();
const { bannerPath, text } = useStoreLanguage();
const leading = computed(
    () =>
        new Set(
            ['mobile', 'desktop'].map(
                (device) =>
                    props.blocks.find((block) => block.kind !== 'divider' && (!block.device || block.device === device))
                        ?.position,
            ),
        ),
);
function mobileSource(url: string, photo?: PhotoPresentation) {
    const attrs = photoAttributes(url, 'banner', photo);
    return { srcset: attrs.srcset ?? attrs.src, sizes: attrs.sizes, width: attrs.width, height: attrs.height };
}
const emptyOn = computed(() =>
    ['mobile', 'desktop'].filter(
        (device) => !props.blocks.some((b) => b.kind !== 'divider' && (!b.device || b.device === device)),
    ),
);
const target = (href: string) => (href ? (href.startsWith('/') ? Link : 'a') : 'div');
function gridStyle(block: RenderedBlock) {
    const count = block.tiles?.length || block.banners?.length;
    const columns = count ? Math.min(block.columns || 1, count) : block.columns || 1;
    return { '--columns': columns, '--grid-count': columns };
}
function scroll(event: MouseEvent, step: number) {
    const list = (event.currentTarget as HTMLElement).closest('section')?.querySelector('.store-product-grid');
    if (list) list.scrollBy({ left: list.clientWidth * step, behavior: 'auto' });
}
</script>

<template>
    <div class="home-blocks min-w-0" :class="{ preview }">
        <section
            v-for="block in blocks"
            :key="block.position + '-' + block.kind"
            class="home-block relative min-w-0 wrap-anywhere"
            :class="[
                block.device,
                block.tone === 'soft'
                    ? 'rounded-2xl bg-zinc-100 p-5'
                    : block.tone === 'brand'
                      ? 'rounded-2xl bg-brand-50 p-5'
                      : '',
                preview && selected === block.position ? 'ring-2 ring-mare-500 ring-offset-4' : '',
            ]"
            :style="gridStyle(block)"
        >
            <button
                v-if="preview"
                type="button"
                class="absolute inset-0 z-10 cursor-pointer"
                :aria-label="text('Modifica sezione :n', 'Edit section :n', { n: block.position + 1 })"
                @click="emit('select', block.position)"
            ></button>
            <div :inert="preview" class="grid min-w-0 gap-4">
                <div
                    v-if="block.copy.title || block.copy.text || block.copy.button || block.layout === 'carousel'"
                    class="flex flex-wrap items-center justify-between gap-3"
                >
                    <div class="grid gap-1">
                        <h2
                            v-if="block.copy.title"
                            class="store-display text-2xl font-semibold tracking-tight text-zinc-900"
                        >
                            {{ block.copy.title }}
                        </h2>
                        <p v-if="block.copy.text" class="max-w-prose whitespace-pre-line">{{ block.copy.text }}</p>
                    </div>
                    <div class="flex items-center gap-2">
                        <component
                            :is="target(block.copy.href)"
                            v-if="block.copy.button && block.copy.href"
                            :href="bannerPath(block.copy.href)"
                            class="rounded-lg bg-brand-700 px-4 py-2 text-sm font-semibold text-white hover:bg-brand-800"
                            >{{ block.copy.button }}</component
                        >
                        <template v-if="block.layout === 'carousel' && block.cards?.length">
                            <button
                                v-for="step in [-1, 1]"
                                :key="step"
                                type="button"
                                class="grid size-10 cursor-pointer place-items-center rounded-full border border-zinc-300 bg-white"
                                :aria-label="step === 1 ? text('Successiva', 'Next') : text('Precedente', 'Previous')"
                                @click="scroll($event, step)"
                            >
                                <Icon :name="step === 1 ? 'arrow-right' : 'arrow-left'" size="md" />
                            </button>
                        </template>
                    </div>
                </div>
                <div v-if="block.kind === 'divider'" class="py-3">
                    <hr v-if="block.layout === 'line'" class="border-zinc-200" />
                </div>
                <div
                    v-else-if="block.cards?.length"
                    :class="['products min-w-0', { carousel: block.layout === 'carousel' }]"
                >
                    <ProductCards
                        :cards="block.cards"
                        :columns="block.columns === 3 ? 3 : 4"
                        :eager-first-row="leading.has(block.position)"
                    />
                </div>
                <template v-else-if="block.banners?.length">
                    <StoreBanners v-if="block.layout === 'slider'" :slides="block.banners" />
                    <div v-else class="tiles">
                        <component
                            :is="target(slide.href)"
                            v-for="slide in block.banners"
                            :key="slide.id"
                            :href="slide.href ? bannerPath(slide.href) : undefined"
                        >
                            <CatalogImage
                                :url="slide.image"
                                :photo="slide.photo"
                                :alt="slide.alt"
                                slot-size="promotion"
                                class="w-full rounded-xl"
                                :loading="leading.has(block.position) ? 'eager' : 'lazy'"
                            />
                        </component>
                    </div>
                </template>
                <div v-else-if="block.kind === 'faq'" class="divide-y divide-zinc-200">
                    <details v-for="(tile, i) in block.tiles" :key="i" class="py-3">
                        <summary class="cursor-pointer font-semibold text-zinc-900">{{ tile.copy.title }}</summary>
                        <p class="pt-2 whitespace-pre-line">{{ tile.copy.text }}</p>
                    </details>
                </div>
                <div
                    v-else-if="block.tiles?.length"
                    :class="['tiles', block.layout, { editorial: block.kind === 'columns' }]"
                    :style="block.kind === 'columns' ? { '--columns': block.tiles.length } : {}"
                >
                    <component
                        :is="target(tile.copy.href)"
                        v-for="(tile, i) in block.tiles"
                        :key="i"
                        :href="tile.copy.href ? bannerPath(tile.copy.href) : undefined"
                        class="group flex min-w-0 flex-col justify-center gap-2 rounded-xl"
                        :class="
                            block.kind === 'columns'
                                ? 'items-start'
                                : 'items-center border border-zinc-200 bg-white p-3 text-center hover:border-brand-500'
                        "
                    >
                        <picture v-if="tile.image" class="block w-full">
                            <source
                                v-if="tile.mobile && !preview"
                                media="(max-width: 639px)"
                                v-bind="mobileSource(tile.mobile, tile.mobile_photo)"
                            />
                            <CatalogImage
                                :url="mobile && tile.mobile ? tile.mobile : tile.image"
                                :photo="mobile && tile.mobile ? tile.mobile_photo : tile.photo"
                                :alt="tile.copy.alt"
                                :slot-size="
                                    block.kind === 'columns' ? 'banner' : block.kind === 'brands' ? 'brand' : 'tile'
                                "
                                class="w-full rounded-lg object-contain"
                                :class="
                                    block.kind === 'brands' ? 'h-16' : block.kind === 'categories' ? 'h-32' : 'h-auto'
                                "
                                :loading="leading.has(block.position) ? 'eager' : 'lazy'"
                            />
                        </picture>
                        <h3
                            v-if="tile.copy.title"
                            class="store-display font-semibold text-zinc-900"
                            :class="block.kind === 'columns' ? 'text-xl' : 'text-base group-hover:underline'"
                        >
                            {{ tile.copy.title }}
                        </h3>
                        <p v-if="tile.copy.text" class="whitespace-pre-line">{{ tile.copy.text }}</p>
                        <span
                            v-if="tile.copy.button && (preview || tile.copy.href)"
                            class="mt-1 inline-flex items-center gap-2 font-semibold"
                            :class="
                                !tile.image && !tile.copy.text && !tile.copy.title
                                    ? 'self-center rounded-lg bg-brand-700 px-5 py-3 text-white group-hover:bg-brand-800'
                                    : 'text-brand-800 group-hover:underline'
                            "
                            >{{ tile.copy.button }} <Icon name="arrow-right" size="sm"
                        /></span>
                    </component>
                </div>
                <p
                    v-else-if="
                        preview &&
                        !(block.kind === 'columns' && (block.copy.title || block.copy.text || block.copy.button))
                    "
                    class="rounded-xl border border-dashed border-zinc-300 p-6 text-center text-sm text-zinc-600"
                >
                    {{
                        text(
                            'Nessun elemento visibile. Questa sezione verrà omessa.',
                            'No visible items. This section will be omitted.',
                        )
                    }}
                </p>
            </div>
        </section>
        <div v-if="!preview && emptyOn.length" :class="emptyOn.length === 1 ? emptyOn[0] : ''">
            <slot />
        </div>
    </div>
</template>

<style scoped>
.home-blocks {
    container: home / inline-size;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--store-gap, 1.5rem);
}
.tiles,
.products :deep(.store-product-grid) {
    display: grid;
    grid-template-columns: repeat(var(--columns), minmax(0, 1fr));
    gap: 1rem;
}
.wide-left {
    grid-template-columns: 2fr 1fr;
}
.wide-right {
    grid-template-columns: 1fr 2fr;
}
.carousel :deep(.store-product-grid) {
    display: flex;
    overflow-x: auto;
    scroll-snap-type: x mandatory;
    padding-bottom: 0.6rem;
}
.carousel :deep(.store-product-card) {
    flex: 0 0 calc((100% + 1rem) / var(--columns) - 1rem);
    scroll-snap-align: start;
}
@media (width >= 640px) {
    .home-blocks:not(.preview) > .mobile {
        display: none;
    }
}
@media (width < 640px) {
    .home-blocks:not(.preview) > .desktop {
        display: none;
    }
}
@container home (width < 900px) {
    .products {
        --columns: min(3, var(--grid-count, 3));
    }
}
@container home (width < 640px) {
    .tiles:not(.editorial),
    .products {
        --columns: min(2, var(--grid-count, 2));
    }
    .tiles.editorial {
        grid-template-columns: 1fr;
    }
    .products :deep(.store-product-label) {
        padding: 0.55rem;
    }
    .products :deep(.store-product-grid),
    .tiles {
        gap: 0.65rem;
    }
}
@container home (width < 330px) {
    .products {
        --columns: 1;
    }
}
</style>
