<script setup lang="ts">
import { Link } from '@inertiajs/vue3';

import Button from '../Button.vue';
import Card from '../Card.vue';
import FormSelect from '../FormSelect.vue';
import ModelInput from './ModelInput.vue';
import type { AttributeDefinition, AttributeGroup, AttributeValue } from '../../types/catalog';

defineProps<{
    native?: boolean;
    productId: number;
    persisted: number[];
    canWrite: boolean;
    definitions: AttributeDefinition[];
    groups: AttributeGroup[];
    errors: Record<string, string | undefined>;
}>();
const values = defineModel<AttributeValue[]>({ required: true });

function append() {
    const position = values.value.reduce((largest, value) => Math.max(largest, value.sort_order ?? 0), 0);
    values.value.push({ attribute_id: 0, value: '', value_en: '', sort_order: Math.min(position + 1, 999999) });
}
</script>

<template>
    <Card title="Specifiche prodotto">
        <template #actions>
            <div class="flex flex-wrap gap-3 text-sm font-medium text-brand-800">
                <Link
                    v-if="canWrite && productId && persisted.length < definitions.length && persisted.length < 100"
                    :href="`/admin/catalog/products/${productId}/attributes/new`"
                    class="hover:underline"
                    >Assegna attributo</Link
                >
                <Link href="/admin/catalog/attributes" class="hover:underline">Gestisci attributi</Link>
            </div>
        </template>
        <p v-if="errors.attributes" role="alert" tabindex="-1" data-panel-error class="text-sm text-red-700">
            {{ errors.attributes }}
        </p>
        <p v-if="!values.length" class="text-sm text-zinc-600">Nessun attributo assegnato.</p>
        <div
            v-for="(row, index) in values"
            :key="index"
            class="grid items-start gap-3 border-b border-zinc-100 pb-3 sm:grid-cols-2 xl:grid-cols-[1fr_1fr_1fr_7rem]"
        >
            <FormSelect
                :id="'attribute-' + index"
                :name="`attributes[${index}][attribute_id]`"
                label="Attributo"
                :model-value="String(row.attribute_id || '')"
                :options="[
                    { value: '', label: 'Scegli' },
                    ...definitions
                        .filter(
                            (d) => d.id === row.attribute_id || !values.some((value) => value.attribute_id === d.id),
                        )
                        .map((d) => ({
                            value: String(d.id),
                            label: (groups.find((g) => g.id === d.group_id)?.name ?? '') + ' · ' + d.name,
                        })),
                ]"
                :error="errors['attributes.' + index + '.attribute_id']"
                :disabled="!canWrite"
                @update:model-value="row.attribute_id = Number($event)"
            />
            <ModelInput
                :id="'value-' + index"
                :name="`attributes[${index}][value]`"
                v-model="row.value"
                label="Valore"
                maxlength="500"
                :error="errors['attributes.' + index + '.value']"
                :readonly="!canWrite"
            />
            <ModelInput
                :id="'value-en-' + index"
                :name="`attributes[${index}][value_en]`"
                v-model="row.value_en"
                label="Valore in inglese"
                maxlength="500"
                :error="errors['attributes.' + index + '.value_en']"
                :readonly="!canWrite"
            />
            <ModelInput
                :id="'attribute-position-' + index"
                :name="`attributes[${index}][sort_order]`"
                v-model="row.sort_order"
                label="Posizione"
                type="number"
                min="0"
                max="999999"
                :readonly="!canWrite"
                :error="errors['attributes.' + index + '.sort_order']"
            />
            <div class="flex flex-wrap items-center gap-3 sm:col-span-2 xl:col-span-4">
                <Link
                    v-if="productId && persisted.includes(row.attribute_id)"
                    :href="`/admin/catalog/products/${productId}/attributes/${row.attribute_id}`"
                    class="text-sm font-medium text-brand-800 hover:underline"
                    >Apri scheda attributo</Link
                >
                <Button
                    v-if="canWrite"
                    size="sm"
                    variant="sabbia"
                    :type="native ? 'submit' : 'button'"
                    name="editor_action"
                    :value="'attribute-remove:' + index"
                    formnovalidate
                    @click="!native && values.splice(index, 1)"
                    >Rimuovi</Button
                >
            </div>
        </div>
        <Button
            v-if="canWrite"
            class="self-start"
            :type="native ? 'submit' : 'button'"
            name="editor_action"
            value="attribute-add"
            formnovalidate
            :disabled="values.length >= definitions.length || values.length >= 100"
            @click="!native && append()"
            >Aggiungi attributo</Button
        >
    </Card>
</template>
