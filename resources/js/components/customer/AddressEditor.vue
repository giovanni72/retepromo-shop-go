<script setup lang="ts">
import FormCheckbox from '../FormCheckbox.vue';
import { useForm, usePage } from '@inertiajs/vue3';
import { computed, onMounted, ref } from 'vue';

import Button from '../Button.vue';
import Card from '../Card.vue';
import FormInput from '../FormInput.vue';
import { useStoreLanguage } from '../../composables/storeLanguage';
import AddressRemoval from './AddressRemoval.vue';
import CustomerFields from './CustomerFields.vue';
import type { CustomerFieldSettings } from '../../types/customer-fields';

const props = defineProps<{
    address: { id: number; revision: number; label: string; isDefault: boolean };
    values: Record<string, string>;
    fieldSettings: CustomerFieldSettings;
    basePath: string;
    readOnly?: boolean;
    csrfToken?: string;
    draft?: { revision: number | null; label: string; isDefault: boolean };
}>();

const { text } = useStoreLanguage();
const editing = props.address.id !== 0;
const addressUrl = `${props.basePath}/${props.address.id}`;
const initial = props.draft ?? props.address;
const form = useForm({
    revision: initial.revision,
    label: initial.label,
    is_default: initial.isDefault,
    values: { ...props.values },
});
const labelCheck = useForm(editing ? 'put' : 'post', editing ? addressUrl : props.basePath, {
    label: '',
}).setValidationTimeout(300);
function changeLabel(event: Event) {
    form.label = (event.target as HTMLInputElement).value;
    form.clearErrors('label');
    labelCheck.label = form.label;
    labelCheck.validate('label');
}
const deletion = useForm({ revision: props.address.revision });
const page = usePage();
const errors = computed(() => ({
    ...(props.csrfToken ? page.props.errors : {}),
    ...(labelCheck.valid('label') ? { label: undefined } : {}),
    ...form.errors,
    ...labelCheck.errors,
}));
const enhanced = ref(false);
onMounted(() => (enhanced.value = true));

function save() {
    if (editing) {
        form.put(addressUrl);
    } else {
        form.post(props.basePath);
    }
}

function remove() {
    if (
        window.confirm(
            text(`Rimuovere l’indirizzo «${props.address.label}»?`, `Remove the address “${props.address.label}”?`),
        )
    ) {
        deletion.delete(addressUrl);
    }
}
</script>

<template>
    <Card>
        <form
            :method="csrfToken ? 'post' : undefined"
            :action="csrfToken ? (editing ? addressUrl : basePath) : undefined"
            :novalidate="!!csrfToken && !enhanced"
            @submit.prevent="!readOnly && save()"
        >
            <template v-if="csrfToken">
                <input v-if="editing" type="hidden" name="_method" value="PUT" />
                <input type="hidden" name="_token" :value="csrfToken" />
                <input v-if="editing" type="hidden" name="revision" :value="form.revision ?? ''" />
            </template>
            <fieldset class="flex flex-col gap-4" :disabled="readOnly">
                <p v-if="errors.revision || deletion.errors.revision" role="alert" class="text-sm text-red-700">
                    {{ errors.revision || deletion.errors.revision }}
                </p>
                <FormInput
                    id="label"
                    name="label"
                    :label="text('Nome dell’indirizzo', 'Address label')"
                    :value="form.label"
                    :error="errors.label"
                    :placeholder="text('Es. Casa o Ufficio', 'E.g. Home or Office')"
                    maxlength="80"
                    required
                    @input="changeLabel"
                />
                <CustomerFields v-model="form.values" v-bind="fieldSettings" name-scope="values" :errors="errors" />
                <label class="flex w-fit items-center gap-2 text-sm text-zinc-900">
                    <FormCheckbox v-model="form.is_default" name="is_default" value="true" />
                    {{ text('Usa come indirizzo predefinito', 'Use as default address') }}
                </label>
                <div v-if="!readOnly" class="flex flex-wrap items-center gap-4 pt-2">
                    <Button type="submit" :disabled="form.processing || deletion.processing">{{
                        text('Salva indirizzo', 'Save address')
                    }}</Button>
                    <Button
                        v-if="editing && !csrfToken"
                        variant="danger-text"
                        :disabled="deletion.processing || form.processing"
                        @click="remove"
                    >
                        {{ text('Rimuovi indirizzo', 'Remove address') }}
                    </Button>
                </div>
            </fieldset>
        </form>
        <AddressRemoval
            v-if="editing && csrfToken"
            :action="addressUrl"
            :csrf-token="csrfToken"
            :label="address.label"
            :revision="initial.revision"
        />
    </Card>
</template>
