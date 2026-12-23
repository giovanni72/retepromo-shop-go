<script setup lang="ts">
import { Link } from '@inertiajs/vue3';

import Icon from './Icon.vue';
import { useInterfaceLanguage } from '../composables/interfaceLanguage';
const tr = useInterfaceLanguage({});

defineProps<{
    title: string;
    description?: string;
    backHref?: string;
    backLabel?: string;
}>();
</script>

<template>
    <header class="flex flex-col gap-3">
        <Link
            v-if="backHref"
            :href="backHref"
            class="group inline-flex w-fit items-center gap-1.5 text-sm font-medium text-zinc-600 transition-colors hover:text-mare-800"
        >
            <Icon name="arrow-left" size="md" class="transition-transform group-hover:-translate-x-0.5" />
            {{ backLabel ?? tr('Indietro', 'Back') }}
        </Link>
        <div class="flex flex-wrap items-end justify-between gap-4">
            <div class="flex min-w-0 flex-col gap-1.5">
                <div class="flex flex-wrap items-center gap-2.5">
                    <h1 class="truncate text-2xl font-semibold tracking-tight text-zinc-900">
                        {{ title }}
                    </h1>
                    <slot name="badges" />
                </div>
                <p v-if="description || $slots.description" class="max-w-prose text-sm text-zinc-600">
                    <slot name="description">{{ description }}</slot>
                </p>
            </div>
            <div v-if="$slots.actions" class="flex flex-wrap items-center gap-2">
                <slot name="actions" />
            </div>
        </div>
        <slot name="nav" />
    </header>
</template>
