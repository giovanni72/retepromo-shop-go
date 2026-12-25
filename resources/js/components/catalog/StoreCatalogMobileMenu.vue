<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';

import { Link } from '@inertiajs/vue3';
import { useId } from 'vue';

import { useStoreLanguage } from '../../composables/storeLanguage';
import MenuBranches from './MenuBranches.vue';
import Icon from '../Icon.vue';
import { useCatalogMenu } from './catalogMenu';

const tr = useInterfaceLanguage(messagesIT);
const { path } = useStoreLanguage();
const { groups, brandPage, groupHref, categoryHref, isCurrent, selected } = useCatalogMenu();
const accordion = useId();
</script>

<template>
    <ul class="grid divide-y divide-zinc-100" :aria-label="tr('Categories')">
        <template v-for="(group, index) in groups" :key="index"
            ><li v-if="!group.brands">
                <Link
                    v-if="!group.columns.length"
                    :href="groupHref(group)"
                    :aria-current="isCurrent(groupHref(group))"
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
                        <li v-if="!group.multiple">
                            <Link
                                :href="groupHref(group)"
                                :aria-current="isCurrent(groupHref(group))"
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
                            <MenuBranches
                                v-if="descendants.length"
                                :branches="descendants"
                                :href="categoryHref"
                                :current="isCurrent"
                            />
                        </li>
                    </ul>
                </details>
            </li>
            <li v-else>
                <Link
                    :href="path('/brands')"
                    :aria-current="brandPage ? 'page' : undefined"
                    class="flex min-h-11 items-center px-3 text-sm font-semibold text-zinc-800 aria-[current=page]:text-brand-800"
                >
                    {{ group.category.name || tr('Brands') }}
                </Link>
            </li></template
        >
    </ul>
</template>
