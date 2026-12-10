<script setup lang="ts">
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head, Link, setLayoutProps } from '@inertiajs/vue3';
import { computed, ref } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';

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
        ? 'Valore attributo'
        : 'Assegna attributo'
    : props.entryID
      ? props.savedName
      : isGroup
        ? 'Nuovo gruppo di attributi'
        : 'Nuovo attributo';
setLayoutProps({ title });
const choiceField = onProduct ? 'attribute_id' : 'group_id';
const choice = ref(String(props.entry[choiceField] || ''));
const choices = computed(() => [
    { value: '', label: onProduct ? 'Scegli un attributo' : 'Scegli un gruppo' },
    ...(props.choices ?? []).map(({ id, name }) => ({ value: String(id), label: name })),
]);
const noChoices = computed(() => !isGroup && !props.entryID && !props.choices?.length);
const error = (field: string) => props.issues?.[field]?.[0];
</script>

<template>
    <Head :title="title" />
    <Link :href="backURL" class="w-fit text-sm font-semibold text-brand-800 hover:underline">
        {{ onProduct ? 'Torna alle specifiche prodotto' : isGroup ? 'Torna ai gruppi' : 'Torna agli attributi' }}
    </Link>
    <p v-if="notice" role="status" class="rounded-lg border border-emerald-200 bg-emerald-50 p-3 text-emerald-900">
        {{ notice }}
    </p>
    <div
        v-if="error('revision')"
        role="alert"
        class="grid gap-2 rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-900"
    >
        <p>{{ error('revision') }}</p>
        <a :href="editorURL" class="w-fit font-semibold underline">Riapri la scheda</a>
    </div>
    <Card :title="title">
        <p v-if="onProduct" class="text-sm font-semibold text-zinc-700">{{ savedName }}</p>
        <div v-if="noChoices" class="grid gap-2 rounded-lg bg-sabbia-200/30 p-3 text-sm text-zinc-700">
            <p>
                {{
                    onProduct
                        ? 'Nessun altro attributo assegnabile a questo prodotto.'
                        : 'Crea un gruppo prima di aggiungere attributi.'
                }}
            </p>
            <Link
                :href="onProduct ? '/admin/catalog/attributes' : '/admin/catalog/attribute-groups'"
                class="w-fit font-semibold text-brand-800 hover:underline"
            >
                {{ onProduct ? 'Gestisci attributi' : 'Gestisci gruppi' }}
            </Link>
        </div>
        <form :action="editorURL" method="post" class="grid max-w-3xl gap-4">
            <input v-if="entryID" type="hidden" name="_method" value="PUT" />
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="revision" :value="entry.revision ?? ''" />
            <fieldset :disabled="!canWrite || !!error('revision')" class="grid gap-4 sm:grid-cols-2">
                <div v-if="!isGroup" class="sm:col-span-2">
                    <FormSelect
                        id="attribute-choice"
                        v-model="choice"
                        :name="choiceField"
                        :label="onProduct ? 'Attributo' : 'Gruppo'"
                        :options="choices"
                        :error="error(choiceField)"
                        :disabled="onProduct && !!entryID"
                        required
                    />
                </div>
                <FormInput
                    id="attribute-name"
                    :name="onProduct ? 'value' : 'name'"
                    :label="onProduct ? 'Valore' : 'Nome'"
                    :value="onProduct ? entry.value : entry.name"
                    :maxlength="onProduct ? 500 : 120"
                    :error="error(onProduct ? 'value' : 'name')"
                    required
                />
                <FormInput
                    id="attribute-name-en"
                    :name="onProduct ? 'value_en' : 'name_en'"
                    :label="onProduct ? 'Valore in inglese' : 'Nome in inglese'"
                    :value="onProduct ? entry.value_en : entry.name_en"
                    :maxlength="onProduct ? 500 : 120"
                    :error="error(onProduct ? 'value_en' : 'name_en')"
                />
                <FormInput
                    id="attribute-position"
                    name="sort_order"
                    label="Posizione"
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
                        ? 'Salva modifiche'
                        : onProduct
                          ? 'Assegna attributo'
                          : isGroup
                            ? 'Crea gruppo'
                            : 'Crea attributo'
                }}
            </Button>
        </form>
    </Card>
    <Card v-if="entryID && canWrite" title="Eliminazione">
        <form :action="editorURL" method="post" class="grid gap-3">
            <input type="hidden" name="_method" value="DELETE" />
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="revision" :value="entry.revision ?? ''" />
            <label class="flex items-center gap-2 text-sm">
                <FormCheckbox name="confirm" value="true" required />
                {{ onProduct ? 'Confermo la rimozione dal prodotto' : 'Confermo l’eliminazione' }}
            </label>
            <p v-if="error('confirm')" role="alert" class="text-sm text-red-700">{{ error('confirm') }}</p>
            <Button class="justify-self-start" variant="sabbia" type="submit" :disabled="!!error('revision')">
                {{ onProduct ? 'Rimuovi dal prodotto' : isGroup ? 'Elimina gruppo' : 'Elimina attributo' }}
            </Button>
        </form>
    </Card>
</template>
