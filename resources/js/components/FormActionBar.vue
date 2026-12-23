<script setup lang="ts">
import { Link } from '@inertiajs/vue3';

import { useInterfaceLanguage } from '../composables/interfaceLanguage';

defineProps<{ message?: string; cancelHref?: string; cancelLabel?: string }>();
const t = useInterfaceLanguage({});
</script>

<template>
    <div
        class="sticky bottom-4 z-10 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-zinc-200 bg-white/90 px-5 py-3 shadow-lg shadow-zinc-900/5 backdrop-blur"
    >
        <p class="text-sm text-zinc-600">
            <slot name="message">{{ message }}</slot>
        </p>
        <div class="flex flex-wrap items-center gap-2">
            <Link
                v-if="cancelHref"
                :href="cancelHref"
                class="px-3 text-sm font-medium text-zinc-600 hover:text-zinc-900"
            >
                {{ cancelLabel ?? t('Annulla', 'Cancel') }}
            </Link>
            <slot />
        </div>
    </div>
</template>
