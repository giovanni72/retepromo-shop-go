<script setup lang="ts">
import { useInterfaceLanguage } from '../../../resources/js/composables/interfaceLanguage';
import messagesIT from '../../../resources/translations/ui/configurator.json';

import { useVersion } from './version';
import FormCheckbox from '@/components/FormCheckbox.vue';
import { Head, Link, router, setLayoutProps, useForm } from '@inertiajs/vue3';
import FormSelect from '@/components/FormSelect.vue';
import ModelInput from '@/components/catalog/ModelInput.vue';
import { printCodeChoices } from './customizations';
import Button from '@/components/Button.vue';
import Card from '@/components/Card.vue';
import { useAdminPermissions } from '@/composables/adminPermissions';
import type { PrintEntry, PrintCombination } from './customizations';

const tr = useInterfaceLanguage(messagesIT, 'configurator');
const version = useVersion();
defineOptions({ inheritAttrs: false });
const props = defineProps<{
    productID: number;
    productName: string;
    revision: number;
    codes: PrintEntry[];
    selected: number;
    assignment: { code_id: number; minimum: number };
    combinations: PrintCombination[];
    excluded: number[];
}>();
setLayoutProps({ title: tr('Product Customization') });
const can = useAdminPermissions();
const product = '/admin/catalog/products/' + props.productID;
const path = product + '/customizations';
const form = useForm({
    revision: props.revision,
    code_id: props.selected,
    minimum: props.assignment.minimum,
    excluded: [...(props.excluded ?? [])],
});
async function save() {
    if (await version.check()) form.put(path, { preserveState: 'errors', headers: version.headers });
}
</script>
<template>
    <Head :title="'Personalizzazioni · ' + productName" />
    <div class="space-y-4">
        <Link :href="product + '?section=variants'" class="text-sm font-semibold text-mare-800"
            >{{ tr('Back to') }} {{ productName }}</Link
        >
        <Card :title="productName"
            ><form class="space-y-4" @submit.prevent="save">
                <fieldset :disabled="!can('products.write')" class="space-y-4">
                    <FormSelect
                        id="product-print-code"
                        :label="tr('Print code')"
                        :model-value="String(selected)"
                        :options="[{ value: '0', label: 'Nessuna personalizzazione' }, ...printCodeChoices(codes)]"
                        @update:model-value="router.get(path, { code: Number($event) }, { preserveState: false })"
                    />
                    <template v-if="selected"
                        ><ModelInput
                            id="product-print-minimum"
                            :label="tr('Minimum quantity for customization')"
                            v-model="form.minimum"
                            type="number"
                            min="1"
                            max="999999"
                            required
                        />
                        <fieldset>
                            <legend class="mb-2 font-semibold">
                                {{ tr('Processing to be excluded for this product') }}
                            </legend>
                            <div class="grid gap-2 sm:grid-cols-2">
                                <label v-for="c in combinations" :key="c.id"
                                    ><FormCheckbox v-model="form.excluded" :value="c.id" /> {{ c.position }} ·
                                    {{ c.technique }}{{ c.active ? '' : tr(' (inactive)') }}</label
                                >
                            </div>
                            <p v-if="!combinations.length">{{ tr('The chosen code has no work yet.') }}</p>
                        </fieldset>
                    </template>
                </fieldset>
                <p v-for="(message, key) in form.errors" :key="key" role="alert" class="text-red-700">{{ message }}</p>
                <div class="flex items-center gap-4">
                    <Button v-if="can('products.write')" type="submit" :disabled="form.processing">{{
                        tr('Save customization')
                    }}</Button>
                    <Link
                        :href="'/admin/catalog/customizations/matrix?code=' + selected"
                        class="text-sm font-semibold text-mare-800"
                        >{{ tr('Open list') }}</Link
                    >
                </div>
            </form></Card
        >
    </div>
</template>
