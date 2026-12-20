<script setup lang="ts">
import ErrorAdmin from '../components/errors/ErrorAdmin.vue';
import ErrorShop from '../components/errors/ErrorShop.vue';
import { computed } from 'vue';
import { errorText } from './errorText';
const props = defineProps<{
    errorReference?: string;
    errorArea?: string;
    errorMethod?: string;
    adminLocale?: string;
    storeLocale?: string;
    error: {
        status: number;
        message: string;
    };
}>();
const copy = computed(() =>
    errorText(props.error.status, (props.adminLocale ?? props.storeLocale) === 'en', props.errorArea === 'admin'),
);
</script>

<template>
    <ErrorShop
        :reference="errorReference"
        v-if="errorArea !== 'admin'"
        :status="error.status"
        :copy
        :method="errorMethod"
    />
    <ErrorAdmin v-else :status="error.status" :copy :method="errorMethod" :reference="errorReference" />
</template>
