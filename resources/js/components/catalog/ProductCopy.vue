<script setup lang="ts">
import FormField from '../FormField.vue';
import ModelInput from './ModelInput.vue';
import type { Translation } from '../../types/catalog';

defineProps<{ prefix: string; required?: boolean; errors: Record<string, string | undefined> }>();
const copy = defineModel<Translation>({ required: true });
</script>

<template>
    <ModelInput
        v-model="copy.name"
        :id="`${prefix}name`"
        label="Nome prodotto"
        :error="errors[`${prefix}name`]"
        maxlength="120"
        :required="required"
    />
    <slot name="identity" />
    <FormField
        :id="`${prefix}description`"
        label="Descrizione"
        :error="errors[`${prefix}description`]"
        v-slot="{ describedBy }"
    >
        <textarea
            :id="`${prefix}description`"
            v-model="copy.description"
            rows="5"
            maxlength="4000"
            :aria-invalid="errors[`${prefix}description`] ? true : undefined"
            :aria-describedby="describedBy"
            class="form-field min-h-28 resize-y py-2"
        />
    </FormField>
    <div class="grid gap-3 md:grid-cols-2">
        <ModelInput
            v-model="copy.seo_title"
            :id="`${prefix}seo_title`"
            label="Titolo SEO"
            maxlength="120"
            :error="errors[`${prefix}seo_title`]"
        />
        <ModelInput
            v-model="copy.seo_description"
            :id="`${prefix}seo_description`"
            label="Descrizione SEO"
            maxlength="320"
            :error="errors[`${prefix}seo_description`]"
        />
    </div>
</template>
