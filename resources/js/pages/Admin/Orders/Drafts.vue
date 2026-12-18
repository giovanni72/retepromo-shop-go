<script setup lang="ts">
import { useRegionalDate } from '../../../composables/regionalDate';
import { Head, Link, useForm } from '@inertiajs/vue3';
import PageHeader from '../../../components/PageHeader.vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import type { Page } from '../../../types/catalog';

defineProps<{
    drafts: Page<{ id: number; order_id: number | null; email: string; updated_at: string }>;
    csrfToken: string;
}>();
const create = useForm({});
const regionalDate = useRegionalDate();
</script>
<template>
    <Head title="Bozze ordini" />
    <PageHeader
        title="Bozze ordini"
        back-href="/admin/orders"
        back-label="Ordini"
        description="Ordini manuali e revisioni non ancora confermati."
    >
        <template #actions>
            <form action="/admin/orders/drafts" method="post" @submit.prevent="create.post('/admin/orders/drafts')">
                <input type="hidden" name="_token" :value="csrfToken" />
                <Button type="submit" icon="plus" :disabled="create.processing">Nuovo ordine</Button>
            </form>
        </template>
    </PageHeader>
    <Card title="Bozze aperte" icon="document">
        <p v-if="!drafts.data.length" class="text-sm text-zinc-600">Nessuna bozza aperta.</p>
        <ul v-else class="divide-y divide-zinc-100">
            <li v-for="draft in drafts.data" :key="draft.id" class="flex flex-wrap justify-between gap-2 py-3 text-sm">
                <div>
                    <Link
                        :href="'/admin/orders/drafts/' + draft.id"
                        class="font-semibold text-mare-800 hover:underline"
                    >
                        {{ draft.order_id ? 'Revisione ordine #' + draft.order_id : 'Bozza #' + draft.id }}
                    </Link>
                    <p v-if="draft.email">{{ draft.email }}</p>
                </div>
                <p>{{ regionalDate(draft.updated_at) }}</p>
            </li>
        </ul>
        <CatalogPager :page="drafts" label="Pagine bozze" />
    </Card>
</template>
