<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminCatalog.json';

import { useAdminPermissions } from '../../../composables/adminPermissions';
import { Head, Link, useForm } from '@inertiajs/vue3';
import ButtonLink from '../../../components/ButtonLink.vue';
import PageHeader from '../../../components/PageHeader.vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormTextarea from '../../../components/FormTextarea.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import type { CatalogOption, Page } from '../../../types/catalog';

const tr = useInterfaceLanguage(messagesIT);
defineProps<{ options: Page<CatalogOption & { name_en: string }> }>();
const path = '/admin/catalog/options';
const form = useForm({ name: '', name_en: '', sort_order: 0 as number | null, values: '' });

function create() {
    form.transform((data) => ({
        ...data,
        values: data.values
            .split('\n')
            .map((value) => value.trim())
            .filter(Boolean),
    })).post(path, { preserveScroll: true, onSuccess: () => form.reset() });
}
const allowed = useAdminPermissions();
const canWrite = () => allowed('products.write');
</script>

<template>
    <Head :title="tr('Product options')" />
    <PageHeader
        :title="tr('Product options')"
        :description="tr('Reusable options, such as Size or Color, with the values used in variants.')"
    >
        <template #actions>
            <ButtonLink href="/admin/catalog/colors" variant="secondary">{{ tr('Colours') }}</ButtonLink>
        </template>
    </PageHeader>
    <div class="grid grid-cols-1 gap-6 lg:grid-cols-[minmax(0,2fr)_minmax(17rem,1fr)]">
        <Card :title="tr('Reusable options')" icon="box" class="self-start">
            <p v-if="!options.data.length" class="text-sm text-zinc-600">
                {{ tr('Create an option, such as Size or Color, with the values you will use in variants.') }}
            </p>
            <ul v-else class="divide-y divide-zinc-100">
                <li
                    v-for="option in options.data"
                    :key="option.id"
                    class="flex items-center justify-between gap-4 py-3"
                >
                    <div class="min-w-0">
                        <Link
                            :href="`${path}/${option.id}`"
                            class="break-words font-semibold text-mare-800 hover:underline"
                        >
                            {{ option.name }}
                        </Link>
                        <p v-if="option.name_en" class="break-words text-sm text-zinc-600" lang="en">
                            {{ option.name_en }}
                        </p>
                    </div>
                    <span class="shrink-0 text-sm text-zinc-600">{{ tr('Position') }} {{ option.sort_order }}</span>
                </li>
            </ul>
            <CatalogPager :page="options" :label="tr('Pages of options')" />
        </Card>
        <Card v-if="canWrite()" :title="tr('New option')" class="self-start" icon="plus">
            <form class="flex flex-col gap-4" @submit.prevent="create">
                <ModelInput
                    v-model="form.name"
                    id="name"
                    :label="tr('Name')"
                    maxlength="80"
                    :error="form.errors.name"
                    :placeholder="tr('E.g. Colour')"
                    required
                />
                <ModelInput
                    v-model="form.name_en"
                    id="name-en"
                    :label="tr('Name in English')"
                    lang="en"
                    maxlength="80"
                    :error="form.errors.name_en"
                />
                <ModelInput
                    v-model="form.sort_order"
                    id="sort_order"
                    :label="tr('Position')"
                    type="number"
                    min="0"
                    max="9999"
                    :error="form.errors.sort_order"
                    required
                />
                <FormTextarea
                    id="values"
                    :label="tr('Initial values')"
                    :hint="tr('Optional, a value per line')"
                    :error="form.errors.values"
                    v-model="form.values"
                    rows="4"
                    maxlength="8100"
                />
                <Button type="submit" :disabled="form.processing">{{ tr('Create option') }}</Button>
            </form>
        </Card>
    </div>
</template>
