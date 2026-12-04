<script setup lang="ts">
import { Head, Link, setLayoutProps } from '@inertiajs/vue3';
import { computed, ref } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import { countryOptions } from '../../../types/checkout-methods';

const props = defineProps<{
    enabled: string[] | null;
    selected: string[] | null;
    countries: string[];
    revision: number;
    csrfToken: string;
    canWrite: boolean;
    issues: Record<string, string[]> | null;
    notice: string | null;
}>();
const path = '/admin/settings/countries';
setLayoutProps({ title: 'Paesi abilitati' });
const selected = ref([...(props.selected ?? [])]);
const destinations = countryOptions(props.countries);
const enabled = new Set(props.enabled ?? []);
const error = computed(() => props.issues?.fiscal_revision?.[0] ?? props.issues?.countries?.[0]);
</script>

<template>
    <Head title="Paesi abilitati" />
    <nav aria-label="Configurazione checkout" class="flex flex-wrap gap-4 text-sm font-semibold text-brand-800">
        <Link href="/admin/catalog/checkout-methods" class="hover:underline">Spedizioni e pagamenti</Link>
        <Link href="/admin/settings/shipping" class="hover:underline">Spedizioni</Link>
        <Link href="/admin/settings/payments" class="hover:underline">Pagamenti</Link>
    </nav>
    <p
        v-if="notice"
        role="status"
        class="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-3 text-emerald-900"
    >
        {{ notice }}
    </p>
    <div
        v-if="error"
        role="alert"
        class="grid gap-2 rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-900"
    >
        <p>{{ error }}</p>
        <a v-if="issues?.fiscal_revision" :href="path" class="w-fit font-semibold underline"
            >Riapri i paesi abilitati</a
        >
    </div>
    <Card title="Destinazioni per gli ordini">
        <form method="post" :action="path" class="grid gap-4">
            <input type="hidden" name="_method" value="PUT" />
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="fiscal_revision" :value="revision" />
            <div class="flex flex-wrap items-center justify-between gap-3">
                <p class="text-sm text-zinc-700">
                    {{ enabled.size === 1 ? '1 paese abilitato' : enabled.size + ' paesi abilitati' }}
                </p>
                <Button v-if="canWrite" type="submit" :disabled="!!issues?.fiscal_revision"
                    >Salva paesi abilitati</Button
                >
            </div>
            <fieldset
                :disabled="!canWrite || !!issues?.fiscal_revision"
                class="grid gap-2 sm:grid-cols-2 xl:grid-cols-3"
            >
                <legend class="sr-only">Paesi abilitati agli ordini</legend>
                <label
                    v-for="country in destinations"
                    :key="country.value"
                    class="flex items-center gap-2 rounded-lg border border-zinc-200 p-2.5 text-sm"
                >
                    <input
                        v-model="selected"
                        type="checkbox"
                        name="countries[]"
                        :value="country.value"
                        class="accent-brand-800"
                    />
                    <span class="grow">{{ country.label }}</span>
                    <Badge v-if="enabled.has(country.value)" variant="cielo">Abilitato</Badge>
                </label>
            </fieldset>
        </form>
    </Card>
</template>
