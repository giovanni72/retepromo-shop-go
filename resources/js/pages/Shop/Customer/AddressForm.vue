<script setup lang="ts">
import { Head, Link, useForm } from '@inertiajs/vue3';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormInput from '../../../components/FormInput.vue';
import CustomerFields from '../../../components/customer/CustomerFields.vue';
import type { CustomerFieldSettings } from '../../../types/customer-fields';

const props = defineProps<{
    address: { id: number; revision: number; label: string; isDefault: boolean };
    values: Record<string, string>;
    fieldSettings: CustomerFieldSettings;
}>();

const editing = props.address.id !== 0;
const title = editing ? 'Modifica indirizzo' : 'Nuovo indirizzo';
const addressUrl = `/account/addresses/${props.address.id}`;
const form = useForm({
    revision: props.address.revision,
    label: props.address.label,
    is_default: props.address.isDefault,
    values: { ...props.values },
});
const deletion = useForm({ revision: props.address.revision });

function save() {
    if (editing) {
        form.put(addressUrl);
    } else {
        form.post('/account/addresses');
    }
}

function remove() {
    if (window.confirm(`Rimuovere l’indirizzo «${props.address.label}»?`)) {
        deletion.delete(addressUrl);
    }
}
</script>

<template>
    <Head :title="title" />
    <div class="flex w-full max-w-2xl flex-col gap-4">
        <Link href="/account/addresses" class="w-fit text-sm font-medium text-brand-800 hover:underline"
            >Torna agli indirizzi</Link
        >
        <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">{{ title }}</h1>
        <Card>
            <form class="flex flex-col gap-4" @submit.prevent="save">
                <p v-if="form.errors.revision || deletion.errors.revision" role="alert" class="text-sm text-red-700">
                    {{ form.errors.revision || deletion.errors.revision }}
                </p>
                <FormInput
                    id="label"
                    label="Nome dell’indirizzo"
                    :value="form.label"
                    :error="form.errors.label"
                    placeholder="Es. Casa o Ufficio"
                    maxlength="80"
                    required
                    @input="form.label = ($event.target as HTMLInputElement).value"
                />
                <CustomerFields v-model="form.values" v-bind="fieldSettings" :errors="form.errors" />
                <label class="flex w-fit items-center gap-2 text-sm text-zinc-900">
                    <input v-model="form.is_default" type="checkbox" class="size-4 accent-brand-800" />
                    Usa come indirizzo predefinito
                </label>
                <div class="flex flex-wrap items-center gap-4 pt-2">
                    <Button type="submit" :disabled="form.processing || deletion.processing">Salva indirizzo</Button>
                    <button
                        v-if="editing"
                        type="button"
                        class="text-sm font-medium text-red-700 enabled:hover:underline disabled:opacity-50"
                        :disabled="deletion.processing || form.processing"
                        @click="remove"
                    >
                        Rimuovi indirizzo
                    </button>
                </div>
            </form>
        </Card>
    </div>
</template>
