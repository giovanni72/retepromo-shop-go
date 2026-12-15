<script setup lang="ts">
import { Head, Link, setLayoutProps } from '@inertiajs/vue3';

import Badge from '../../../components/Badge.vue';
import Card from '../../../components/Card.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { useRegionalDate } from '../../../composables/regionalDate';
import { jobStates, type ImportJob } from '../../../types/catalog-import';
import type { Page } from '../../../types/catalog';

defineProps<{ jobs: Page<ImportJob> }>();
setLayoutProps({ title: 'Storico importazioni' });
const date = useRegionalDate();
const can = useAdminPermissions();
</script>

<template>
    <Head title="Storico importazioni" />
    <div class="flex flex-wrap gap-4 text-sm font-medium text-brand-800">
        <Link v-if="can('products.write')" href="/admin/catalog/products/import" class="hover:underline"
            >Importa prodotti</Link
        >
        <Link
            v-if="$page.props.koalaEnabled && can('categories.write', 'brands.write')"
            href="/admin/catalog/references/import/koala"
            class="hover:underline"
            >Importa categorie e marchi</Link
        >
    </div>
    <Card title="Lotti di importazione">
        <p v-if="!jobs.data.length" class="text-sm text-zinc-600">Nessun lotto disponibile.</p>
        <ul v-else class="divide-y divide-zinc-100">
            <li
                v-for="job in jobs.data"
                :key="job.id"
                class="flex flex-wrap items-center justify-between gap-3 py-3 text-sm"
            >
                <div>
                    <Link
                        :href="`/admin/catalog/products/import/jobs/${job.id}`"
                        class="font-semibold text-brand-800 hover:underline"
                    >
                        {{ job.source_label || job.source }} · Lotto {{ job.id }}
                    </Link>
                    <p class="mt-1 text-zinc-600">{{ date(job.updated_at) }}</p>
                </div>
                <Badge :variant="job.state === 'completed' ? 'cielo' : 'sabbia'">{{ jobStates[job.state] }}</Badge>
            </li>
        </ul>
        <CatalogPager :page="jobs" label="Pagine delle importazioni" />
    </Card>
</template>
