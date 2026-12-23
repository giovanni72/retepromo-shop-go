<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { Link } from '@inertiajs/vue3';

import Badge from '../Badge.vue';
import Icon from '../Icon.vue';
import { useAdminPermissions } from '../../composables/adminPermissions';
import { previewUrl } from '../../types/media';

const tr = useInterfaceLanguage(messagesIT);
export type TaxonomyRow = {
    id: number;
    name: string;
    slug: string;
    parent_id: number | null;
    sort_order: number;
    active: boolean;
    context: boolean;
    logo_key: string | null;
};

const props = defineProps<{
    children: Map<number | null, TaxonomyRow[]>;
    parent?: TaxonomyRow;
    depth?: number;
    directoryPath: string;
    querySuffix: string;
    category: boolean;
}>();
const can = useAdminPermissions();
</script>

<template>
    <ul
        :aria-label="
            parent
                ? tr('Sottocategorie di', 'Subcategories of') + ' ' + parent.name
                : category
                  ? tr('Categories')
                  : tr('Brands')
        "
        class="grid gap-2"
        :class="
            parent
                ? ['mt-2 border-l border-sabbia-300', (depth ?? 0) <= 5 && 'pl-2 sm:pl-4']
                : category
                  ? ''
                  : 'sm:grid-cols-2'
        "
    >
        <li v-for="row in children.get(parent?.id ?? null)" :key="row.id">
            <div
                class="flex flex-wrap items-center justify-between gap-2 rounded-lg border px-3 py-2.5"
                :class="row.context ? 'border-sabbia-300 bg-sabbia-200/30' : 'border-zinc-200 bg-white'"
            >
                <div class="flex min-w-0 items-center gap-2.5">
                    <div class="grid size-9 shrink-0 place-items-center rounded-md bg-sabbia-200/45 text-sabbia-900">
                        <img
                            v-if="row.logo_key && (!row.logo_key.startsWith('media:') || can('media.read'))"
                            :src="previewUrl(row.logo_key)"
                            alt=""
                            class="size-8 object-contain"
                            loading="lazy"
                        />
                        <Icon v-else :name="category ? 'folder' : 'tag'" size="sm" />
                    </div>
                    <div class="min-w-0">
                        <Link
                            :href="directoryPath + '/' + row.id + querySuffix"
                            class="font-semibold break-words text-brand-800 hover:underline"
                            >{{ row.name }}</Link
                        >
                        <p class="text-xs break-all text-zinc-600">{{ row.slug }}</p>
                    </div>
                </div>
                <div class="flex flex-wrap items-center gap-2 text-xs">
                    <span v-if="row.context" class="text-zinc-600">{{ tr('Parent') }}</span>
                    <span class="text-zinc-600">{{ tr('Position') }} {{ row.sort_order }}</span>
                    <Badge :variant="row.active ? 'cielo' : 'sabbia'">{{
                        row.active ? tr('Active') : tr('Inactive')
                    }}</Badge>
                </div>
            </div>
            <TaxonomyBranch v-if="children.has(row.id)" v-bind="props" :parent="row" :depth="(depth ?? 0) + 1" />
        </li>
    </ul>
</template>
