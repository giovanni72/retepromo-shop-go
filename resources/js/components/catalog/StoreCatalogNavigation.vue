<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';

import { Link, usePage } from '@inertiajs/vue3';
import { ref, onMounted, onUnmounted, useTemplateRef, watch } from 'vue';

import { useStoreLanguage } from '../../composables/storeLanguage';
import MenuBranches from './MenuBranches.vue';
import Icon from '../Icon.vue';
import CatalogImage from './CatalogImage.vue';
import { type CategoryGroup, useCatalogMenu } from './catalogMenu';

const tr = useInterfaceLanguage(messagesIT);
const page = usePage();
const { locale, path } = useStoreLanguage();
const { groups, brands, moreBrands, photos, brandPage, groupHref, categoryHref, brandHref, isCurrent, selected } =
    useCatalogMenu();
const compact = ref(false);
const bar = useTemplateRef<HTMLElement>('bar');
let resize: ResizeObserver | undefined;
onMounted(() => {
    resize = new ResizeObserver(() => {
        const row = bar.value;
        if (!row) return;
        compact.value = row.offsetHeight > 44 || row.scrollWidth > row.clientWidth;
        if (compact.value) closePanels();
    });
    if (bar.value) resize.observe(bar.value);
});
onUnmounted(() => resize?.disconnect());
const menu = useTemplateRef<HTMLElement>('menu');
let opening: ReturnType<typeof setTimeout> | undefined;
let closing: ReturnType<typeof setTimeout> | undefined;

function hasPhotos(group: CategoryGroup) {
    return group.columns.some(({ category }) => photos.value[category.slug]);
}

function cancelOpen() {
    clearTimeout(opening);
}

function closePanels() {
    cancelOpen();
    menu.value?.querySelectorAll<HTMLDetailsElement>('details[open]').forEach((panel) => (panel.open = false));
}

function cancelClose() {
    clearTimeout(closing);
}

function hoverOpen(event: PointerEvent) {
    if (event.pointerType !== 'mouse') return;
    cancelClose();
    const panel = (event.currentTarget as HTMLElement).querySelector('details');
    cancelOpen();
    if (panel) opening = setTimeout(() => (panel.open = true), 350);
    else closePanels();
}

function hoverLeave(event: PointerEvent) {
    if (event.pointerType !== 'mouse') return;
    closing = setTimeout(closePanels, 200);
}

// A mouse user has already opened the panel by hovering: a click on the label must not close it.
function keepHoverPanel(event: MouseEvent) {
    cancelOpen();
    if (event.detail > 0 && (event.currentTarget as HTMLElement).parentElement?.hasAttribute('open')) {
        event.preventDefault();
    }
}

function closeOutside(event: PointerEvent) {
    if (event.target instanceof Node && !menu.value?.contains(event.target)) closePanels();
}

function followLink(event: MouseEvent) {
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    if (event.target instanceof Element && event.target.closest('a[href]')) closePanels();
}

function closeFocusedPanel(event: KeyboardEvent) {
    cancelOpen();
    if (!(event.target instanceof HTMLElement)) return;
    const panel = event.target.closest<HTMLDetailsElement>('details[open]');
    if (!panel) return;
    event.stopPropagation();
    panel.open = false;
    panel.querySelector('summary')?.focus();
}

watch(() => page.url, closePanels);
onMounted(() => document.addEventListener('pointerdown', closeOutside));
onUnmounted(() => {
    cancelOpen();
    clearTimeout(closing);
    document.removeEventListener('pointerdown', closeOutside);
});
</script>

