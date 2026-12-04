<script setup lang="ts">
import { Head, Link, setLayoutProps } from '@inertiajs/vue3';
import { computed, ref } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';
import Icon from '../../../components/Icon.vue';
import TaxonomyBranch, { type TaxonomyRow } from '../../../components/catalog/TaxonomyBranch.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import type { Page } from '../../../types/catalog';

const props = defineProps<{
    kind: 'categories' | 'brands';
    directoryPath: string;
    filters: { q: string; status: string };
    querySuffix: string;
    rows: Page<TaxonomyRow>;
    notice: string | null;
}>();
const category = computed(() => props.kind === 'categories');
const title = computed(() => (category.value ? 'Categorie' : 'Marchi'));
setLayoutProps({ title: title.value });
const can = useAdminPermissions();
const status = ref(props.filters.status);
const children = computed(() => {
    const groups = new Map<number | null, TaxonomyRow[]>();
    for (const row of props.rows.data) {
        const group = groups.get(row.parent_id);
        if (group) group.push(row);
        else groups.set(row.parent_id, [row]);
    }
    return groups;
});
</script>

<template>
    <Head :title="title" />
    <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex flex-wrap items-center gap-4 text-sm font-semibold text-brand-800">
            <Link v-if="can('products.read')" href="/admin/catalog/products" class="hover:underline">Prodotti</Link>
            <Link v-if="category && can('brands.read')" href="/admin/catalog/brands" class="hover:underline"
                >Marchi</Link
            >
            <Link v-if="!category && can('categories.read')" href="/admin/catalog/categories" class="hover:underline"
                >Categorie</Link
            >
            <Link
                v-if="can('categories.write', 'brands.write')"
                href="/admin/catalog/references/import/koala"
                class="hover:underline"
                >Importa da Koala</Link
            >
        </div>
        <Link
            v-if="can(kind + '.write')"
            :href="directoryPath + '/new' + querySuffix"
            class="inline-flex min-h-11 items-center gap-2 rounded-lg bg-mare-600 px-4 font-semibold text-white hover:bg-mare-800"
        >
            <Icon name="plus" /> {{ category ? 'Nuova categoria' : 'Nuovo marchio' }}
        </Link>
    </div>
    <p
        v-if="notice"
        role="status"
        class="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-3 text-emerald-900"
    >
        {{ notice }}
    </p>
    <Card>
        <form
            method="get"
            :action="directoryPath"
            role="search"
            class="grid items-end gap-3 sm:grid-cols-[minmax(12rem,2fr)_minmax(9rem,1fr)_auto]"
        >
            <FormInput id="taxonomy-q" label="Nome o slug" name="q" type="search" :value="filters.q" maxlength="120" />
            <FormSelect
                id="taxonomy-status"
                v-model="status"
                name="status"
                label="Stato"
                :options="[
                    { value: '', label: 'Tutti' },
                    { value: 'active', label: 'Attivi' },
                    { value: 'inactive', label: 'Disattivati' },
                ]"
            />
            <div class="flex min-h-11 items-center gap-3">
                <Button type="submit">Filtra</Button>
                <Link :href="directoryPath" class="text-sm font-semibold text-brand-800 hover:underline">Azzera</Link>
            </div>
        </form>
    </Card>
    <Card :title="category ? 'Categorie del catalogo' : 'Marchi del catalogo'">
        <template #actions>
            <span class="text-sm tabular-nums text-zinc-600">
                {{ rows.total === 1 ? '1 risultato' : rows.total + ' risultati' }}
            </span>
        </template>
        <p v-if="!rows.data.length" class="py-4 text-sm text-zinc-600">Nessun risultato.</p>
        <template v-else>
            <p v-if="rows.data.some((row) => row.context)" class="mb-3 text-sm text-zinc-600">
                Le categorie contrassegnate come antenate aiutano a riconoscere il ramo e non sono conteggiate.
            </p>
            <TaxonomyBranch
                :children="children"
                :directory-path="directoryPath"
                :query-suffix="querySuffix"
                :category="category"
            />
        </template>
        <nav
            v-if="rows.last_page > 1"
            :aria-label="'Pagine ' + title.toLowerCase()"
            class="mt-4 flex flex-wrap items-center justify-between gap-3 border-t border-zinc-200 pt-4 text-sm"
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
