<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminCatalog.json';

import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head, Link } from '@inertiajs/vue3';
import PageNotices from '../../../components/PageNotices.vue';
import PageHeader from '../../../components/PageHeader.vue';

import Alert from '../../../components/Alert.vue';
import { computed, ref } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    kind: 'groups' | 'items' | 'product';
    entryID: number;
    entry: {
        name?: string;
        name_en?: string;
        value?: string;
        value_en?: string;
        group_id?: number;
        attribute_id?: number;
        sort_order: number | null;
        revision: number | null;
    };
    choices?: { id: number; name: string }[];
    savedName: string;
    backURL: string;
    editorURL: string;
    csrfToken: string;
    canWrite: boolean;
    issues: Record<string, string[]> | null;
    notice: string | null;
}>();
const onProduct = props.kind === 'product';
const isGroup = props.kind === 'groups';
const title = onProduct
    ? props.entryID
        ? tr('Value attribute')
        : tr('Assign attribute')
    : props.entryID
      ? props.savedName
      : isGroup
        ? tr('New group of attributes')
        : tr('New attribute');
const choiceField = onProduct ? 'attribute_id' : 'group_id';
const choice = ref(String(props.entry[choiceField] || ''));
const choices = computed(() => [
    { value: '', label: onProduct ? tr('Choose an attribute') : tr('Choose a group') },
    ...(props.choices ?? []).map(({ id, name }) => ({ value: String(id), label: name })),
]);
const noChoices = computed(() => !isGroup && !props.entryID && !props.choices?.length);
const error = (field: string) => props.issues?.[field]?.[0];
</script>

<template>
    <Head :title="title" />
    <PageHeader
        :title="title"
        :back-href="backURL"
        :back-label="
            onProduct
                ? tr('Specifiche prodotto', 'Product specifications')
                : isGroup
                  ? tr('Gruppi di attributi', 'Attribute groups')
                  : tr('Attributi', 'Attributes')
        "
    />
    <PageNotices :notice="notice" :stale="error('revision')" :reload-href="editorURL" />
    <Card :title="title" icon="box">
        <p v-if="onProduct" class="text-sm font-semibold text-zinc-700">{{ savedName }}</p>
        <div v-if="noChoices" class="grid gap-2 rounded-lg bg-sabbia-200/30 p-3 text-sm text-zinc-700">
            <p>
                {{
                    onProduct
                        ? tr('No other attribute assigned to this product.')
                        : tr('Create a group before adding attributes.')
                }}
            </p>
            <Link
                :href="onProduct ? '/admin/catalog/attributes' : '/admin/catalog/attribute-groups'"
                class="w-fit font-semibold text-mare-800 hover:underline"
            >
                {{ onProduct ? tr('Manage attributes') : tr('Manage groups') }}
            </Link>
        </div>
        <form :action="editorURL" method="post" class="grid gap-4">
            <input v-if="entryID" type="hidden" name="_method" value="PUT" />
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="revision" :value="entry.revision ?? ''" />
            <fieldset :disabled="!canWrite || !!error('revision')" class="grid gap-4 sm:grid-cols-2">
                <div v-if="!isGroup" class="sm:col-span-2">
                    <FormSelect
                        id="attribute-choice"
                        v-model="choice"
                        :name="choiceField"
                        :label="onProduct ? tr('Attribute') : tr('Group')"
                        :options="choices"
                        :error="error(choiceField)"
                        :disabled="onProduct && !!entryID"
                        required
                    />
                </div>
                <FormInput
                    id="attribute-name"
                    :name="onProduct ? 'value' : 'name'"
                    :label="onProduct ? tr('Value') : tr('Name')"
                    :value="onProduct ? entry.value : entry.name"
                    :maxlength="onProduct ? 500 : 120"
                    :error="error(onProduct ? 'value' : 'name')"
                    required
                />
                <FormInput
                    id="attribute-name-en"
                    :name="onProduct ? 'value_en' : 'name_en'"
                    :label="onProduct ? tr('Value in English') : tr('Name in English')"
                    :value="onProduct ? entry.value_en : entry.name_en"
                    :maxlength="onProduct ? 500 : 120"
                    :error="error(onProduct ? 'value_en' : 'name_en')"
                />
                <FormInput
                    id="attribute-position"
                    name="sort_order"
                    :label="tr('Position')"
                    type="number"
                    min="0"
                    max="999999"
                    :value="entry.sort_order ?? 0"
                    :error="error('sort_order')"
                    required
                />
            </fieldset>
            <Button
                v-if="canWrite"
                class="justify-self-start"
                type="submit"
                :disabled="noChoices || !!error('revision')"
            >
                {{
                    entryID
                        ? tr('Save changes')
                        : onProduct
                          ? tr('Assign attribute')
                          : isGroup
                            ? tr('Create group')
                            : tr('Create attribute')
                }}
            </Button>
        </form>
    </Card>
    <Card v-if="entryID && canWrite" :title="tr('Removal')" icon="trash" tone="danger">
        <form :action="editorURL" method="post" class="grid gap-3">
            <input type="hidden" name="_method" value="DELETE" />
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="revision" :value="entry.revision ?? ''" />
            <label class="flex items-center gap-2 text-sm">
                <FormCheckbox name="confirm" value="true" required />
                {{ onProduct ? tr('I confirm removal from the product') : tr('I confirm the elimination') }}
            </label>
            <Alert v-if="error('confirm')" tone="error">{{ error('confirm') }}</Alert>
            <Button class="justify-self-start" variant="danger" type="submit" :disabled="!!error('revision')">
                {{ onProduct ? tr('Remove from product') : isGroup ? tr('Delete group') : tr('Delete attribute') }}
            </Button>
        </form>
    </Card>
</template>