<template>
    <nav
        ref="menu"
        :class="{ 'catalog-compact': compact }"
        :aria-label="tr('Catalogue navigation')"
        class="hidden border-t border-zinc-200/75 bg-white/70 md:block"
        @click="followLink"
        @keydown.esc="closeFocusedPanel"
        @pointerleave="hoverLeave"
        @pointerenter="cancelClose"
    >
        <ul
            ref="bar"
            class="mx-auto flex max-w-storefront flex-wrap whitespace-nowrap items-center gap-x-1 px-4 sm:px-6"
        >
            <template v-for="(group, index) in groups" :key="index"
                ><li v-if="!group.brands" @pointerenter="hoverOpen" @pointerleave="cancelOpen">
                    <Link
                        v-if="!group.columns.length"
                        :href="groupHref(group)"
                        :aria-current="isCurrent(groupHref(group))"
                        class="store-menu-item"
                        :class="selected(group) ? 'text-brand-800' : 'text-zinc-700'"
                    >
                        {{ group.category.name }}
                    </Link>
                    <details v-else class="group/panel" name="store-header-controls">
                        <summary
                            class="store-menu-item cursor-pointer list-none group-open/panel:bg-brand-50 group-open/panel:text-brand-800 [&::-webkit-details-marker]:hidden"
                            :class="selected(group) ? 'text-brand-800' : 'text-zinc-700'"
                            @click="keepHoverPanel"
                        >
                            {{ group.category.name }}
                            <Icon name="chevron-down" size="sm" class="group-open/panel:rotate-180" />
                        </summary>
                        <div class="store-mega-panel whitespace-normal">
                            <div class="mx-auto grid max-w-storefront gap-5 px-4 py-6 sm:px-6">
                                <header
                                    class="flex flex-wrap items-center gap-x-3 gap-y-2 border-b border-zinc-200 pb-4"
                                >
                                    <h2 class="text-xl font-semibold text-zinc-900">{{ group.category.name }}</h2>
                                    <span
                                        class="rounded-full bg-zinc-100 px-2.5 py-0.5 text-xs font-medium text-zinc-600"
                                    >
                                        {{ group.columns.length }}
                                        {{ group.columns.length === 1 ? tr('category') : tr('categories') }}
                                    </span>
                                    <Link
                                        v-if="!group.multiple"
                                        :href="groupHref(group)"
                                        :aria-current="isCurrent(groupHref(group))"
                                        class="ml-auto text-sm font-semibold text-brand-800 underline-offset-4 hover:underline"
                                    >
                                        {{ tr('See all products') }} →
                                    </Link>
                                </header>
                                <ul v-if="group.nested" class="grid items-start gap-x-8 sm:grid-cols-2 lg:grid-cols-4">
                                    <li
                                        v-for="{ category, descendants } in group.columns"
                                        :key="category.slug"
                                        class="mb-6 break-inside-avoid"
                                    >
                                        <Link
                                            :href="categoryHref(category.slug)"
                                            :aria-current="isCurrent(categoryHref(category.slug))"
                                            class="block border-b border-zinc-200 pb-2 text-xs font-bold tracking-wide text-zinc-900 uppercase hover:text-brand-800 aria-[current=page]:text-brand-800"
                                        >
                                            {{ category.name }}
                                        </Link>
                                        <MenuBranches
                                            v-if="descendants.length"
                                            :branches="descendants"
                                            :href="categoryHref"
                                            :current="isCurrent"
                                        />
                                    </li>
                                </ul>
                                <ul v-else-if="hasPhotos(group)" class="grid grid-cols-3 gap-3 lg:grid-cols-6">
                                    <li v-for="{ category } in group.columns" :key="category.slug" class="min-w-0">
                                        <Link
                                            :href="categoryHref(category.slug)"
                                            :aria-current="isCurrent(categoryHref(category.slug))"
                                            class="group/tile flex h-full flex-col overflow-hidden rounded-xl border border-zinc-200 bg-white transition-colors hover:border-brand-500 aria-[current=page]:border-brand-500"
                                        >
                                            <span class="grid aspect-square place-items-center bg-white p-3">
                                                <CatalogImage
                                                    v-if="photos[category.slug]"
                                                    :url="photos[category.slug].image"
                                                    :photo="photos[category.slug].photo"
                                                    slot-size="preview"
                                                    alt=""
                                                    class="size-full object-contain transition-transform group-hover/tile:scale-105"
                                                    loading="lazy"
                                                    decoding="async"
                                                />
                                                <Icon v-else name="image" class="text-zinc-300" />
                                            </span>
                                            <span
                                                class="px-3 pb-3 text-sm font-semibold wrap-anywhere text-zinc-800 group-hover/tile:text-brand-800"
                                            >
                                                {{ category.name }}
                                            </span>
                                        </Link>
                                    </li>
                                </ul>
                                <ul v-else class="gap-x-8 sm:columns-2 lg:columns-4">
                                    <li
                                        v-for="{ category } in group.columns"
                                        :key="category.slug"
                                        class="break-inside-avoid"
                                    >
                                        <Link
                                            :href="categoryHref(category.slug)"
                                            :aria-current="isCurrent(categoryHref(category.slug))"
                                            class="block py-1.5 text-sm text-zinc-700 hover:text-brand-800 aria-[current=page]:font-semibold aria-[current=page]:text-brand-800"
                                        >
                                            {{ category.name }}
                                        </Link>
                                    </li>
                                </ul>
                            </div>
                        </div>
                    </details>
                </li>
                <li v-else @pointerenter="hoverOpen" @pointerleave="cancelOpen">
                    <details v-if="brands.length" class="group/panel" name="store-header-controls">
                        <summary
                            class="store-menu-item cursor-pointer list-none group-open/panel:bg-brand-50 group-open/panel:text-brand-800 [&::-webkit-details-marker]:hidden"
                            :class="brandPage ? 'text-brand-800' : 'text-zinc-700'"
                            @click="keepHoverPanel"
                        >
                            {{ group.category.name || tr('Brands') }}
                            <Icon name="chevron-down" size="sm" class="group-open/panel:rotate-180" />
                        </summary>
                        <div class="store-mega-panel whitespace-normal">
                            <div class="mx-auto grid max-w-storefront gap-5 px-4 py-6 sm:px-6">
                                <header
                                    class="flex flex-wrap items-center gap-x-3 gap-y-2 border-b border-zinc-200 pb-4"
                                >
                                    <h2 class="text-xl font-semibold text-zinc-900">
                                        {{ group.category.name || tr('Brands') }}
                                    </h2>
                                    <Link
                                        :href="path('/brands')"
                                        :aria-current="isCurrent(path('/brands'))"
                                        class="ml-auto text-sm font-semibold text-brand-800 underline-offset-4 hover:underline"
                                    >
                                        {{ tr('All brands') }} →
                                    </Link>
                                </header>
                                <ul class="grid grid-cols-3 gap-2 lg:grid-cols-5">
                                    <li v-for="brand in brands" :key="brand.slug" class="min-w-0">
                                        <Link
                                            :href="brandHref(brand.slug)"
                                            :aria-current="isCurrent(brandHref(brand.slug))"
                                            class="flex h-full min-h-12 items-center gap-2 rounded-md border border-zinc-200 px-2 py-1.5 text-sm font-medium text-zinc-800 hover:border-brand-500 hover:bg-brand-50 aria-[current=page]:border-brand-500 aria-[current=page]:bg-brand-50"
                                        >
                                            <CatalogImage
                                                v-if="brand.logo"
                                                :url="brand.logo"
                                                :photo="brand.logo_photo"
                                                slot-size="compactBrand"
                                                class="h-8 w-14 shrink-0 object-scale-down"
                                                loading="lazy"
                                                decoding="async"
                                                alt=""
                                            />
                                            <span
                                                v-else
                                                aria-hidden="true"
                                                class="grid size-8 shrink-0 place-items-center rounded bg-brand-50 font-semibold text-brand-800"
                                            >
                                                {{
                                                    brand.name.match(/[\p{L}\p{N}]/u)?.[0]?.toLocaleUpperCase(locale) ||
                                                    '•'
                                                }}
                                            </span>
                                            <span class="min-w-0 wrap-anywhere">{{ brand.name }}</span>
                                        </Link>
                                    </li>
                                </ul>
                                <Link
                                    v-if="moreBrands"
                                    :href="path('/brands?page=2')"
                                    class="w-fit text-sm font-semibold text-brand-800 underline-offset-4 hover:underline"
                                >
                                    {{ tr('More brands') }}
                                </Link>
                            </div>
                        </div>
                    </details>
                    <Link
                        v-else
                        :href="path('/brands')"
                        :aria-current="brandPage ? 'page' : undefined"
                        class="store-menu-item"
                        :class="brandPage ? 'text-brand-800' : 'text-zinc-700'"
                    >
                        {{ group.category.name || tr('Brands') }}
                    </Link>
                </li></template
            >
        </ul>
    </nav>
</template>
