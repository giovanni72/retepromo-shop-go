<script setup lang="ts">
import { Head, Link, setLayoutProps } from '@inertiajs/vue3';

import Card from '../../../components/Card.vue';
import Icon from '../../../components/Icon.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import type { AttributeDefinition, Page } from '../../../types/catalog';

const props = defineProps<{
    kind: 'groups' | 'items';
    rows: Page<AttributeDefinition & { group_name: string; in_use: boolean }>;
    directoryPath: string;
    querySuffix: string;
    notice: string | null;
}>();
const groups = props.kind === 'groups';
const title = groups ? 'Gruppi di attributi' : 'Attributi del catalogo';
setLayoutProps({ title });
const can = useAdminPermissions();
</script>

<template>
    <Head :title="title" />
    <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex flex-wrap items-center gap-4 text-sm font-semibold text-brand-800">
            <Link href="/admin/catalog/products" class="hover:underline">Prodotti</Link>
            <Link
                :href="groups ? '/admin/catalog/attributes' : '/admin/catalog/attribute-groups'"
                class="hover:underline"
            >
                {{ groups ? 'Attributi' : 'Gruppi di attributi' }}
            </Link>
        </div>
        <Link
            v-if="can('products.write')"
            :href="directoryPath + '/new' + querySuffix"
            class="inline-flex min-h-11 items-center gap-2 rounded-lg bg-mare-600 px-4 font-semibold text-white hover:bg-mare-800"
        >
            <Icon name="plus" /> {{ groups ? 'Nuovo gruppo' : 'Nuovo attributo' }}
        </Link>
    </div>
    <p v-if="notice" role="status" class="rounded-lg border border-emerald-200 bg-emerald-50 p-3 text-emerald-900">
        {{ notice }}
    </p>
    <Card :title="title">
        <template #actions>
            <span class="text-sm tabular-nums text-zinc-600">
                {{ rows.total === 1 ? '1 voce' : rows.total + ' voci' }}
            </span>
        </template>
        <p v-if="!rows.data.length" class="py-4 text-sm text-zinc-600">
            {{ groups ? 'Nessun gruppo di attributi.' : 'Nessun attributo nel catalogo.' }}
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
                        class="font-semibold break-words text-brand-800 hover:underline"
                        >{{ entry.name }}</Link
                    >
                    <p v-if="!groups || entry.name_en" class="flex flex-wrap gap-x-3 text-sm text-zinc-600">
                        <span v-if="!groups">{{ entry.group_name }}</span>
                        <span v-if="entry.name_en" lang="en">{{ entry.name_en }}</span>
                    </p>
                </div>
                <div class="flex gap-3 text-xs text-zinc-600">
                    <span v-if="entry.in_use">In uso</span>
                    <span>Posizione {{ entry.sort_order }}</span>
                </div>
            </li>
        </ul>
        <nav
            v-if="rows.last_page > 1"
            aria-label="Paginazione attributi"
            class="mt-3 flex flex-wrap items-center justify-between gap-3 border-t border-zinc-200 pt-4 text-sm"
        >
            <Link
                v-if="rows.prev_page_url"
                :href="rows.prev_page_url"
                class="font-semibold text-brand-800 hover:underline"
                >Precedente</Link
            >
            <span>Pagina {{ rows.current_page }} di {{ rows.last_page }}</span>
            <Link
                v-if="rows.next_page_url"
                :href="rows.next_page_url"
                class="font-semibold text-brand-800 hover:underline"
                >Successiva</Link
            >
        </nav>
    </Card>
</template>
