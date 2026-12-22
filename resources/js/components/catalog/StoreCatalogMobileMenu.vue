<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';

import { Link } from '@inertiajs/vue3';
import { useId } from 'vue';

import { useStoreLanguage } from '../../composables/storeLanguage';
import Icon from '../Icon.vue';
import { useCatalogMenu } from './catalogMenu';

const tr = useInterfaceLanguage(messagesIT);
const { path } = useStoreLanguage();
const { groups, brandPage, categoryHref, isCurrent, selected } = useCatalogMenu();
const accordion = useId();
</script>

<template>
    <ul class="grid divide-y divide-zinc-100" :aria-label="tr('Categories')">
        <li v-for="group in groups" :key="group.category.slug">
            <Link
                v-if="!group.columns.length"
                :href="categoryHref(group.category.slug)"
                :aria-current="isCurrent(categoryHref(group.category.slug))"
                class="flex min-h-11 items-center px-3 text-sm font-semibold text-zinc-800 aria-[current=page]:text-brand-800"
            >
                {{ group.category.name }}
            </Link>
            <details v-else class="group/branch" :name="accordion">
                <summary
                    class="flex min-h-11 cursor-pointer list-none items-center justify-between gap-3 px-3 text-sm font-semibold [&::-webkit-details-marker]:hidden"
                    :class="selected(group) ? 'text-brand-800' : 'text-zinc-800'"
                >
                    {{ group.category.name }}
                    <Icon name="chevron-down" size="sm" class="shrink-0 group-open/branch:rotate-180" />
                </summary>
                <ul class="grid gap-1 px-3 pb-3">
                    <li>
                        <Link
                            :href="categoryHref(group.category.slug)"
                            :aria-current="isCurrent(categoryHref(group.category.slug))"
                            class="block py-2 text-sm font-semibold text-brand-800"
                        >
                            {{ tr('See all products') }} →
                        </Link>
                    </li>
                    <li v-for="{ category, descendants } in group.columns" :key="category.slug">
                        <Link
                            :href="categoryHref(category.slug)"
                            :aria-current="isCurrent(categoryHref(category.slug))"
                            class="block py-2 text-sm aria-[current=page]:text-brand-800"
                            :class="descendants.length ? 'font-semibold text-zinc-900' : 'text-zinc-700'"
                        >
                            {{ category.name }}
                        </Link>
                        <ul v-if="descendants.length" class="grid border-l border-zinc-200 pl-3">
                            <li v-for="item in descendants" :key="item.slug">
                                <Link
                                    :href="categoryHref(item.slug)"
                                    :aria-current="isCurrent(categoryHref(item.slug))"
                                    class="block py-1.5 text-sm text-zinc-600 aria-[current=page]:font-semibold aria-[current=page]:text-brand-800"
                                >
                                    <span v-if="item.ancestors" class="text-zinc-400">{{ item.ancestors }} / </span>
                                    {{ item.name }}
                                </Link>
                            </li>
                        </ul>
                    </li>
                </ul>
            </details>
        </li>
        <li>
            <Link
                :href="path('/brands')"
                :aria-current="brandPage ? 'page' : undefined"
                class="flex min-h-11 items-center px-3 text-sm font-semibold text-zinc-800 aria-[current=page]:text-brand-800"
            >
                {{ tr('Brands') }}
            </Link>
        </li>
    </ul>
</template>
