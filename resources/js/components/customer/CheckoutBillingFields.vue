<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';

import FormCheckbox from '../FormCheckbox.vue';
import { computed, watch } from 'vue';

import CustomerFields from './CustomerFields.vue';
import type { CustomerFieldModes, CustomerFieldSettings } from '../../types/customer-fields';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    settings: CustomerFieldSettings;
    shipping: Record<string, string>;
    shippingModes: CustomerFieldModes;
    errors: Record<string, string | undefined>;
    separationError?: string;
    nameScope?: string;
    sameName?: string;
    showPostal?: boolean;
}>();
const billing = defineModel<Record<string, string>>({ required: true });
const same = defineModel<boolean>('same', { required: true });

const addressParts = ['country', 'street', 'number', 'extra', 'postal', 'city', 'region'];
const postalFields = new Set(addressParts.map((part) => 'billing_' + part));
const visibleFields = computed(() =>
    same.value && !props.showPostal
        ? props.settings.fields.filter((field) => !postalFields.has(field.name))
        : props.settings.fields,
);

watch(
    () => props.separationError,
    (error) => {
        if (!error || !same.value) return;
        const address = { ...billing.value };
        for (const part of addressParts) {
            const key = 'shipping_' + part;
            address['billing_' + part] = props.shippingModes[key] === 'hidden' ? '' : (props.shipping[key] ?? '');
        }
        billing.value = address;
        same.value = false;
    },
    { immediate: true },
);
</script>

<template>
    <label class="flex items-start gap-2 text-sm">
        <FormCheckbox
            v-model="same"
            :name="sameName ?? (nameScope ? 'billing_same' : undefined)"
            value="true"
            class="mt-1"
        />
        {{ tr('Use the shipping address for billing') }}
    </label>
    <p v-if="separationError" role="alert" class="text-sm text-red-700">{{ separationError }}</p>
    <CustomerFields
        v-model="billing"
        v-bind="settings"
        :fields="visibleFields"
        :name-scope="nameScope"
        :country="same && !showPostal ? (shipping.shipping_country ?? '') : undefined"
        :errors="errors"
    />
</template>
