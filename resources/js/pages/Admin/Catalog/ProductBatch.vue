<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminCatalog.json';

import { useAdminPermissions } from '../../../composables/adminPermissions';
const allowed = useAdminPermissions();
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head, Link, useForm } from '@inertiajs/vue3';
import PageNotices from '../../../components/PageNotices.vue';
import PageHeader from '../../../components/PageHeader.vue';
import { computed, watch } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import { statuses, type Status } from '../../../types/catalog';

const tr = useInterfaceLanguage(messagesIT);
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

const form = useForm({
    preview: props.preview,
    status: '',
    category_id: null as number | null,
    remove_products: false,
    confirm: false,
});
const categories = computed(() => [
    { value: '', label: tr('Keep the category') },
    ...(props.categories ?? []).map((row) => ({
        value: String(row.id),
        label: row.path + (row.active ? '' : ' (' + tr('inattiva', 'inactive category') + ')'),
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
    <Head :title="tr('Multiple Actions')" />
    <PageHeader
        :title="tr('Multiple Actions')"
        :back-href="returnTo"
        :back-label="tr('Prodotti', 'Products')"
        :description="tr('Change status and category, or delete, all products selected at once.')"
    />
    <PageNotices :error="error" />
    <div v-if="!selectionError" class="grid items-start gap-4 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.15fr)]">
        <Card :title="tr('Actions to be applied')" icon="sliders">
            <form class="grid gap-4" @submit.prevent="apply">
                <label v-if="allowed('products.delete')" class="flex items-center gap-2 text-sm">
                    <FormCheckbox v-model="form.remove_products" @change="chooseDeletion" />
                    {{ tr('Delete products') }}
                </label>
                <div v-if="!form.remove_products" class="grid gap-3">
                    <FormSelect
                        id="batch-status"
                        v-model="form.status"
                        :label="tr('Setting up')"
                        :options="[{ value: '', label: tr('Mantieni lo stato', 'Keep the status') }, ...statuses]"
                    />
                    <FormSelect
                        id="batch-category"
                        :label="tr('Primary category')"
                        :options="categories"
                        :model-value="String(form.category_id ?? '')"
                        @update:model-value="form.category_id = Number($event) || null"
                    />
                </div>
                <p v-else class="text-sm text-zinc-700">
                    {{ tr('The elimination is definitive and also removes variants.') }}
                </p>
                <label class="flex items-start gap-2 border-t border-zinc-200 pt-4 text-sm">
                    <FormCheckbox
                        v-model="form.confirm"
                        class="mt-1"
                        :disabled="!canApply || form.processing"
                        required
                    />
                    {{ tr('I confirm the actions on the whole selection') }}
                </label>
                <div class="flex flex-wrap items-center gap-3">
                    <Button type="submit" :disabled="!canApply || !form.confirm || form.processing">
                        {{ tr('Apply actions') }}
                    </Button>
                    <Link :href="returnTo" class="text-sm font-semibold text-mare-800 hover:underline">{{
                        tr('Cancel')
                    }}</Link>
                </div>
            </form>
        </Card>
        <Card
            :title="
                count === 1
                    ? tr('1 selected product')
                    : tr(':a prodotti selezionati', ':a products selected', { a: count })
            "
            icon="box"
        >
            <ul
                class="max-h-96 divide-y divide-zinc-100 overflow-y-auto"
                :aria-label="tr('Selected products')"
                tabindex="0"
            >
                <li v-for="product in products" :key="product.id" class="flex flex-wrap items-center gap-2 py-2 pr-2">
                    <div class="min-w-0 flex-1">
                        <p class="break-words text-sm font-semibold">{{ product.name }}</p>
                        <p class="break-words text-xs text-zinc-600">{{ product.model }}</p>
                    </div>
                    <Badge :variant="product.status === 'published' ? 'cielo' : 'sabbia'">
                        {{ product.status === 'published' ? tr('Published') : tr('Draft') }}
                    </Badge>
                </li>
            </ul>
        </Card>
    </div>
</template>
