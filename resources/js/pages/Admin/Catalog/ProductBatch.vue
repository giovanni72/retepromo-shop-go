<script setup lang="ts">
import { Head, Link, setLayoutProps, useForm } from '@inertiajs/vue3';
import { computed, watch } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import { statuses, type Status } from '../../../types/catalog';

type SelectedProduct = { id: number; name: string; model: string; status: Status };
type Category = { id: number; path: string; active: boolean };
const props = defineProps<{
    preview: string;
    products: SelectedProduct[] | null;
    count: number;
    returnTo: string;
    categories: Category[] | null;
    selectionError: string;
}>();
setLayoutProps({ title: 'Azioni multiple' });

const form = useForm({
    preview: props.preview,
    status: '',
    category_id: null as number | null,
    remove_products: false,
    confirm: false,
});
const categories = computed(() => [
    { value: '', label: 'Mantieni la categoria' },
    ...(props.categories ?? []).map((row) => ({
        value: String(row.id),
        label: row.path + (row.active ? '' : ' (inattiva)'),
    })),
]);
const canApply = computed(() => Boolean(form.status || form.category_id || form.remove_products));
const error = computed(() => props.selectionError || Object.values(form.errors)[0]);
watch([() => form.status, () => form.category_id, () => form.remove_products], () => {
    form.confirm = false;
});

function chooseDeletion() {
    if (!form.remove_products) return;
    form.status = '';
    form.category_id = null;
}

function apply() {
    if (!canApply.value || !form.confirm || props.selectionError) return;
    form.transform(({ remove_products, ...input }) => ({ ...input, delete: remove_products })).put(
        '/admin/catalog/products/bulk',
        {
            preserveScroll: true,
            onError: () => {
                form.confirm = false;
            },
        },
    );
}
</script>

<template>
    <Head title="Azioni multiple" />
    <Link :href="returnTo" class="w-fit text-sm font-semibold text-brand-800 hover:underline">Torna ai prodotti</Link>
    <p v-if="error" role="alert" class="rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-800">
        {{ error }}
    </p>
    <div v-if="!selectionError" class="grid items-start gap-4 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.15fr)]">
        <Card title="Azioni da applicare">
            <form class="grid gap-4" @submit.prevent="apply">
                <label class="flex items-center gap-2 text-sm">
                    <input
                        v-model="form.remove_products"
                        type="checkbox"
                        class="accent-brand-800"
                        @change="chooseDeletion"
                    />
                    Elimina i prodotti
                </label>
                <div v-if="!form.remove_products" class="grid gap-3">
                    <FormSelect
                        id="batch-status"
                        v-model="form.status"
                        label="Imposta stato"
                        :options="[{ value: '', label: 'Mantieni lo stato' }, ...statuses]"
                    />
                    <FormSelect
                        id="batch-category"
                        label="Categoria primaria"
                        :options="categories"
                        :model-value="String(form.category_id ?? '')"
                        @update:model-value="form.category_id = Number($event) || null"
                    />
                </div>
                <p v-else class="text-sm text-zinc-700">L’eliminazione è definitiva e rimuove anche le varianti.</p>
                <label class="flex items-start gap-2 border-t border-zinc-200 pt-4 text-sm">
                    <input
                        v-model="form.confirm"
                        type="checkbox"
                        class="mt-1 accent-brand-800"
                        :disabled="!canApply || form.processing"
                        required
                    />
                    Confermo le azioni su tutta la selezione
                </label>
                <div class="flex flex-wrap items-center gap-3">
                    <Button type="submit" :disabled="!canApply || !form.confirm || form.processing">
                        Applica azioni
                    </Button>
                    <Link :href="returnTo" class="text-sm font-semibold text-brand-800 hover:underline">Annulla</Link>
                </div>
            </form>
        </Card>
        <Card :title="count === 1 ? '1 prodotto selezionato' : `${count} prodotti selezionati`">
            <ul
                class="max-h-96 divide-y divide-zinc-100 overflow-y-auto"
                aria-label="Prodotti selezionati"
                tabindex="0"
            >
                <li v-for="product in products" :key="product.id" class="flex flex-wrap items-center gap-2 py-2 pr-2">
                    <div class="min-w-0 flex-1">
                        <p class="break-words text-sm font-semibold">{{ product.name }}</p>
                        <p class="break-words text-xs text-zinc-600">{{ product.model }}</p>
                    </div>
                    <Badge :variant="product.status === 'published' ? 'cielo' : 'sabbia'">
                        {{ product.status === 'published' ? 'Pubblicato' : 'Bozza' }}
                    </Badge>
                </li>
            </ul>
        </Card>
    </div>
</template>
