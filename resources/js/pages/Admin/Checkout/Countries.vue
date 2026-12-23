<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminPanel.json';

import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head } from '@inertiajs/vue3';
import PageNotices from '../../../components/PageNotices.vue';
import PageHeader from '../../../components/PageHeader.vue';
import { computed, ref } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import { countryOptions } from '../../../types/checkout-methods';

const tr = useInterfaceLanguage(messagesIT);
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
const selected = ref([...(props.selected ?? [])]);
const destinations = countryOptions(props.countries);
const enabled = new Set(props.enabled ?? []);
const error = computed(() => props.issues?.fiscal_revision?.[0] ?? props.issues?.countries?.[0]);
</script>

<template>
    <Head :title="tr('Enabled countries')" />
    <PageHeader
        :title="tr('Enabled countries')"
        :description="tr('Countries in which the store accepts orders and sends.')"
        back-href="/admin/settings?section=checkout"
        :back-label="tr('Impostazioni checkout', 'Checkout settings')"
    />
    <PageNotices
        :notice="notice"
        :stale="issues?.fiscal_revision ? error : null"
        :reload-href="path"
        :reload-label="tr('Riapri i paesi abilitati', 'Reopen enabled countries')"
        :error="issues?.fiscal_revision ? null : error"
    />
    <Card :title="tr('Destinations for orders')" icon="layers">
        <form method="post" :action="path" class="grid gap-4">
            <input type="hidden" name="_method" value="PUT" />
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="fiscal_revision" :value="revision" />
            <div class="flex flex-wrap items-center justify-between gap-3">
                <p class="text-sm text-zinc-700">
                    {{ enabled.size === 1 ? tr('1 country enabled') : enabled.size + ' paesi abilitati' }}
                </p>
                <Button v-if="canWrite" type="submit" :disabled="!!issues?.fiscal_revision">{{
                    tr('Save Enabled Countries')
                }}</Button>
            </div>
            <fieldset
                :disabled="!canWrite || !!issues?.fiscal_revision"
                class="grid gap-2 sm:grid-cols-2 xl:grid-cols-3"
            >
                <legend class="sr-only">{{ tr('Order-enabled countries') }}</legend>
                <label
                    v-for="country in destinations"
                    :key="country.value"
                    class="flex items-center gap-2 rounded-lg border border-zinc-200 p-2.5 text-sm"
                >
                    <FormCheckbox v-model="selected" name="countries[]" :value="country.value" />
                    <span class="grow">{{ country.label }}</span>
                    <Badge v-if="enabled.has(country.value)" variant="cielo">{{ tr('Enabled') }}</Badge>
                </label>
            </fieldset>
        </form>
    </Card>
</template>
