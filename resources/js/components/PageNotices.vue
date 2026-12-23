<script setup lang="ts">
import { computed } from 'vue';

import { useInterfaceLanguage } from '../composables/interfaceLanguage';
import Alert from './Alert.vue';

const t = useInterfaceLanguage({});

const props = defineProps<{
    notice?: string | null;
    error?: string | string[] | null;
    stale?: string | null;
    reloadHref?: string;
    reloadLabel?: string;
    readOnly?: string | null;
}>();

const errors = computed(() => (Array.isArray(props.error) ? props.error : props.error ? [props.error] : []));
</script>

<template>
    <div v-if="notice || stale || errors.length || readOnly || $slots.default" class="grid gap-3">
        <Alert v-if="notice" tone="success">{{ notice }}</Alert>
        <Alert v-if="stale" tone="error">
            <span>{{ stale }}</span>
            <template v-if="reloadHref" #actions>
                <!-- A full page load, so the form starts again from the latest saved values. -->
                <a :href="reloadHref" class="shrink-0 font-semibold underline underline-offset-2">{{
                    reloadLabel ?? t('Riapri la scheda', 'Reopen the form')
                }}</a>
            </template>
        </Alert>
        <Alert v-else-if="errors.length" tone="error">
            <p v-for="message in errors" :key="message">{{ message }}</p>
        </Alert>
        <Alert v-if="readOnly" tone="info">{{ readOnly }}</Alert>
        <slot />
    </div>
</template>
