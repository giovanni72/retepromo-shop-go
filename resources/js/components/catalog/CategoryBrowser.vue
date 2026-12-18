<script setup lang="ts">
import { Link } from '@inertiajs/vue3';
import { computed } from 'vue';

import CatalogImage from './CatalogImage.vue';
import { useCatalogMenu } from './catalogMenu';
import Icon from '../Icon.vue';
import { useStoreLanguage } from '../../composables/storeLanguage';
import type { TaxonomyChoice } from '../../types/catalog';

const visible = 12;
const props = defineProps<{ title: string; items: TaxonomyChoice[]; categories: TaxonomyChoice[] }>();
const { text } = useStoreLanguage();
const { photos, categoryHref } = useCatalogMenu();

const counts = computed(() => {
    const result = new Map<string, number>();
    for (const { parent_slug: parent } of props.categories) {
        if (parent) result.set(parent, (result.get(parent) ?? 0) + 1);
    }
    return result;
});
// One category hidden behind "show more" would take as much room as showing it.
const groups = computed(() => {
    const split = props.items.length > visible + 1 ? visible : props.items.length;
    return { first: props.items.slice(0, split), rest: props.items.slice(split) };
});
</script>

<template>
    <section class="grid gap-3" aria-labelledby="category-browser">
        <h2 id="category-browser" class="text-base font-semibold text-zinc-900">{{ title }}</h2>
        <template v-for="(group, name) in groups" :key="name">
            <component :is="name === 'rest' ? 'details' : 'div'" v-if="group.length" class="group/more">
                <summary
                    v-if="name === 'rest'"
                    class="flex w-fit cursor-pointer list-none items-center gap-1.5 rounded text-sm font-medium text-brand-800 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-600 [&::-webkit-details-marker]:hidden"
                >
                    <span class="group-open/more:hidden">
                        {{ text(`Mostra altre ${group.length}`, `Show ${group.length} more`) }}
                    </span>
                    <span class="hidden group-open/more:inline">{{ text('Mostra meno', 'Show less') }}</span>
                    <Icon name="chevron-down" size="sm" class="transition-transform group-open/more:rotate-180" />
                </summary>
                <ul class="grid grid-cols-2 gap-2.5 sm:grid-cols-3 lg:grid-cols-6" :class="{ 'mt-3': name === 'rest' }">
                    <li v-for="item in group" :key="item.slug" class="min-w-0">
                        <Link
                            :href="categoryHref(item.slug)"
                            class="group/tile surface-frame flex h-full min-h-14 items-center gap-2.5 px-3.5 py-2.5 transition-colors hover:border-brand-500 hover:bg-brand-50/60 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-600"
                        >
                            <CatalogImage
                                v-if="photos[item.slug]"
                                :url="photos[item.slug]!.image"
                                :photo="photos[item.slug]!.photo"
                                slot-size="compactBrand"
                                alt=""
                                class="size-9 shrink-0 object-contain"
                                loading="lazy"
                                decoding="async"
                            />
                            <span class="grid min-w-0 grow">
                                <span
                                    class="text-sm leading-snug font-semibold wrap-anywhere text-zinc-900 group-hover/tile:text-brand-800"
                                    >{{ item.name }}</span
                                >
                                <span v-if="counts.get(item.slug)" class="text-xs text-zinc-600">
                                    {{ counts.get(item.slug) }}
                                    {{
                                        counts.get(item.slug) === 1
                                            ? text('categoria', 'category')
                                            : text('categorie', 'categories')
                                    }}
                                </span>
                            </span>
                            <Icon
                                name="chevron-down"
                                size="sm"
                                class="-rotate-90 text-zinc-400 group-hover/tile:text-brand-800"
                            />
                        </Link>
                    </li>
                </ul>
            </component>
        </template>
    </section>
</template>
