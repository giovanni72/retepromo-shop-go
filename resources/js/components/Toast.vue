<script setup lang="ts">
import { useInterfaceLanguage } from '../composables/interfaceLanguage';
import Icon from './Icon.vue';
import type { IconName } from './icons';
import type { Toast, ToastVariant } from './toast';

const t = useInterfaceLanguage({});
defineProps<{ toast: Toast; staticMessage?: boolean }>();
defineEmits<{ dismiss: [] }>();

const variants: Record<ToastVariant, { icon: IconName; pill: string; dot: string; timer: string }> = {
    success: {
        icon: 'check',
        pill: 'border-mare-600/50 text-mare-800',
        dot: 'bg-mare-600 text-white',
        timer: 'bg-mare-500/60',
    },
    info: {
        icon: 'info',
        pill: 'border-cielo-700/40 text-cielo-900',
        dot: 'bg-cielo-300 text-cielo-900',
        timer: 'bg-cielo-400/70',
    },
    warning: {
        icon: 'warning',
        pill: 'border-sabbia-700/50 text-sabbia-900',
        dot: 'bg-sabbia-300 text-sabbia-900',
        timer: 'bg-sabbia-700/50',
    },
    error: {
        icon: 'close',
        pill: 'border-corallo-600/50 text-corallo-800',
        dot: 'bg-corallo-600 text-white',
        timer: 'bg-corallo-500/60',
    },
};
</script>

<template>
    <div
        class="group pointer-events-auto relative flex max-w-full items-center gap-2.5 overflow-hidden rounded-full border bg-white/95 py-1.5 pr-1.5 pl-1.5 text-sm font-medium shadow-lg shadow-zinc-900/10 backdrop-blur"
        :class="variants[toast.variant].pill"
        :role="toast.variant === 'error' ? 'alert' : undefined"
    >
        <span
            class="grid size-6 shrink-0 place-items-center rounded-full"
            :class="variants[toast.variant].dot"
            aria-hidden="true"
        >
            <Icon :name="variants[toast.variant].icon" size="sm" />
        </span>
        <span class="min-w-0">{{ toast.message }}</span>
        <button
            v-if="!staticMessage"
            type="button"
            class="grid size-6 shrink-0 place-items-center rounded-full opacity-60 transition hover:bg-black/5 hover:opacity-100 focus-visible:opacity-100 focus-visible:outline-2 focus-visible:outline-current"
            :aria-label="t('Chiudi messaggio', 'Close message')"
            @click="$emit('dismiss')"
        >
            <Icon name="close" size="sm" />
        </button>
        <span
            v-if="!staticMessage"
            class="absolute inset-x-4 bottom-0 h-0.5 origin-left animate-toast-timer rounded-full group-focus-within:[animation-play-state:paused] group-hover:[animation-play-state:paused]"
            :class="variants[toast.variant].timer"
            :style="{ animationDuration: `${toast.duration}ms` }"
            aria-hidden="true"
            @animationend="$emit('dismiss')"
        />
    </div>
</template>
