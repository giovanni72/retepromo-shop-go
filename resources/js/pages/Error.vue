<script setup lang="ts">
import ErrorAdmin from '../components/errors/ErrorAdmin.vue';
import ErrorShop from '../components/errors/ErrorShop.vue';
import { computed } from 'vue';
import { useInterfaceLanguage } from '../composables/interfaceLanguage';
import messages from '../../translations/ui/errors.json';
import { errorText } from './errorText';

const t = useInterfaceLanguage(messages);
const props = defineProps<{
    errorReference?: string;
    errorArea?: string;
    errorMethod?: string;
    error: {
        status: number;
        message: string;
    };
}>();
const copy = computed(() => errorText(props.error.status, t, props.errorArea === 'admin'));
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
