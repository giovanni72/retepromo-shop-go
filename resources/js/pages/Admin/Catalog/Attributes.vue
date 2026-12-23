<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminCatalog.json';

import ButtonLink from '../../../components/ButtonLink.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import { Head, Link } from '@inertiajs/vue3';
import PageNav from '../../../components/PageNav.vue';
import PageNotices from '../../../components/PageNotices.vue';
import PageHeader from '../../../components/PageHeader.vue';

import Card from '../../../components/Card.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import type { AttributeDefinition, Page } from '../../../types/catalog';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    kind: 'groups' | 'items';
    rows: Page<AttributeDefinition & { group_name: string; in_use: boolean }>;
    directoryPath: string;
    querySuffix: string;
    notice: string | null;
}>();
const groups = props.kind === 'groups';
const title = groups ? tr('Groups of attributes') : tr('Catalogue fees');
const can = useAdminPermissions();
</script>

<template>
    <Head :title="title" />
    <PageHeader
        :title="title"
        :description="
            tr('Technical specifications of the products, collected in groups and shown in the product sheet.')
        "
    >
        <template #actions>
            <ButtonLink v-if="can('products.write')" :href="directoryPath + '/new' + querySuffix" icon="plus">
                {{ groups ? tr('New group') : tr('New attribute') }}
            </ButtonLink>
        </template>
        <template #nav>
            <PageNav
                :label="tr('Attributes')"
                :items="[
                    { label: tr('Attributi', 'Attributes'), href: '/admin/catalog/attributes' },
                    { label: tr('Gruppi di attributi', 'Attribute groups'), href: '/admin/catalog/attribute-groups' },
                ]"
            />
        </template>
    </PageHeader>
    <PageNotices :notice="notice" />
    <Card :title="title" icon="box">
        <template #actions>
            <span class="text-sm tabular-nums text-zinc-600">
                {{ rows.total === 1 ? tr('1 item') : rows.total + ' voci' }}
            </span>
        </template>
        <p v-if="!rows.data.length" class="py-4 text-sm text-zinc-600">
            {{ groups ? tr('No group of attributes.') : tr('No attribute in the catalogue.') }}
        </p>
        <ul v-else class="divide-y divide-zinc-100">
            <li
                v-for="entry in rows.data"
                :key="entry.id"
                class="flex flex-wrap items-center justify-between gap-3 py-3"
            >
                <div class="grid min-w-0 gap-1">
                    <Link
                        :href="directoryPath + '/' + entry.id + querySuffix"
                        class="font-semibold break-words text-mare-800 hover:underline"
                        >{{ entry.name }}</Link
                    >
                    <p v-if="!groups || entry.name_en" class="flex flex-wrap gap-x-3 text-sm text-zinc-600">
                        <span v-if="!groups">{{ entry.group_name }}</span>
                        <span v-if="entry.name_en" lang="en">{{ entry.name_en }}</span>
                    </p>
                </div>
                <div class="flex gap-3 text-xs text-zinc-600">
                    <span v-if="entry.in_use">{{ tr('In use') }}</span>
                    <span>{{ tr('Position') }} {{ entry.sort_order }}</span>
                </div>
            </li>
        </ul>
        <CatalogPager v-if="rows.last_page > 1" :page="rows" :label="tr('Page attributes')" :preserve-scroll="false" />
    </Card>
</template>
