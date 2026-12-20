<script setup lang="ts">
import ErrorShop from '../components/errors/ErrorShop.vue';
import { computed } from 'vue';
import { errorText } from './errorText';
const props = defineProps<{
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
    <ErrorShop v-if="errorArea !== 'admin'" :status="error.status" :copy :method="errorMethod" />
    <div v-else class="flex min-h-screen items-center justify-center bg-white px-6 text-[#1b1b18]">
        <main class="flex items-center gap-4 text-[#706f6c]">
            <span class="border-r border-[#1b1b18]/10 pr-4 text-lg font-medium text-[#1b1b18]">
                {{ error.status }}
            </span>
            <p class="text-sm">{{ copy.title }}</p>
        </main>
    </div>
</template>
