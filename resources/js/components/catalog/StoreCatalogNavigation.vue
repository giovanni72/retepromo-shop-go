<script setup lang="ts">
import { Link, usePage } from '@inertiajs/vue3';
import { computed, onMounted, onUnmounted, useId, useTemplateRef, watch } from 'vue';

import { useStoreLanguage, withoutLanguage } from '../../composables/storeLanguage';
import type { CatalogFilters, TaxonomyChoice } from '../../types/catalog';
import Icon from '../Icon.vue';
import CatalogImage from './CatalogImage.vue';

type CategoryLink = TaxonomyChoice & { ancestors: string };
type CategoryColumn = { category: TaxonomyChoice; descendants: CategoryLink[] };
type CategoryGroup = { category: TaxonomyChoice; columns: CategoryColumn[] };

const page = usePage();
const { locale, text, path } = useStoreLanguage();
const menu = useTemplateRef<HTMLElement>('menu');
const categoryGroup = useId();
const current = computed(() => page.url.split(/[?#]/, 1)[0] || '/');
const local = computed(() => withoutLanguage(current.value));
const filters = computed(() => page.props.filters as CatalogFilters | undefined);
const activeCategory = computed(() => /^\/catalog\/([^/]+)$/.exec(local.value)?.[1] || filters.value?.category);
const brandPage = computed(() => local.value === '/brands' || local.value.startsWith('/brands/'));
const products = computed(() => local.value === '/products' && !activeCategory.value && !filters.value?.brand);
const brands = computed(() => page.props.catalogNavigation?.brands ?? []);
const groups = computed(() => {
    const result: CategoryGroup[] = [];
    const ancestors: string[] = [];
    let group: CategoryGroup | undefined;
    let column: CategoryColumn | undefined;
    for (const category of page.props.catalogNavigation?.categories ?? []) {
        ancestors.length = category.depth;
        if (category.depth === 0) {
            group = { category, columns: [] };
            result.push(group);
            column = undefined;
        } else if (category.depth === 1 && group) {
            column = { category, descendants: [] };
            group.columns.push(column);
        } else if (column) {
            column.descendants.push({ ...category, ancestors: ancestors.slice(2).join(' / ') });
        }
        ancestors.push(category.name);
    }
    return result;
});
const browsingCategory = computed(() => groups.value.some(selected));

function categoryHref(slug: string) {
    return path('/catalog/' + encodeURIComponent(slug));
}

function brandHref(slug: string) {
    return path('/brands/' + encodeURIComponent(slug));
}

function selected(group: CategoryGroup) {
    const slug = activeCategory.value;
    return (
        slug === group.category.slug ||
        group.columns.some(
            ({ category, descendants }) => category.slug === slug || descendants.some((item) => item.slug === slug),
        )
    );
}

function closePanels() {
    menu.value?.querySelectorAll<HTMLDetailsElement>('details[open]').forEach((panel) => (panel.open = false));
}

function closeOutside(event: PointerEvent) {
    if (event.target instanceof Node && !menu.value?.contains(event.target)) closePanels();
}

function followLink(event: MouseEvent) {
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    if (event.target instanceof Element && event.target.closest('a[href]')) closePanels();
}

function closeFocusedPanel(event: KeyboardEvent) {
    if (!(event.target instanceof HTMLElement)) return;
    const panel = event.target.closest<HTMLDetailsElement>('details[open]');
    if (!panel) return;
    event.stopPropagation();
    panel.open = false;
    panel.querySelector('summary')?.focus();
}

watch(() => page.url, closePanels);
onMounted(() => document.addEventListener('pointerdown', closeOutside));
onUnmounted(() => document.removeEventListener('pointerdown', closeOutside));
</script>

<template>
    <nav
        ref="menu"
        :aria-label="text('Navigazione catalogo', 'Catalogue navigation')"
        @click="followLink"
        @keydown.esc="closeFocusedPanel"
        class="border-t border-zinc-200/75 bg-white/70"
    >
        <div class="mx-auto flex max-w-6xl items-center gap-1 px-4 sm:px-6">
            <Link
                :href="path('/products')"
                :aria-current="products ? 'page' : undefined"
                class="inline-flex min-h-10 items-center rounded-md px-2.5 text-sm font-medium text-zinc-700 hover:bg-brand-50 hover:text-brand-900 aria-[current=page]:bg-brand-50 aria-[current=page]:text-brand-900"
            >
                {{ text('Tutti i prodotti', 'All products') }}
            </Link>
            <details v-if="groups.length" class="group/categories" name="store-header-controls">
                <summary
                    class="flex min-h-10 cursor-pointer list-none items-center gap-1.5 rounded-md px-2.5 text-sm hover:bg-brand-50 hover:text-brand-900 group-open/categories:bg-brand-50 [&::-webkit-details-marker]:hidden"
                    :class="browsingCategory ? 'font-semibold text-brand-900' : 'font-medium text-zinc-700'"
                >
                    {{ text('Categorie', 'Categories') }}
                    <Icon name="chevron-down" size="sm" class="group-open/categories:rotate-180" />
                </summary>
                <div
                    class="absolute inset-x-0 top-full max-h-[min(68dvh,34rem)] overflow-y-auto border-y border-zinc-200 bg-white shadow-lg"
                >
                    <ul class="mx-auto max-w-6xl divide-y divide-zinc-200 px-4 py-2 sm:px-6">
                        <li v-for="group in groups" :key="group.category.slug">
                            <Link
                                v-if="!group.columns.length"
                                :href="categoryHref(group.category.slug)"
                                :aria-current="current === categoryHref(group.category.slug) ? 'page' : undefined"
                                class="flex min-h-11 items-center rounded-md px-3 text-sm font-semibold text-zinc-800 hover:bg-brand-50 aria-[current=page]:text-brand-800"
                            >
                                {{ group.category.name }}
                            </Link>
                            <details v-else class="group/branch" :name="categoryGroup">
                                <summary
                                    class="flex min-h-11 cursor-pointer list-none items-center justify-between gap-3 rounded-md px-3 text-sm font-semibold hover:bg-brand-50 group-open/branch:bg-brand-50 [&::-webkit-details-marker]:hidden"
                                    :class="selected(group) ? 'text-brand-800' : 'text-zinc-800'"
                                >
                                    {{ group.category.name }}
                                    <Icon name="chevron-down" size="sm" class="shrink-0 group-open/branch:rotate-180" />
                                </summary>
                                <div class="grid gap-3 px-3 pt-2 pb-4">
                                    <Link
                                        :href="categoryHref(group.category.slug)"
                                        :aria-current="
                                            current === categoryHref(group.category.slug) ? 'page' : undefined
                                        "
                                        class="w-fit rounded-md py-2 text-sm font-semibold text-brand-800 underline-offset-4 hover:underline aria-[current=page]:underline"
                                    >
                                        {{ text('Tutti i prodotti in', 'All products in') }} {{ group.category.name }}
                                    </Link>
                                    <ul class="grid gap-x-6 gap-y-3 sm:grid-cols-2 lg:grid-cols-3">
                                        <li
                                            v-for="{ category, descendants } in group.columns"
                                            :key="category.slug"
                                            class="min-w-0 border-t border-zinc-200"
                                        >
                                            <Link
                                                :href="categoryHref(category.slug)"
                                                :aria-current="
                                                    current === categoryHref(category.slug) ? 'page' : undefined
                                                "
                                                class="block py-2 text-sm font-semibold wrap-anywhere text-zinc-900 hover:text-brand-800 hover:underline aria-[current=page]:text-brand-800"
                                            >
                                                {{ category.name }}
                                            </Link>
                                            <ul v-if="descendants.length" class="grid">
                                                <li v-for="item in descendants" :key="item.slug">
                                                    <Link
                                                        :href="categoryHref(item.slug)"
                                                        :aria-current="
                                                            current === categoryHref(item.slug) ? 'page' : undefined
                                                        "
                                                        class="block py-2 text-sm wrap-anywhere text-zinc-700 hover:text-brand-800 hover:underline aria-[current=page]:font-semibold aria-[current=page]:text-brand-800"
                                                    >
                                                        <span
                                                            v-if="item.ancestors"
                                                            class="block text-xs text-zinc-600"
                                                            >{{ item.ancestors }}</span
                                                        >
                                                        {{ item.name }}
                                                    </Link>
                                                </li>
                                            </ul>
                                        </li>
                                    </ul>
                                </div>
                            </details>
                        </li>
                    </ul>
                </div>
            </details>
            <details v-if="brands.length" class="group/brands" name="store-header-controls">
                <summary
                    class="flex min-h-10 cursor-pointer list-none items-center gap-1.5 rounded-md px-2.5 text-sm hover:bg-brand-50 hover:text-brand-900 group-open/brands:bg-brand-50 [&::-webkit-details-marker]:hidden"
                    :class="brandPage ? 'font-semibold text-brand-900' : 'font-medium text-zinc-700'"
                >
                    {{ text('Marchi', 'Brands') }}
                    <Icon name="chevron-down" size="sm" class="group-open/brands:rotate-180" />
                </summary>
                <div
                    class="absolute inset-x-0 top-full max-h-[min(68dvh,34rem)] overflow-y-auto border-y border-zinc-200 bg-white shadow-lg"
                >
                    <div class="mx-auto grid max-w-6xl gap-3 px-4 py-4 sm:px-6">
                        <Link
                            :href="path('/brands')"
                            :aria-current="current === path('/brands') ? 'page' : undefined"
                            class="w-fit px-2 py-1 text-sm font-semibold text-brand-800 underline-offset-4 hover:underline aria-[current=page]:underline"
                        >
                            {{ text('Tutti i marchi', 'All brands') }}
                        </Link>
                        <ul class="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-5">
                            <li v-for="brand in brands" :key="brand.slug" class="min-w-0">
                                <Link
                                    :href="brandHref(brand.slug)"
                                    :aria-current="current === brandHref(brand.slug) ? 'page' : undefined"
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
                                        {{ brand.name.match(/[\p{L}\p{N}]/u)?.[0]?.toLocaleUpperCase(locale) || '•' }}
                                    </span>
                                    <span class="min-w-0 wrap-anywhere">{{ brand.name }}</span>
                                </Link>
                            </li>
                        </ul>
                        <Link
                            v-if="page.props.catalogNavigation?.more_brands"
                            :href="path('/brands?page=2')"
                            class="w-fit px-2 py-1 text-sm font-semibold text-brand-800 underline-offset-4 hover:underline"
                        >
                            {{ text('Altri marchi', 'More brands') }}
                        </Link>
                    </div>
                </div>
            </details>
            <Link
                v-else
                :href="path('/brands')"
                :aria-current="brandPage ? 'page' : undefined"
                class="inline-flex min-h-10 items-center rounded-md px-2.5 text-sm font-medium text-zinc-700 hover:bg-brand-50 hover:text-brand-900 aria-[current=page]:bg-brand-50 aria-[current=page]:text-brand-900"
            >
                {{ text('Marchi', 'Brands') }}
            </Link>
        </div>
    </nav>
</template>
