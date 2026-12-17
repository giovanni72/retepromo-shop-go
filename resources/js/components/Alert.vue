<script setup lang="ts">
import Icon from './Icon.vue';

withDefaults(defineProps<{ tone?: 'info' | 'success' | 'warning' | 'error' }>(), { tone: 'info' });

const tones = {
    info: {
        box: 'border-cielo-300/70 bg-cielo-200/30 text-cielo-900',
        icon: 'info',
        role: 'status',
    },
    success: {
        box: 'border-mare-600/20 bg-mare-500/10 text-mare-800',
        icon: 'check',
        role: 'status',
    },
    warning: {
        box: 'border-sabbia-300 bg-sabbia-200/40 text-sabbia-900',
        icon: 'warning',
        role: 'status',
    },
    error: {
        box: 'border-corallo-200 bg-corallo-200/30 text-corallo-900',
        icon: 'warning',
        role: 'alert',
    },
} as const;
</script>

<template>
    <div
        :role="tones[tone].role"
        class="flex items-start gap-3 rounded-xl border px-4 py-3 text-sm leading-5"
        :class="tones[tone].box"
    >
        <Icon :name="tones[tone].icon" size="lg" class="mt-px opacity-80" />
        <div class="grid min-w-0 flex-1 gap-1"><slot /></div>
        <slot name="actions" />
    </div>
</template>
