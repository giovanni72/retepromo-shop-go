<script setup lang="ts">
import Card from './Card.vue';
import Icon from './Icon.vue';
import type { IconName } from './icons';

defineProps<{ title: string; description?: string; icon: IconName; wide?: boolean }>();
</script>

<template>
    <div
        class="mx-auto grid w-full items-start gap-6"
        :class="$slots.aside ? 'max-w-4xl md:grid-cols-2' : wide ? 'max-w-2xl' : 'max-w-md'"
    >
        <Card>
            <div class="grid gap-5 sm:p-2">
                <header class="flex gap-3.5" :class="description ? 'items-start' : 'items-center'">
                    <span
                        class="grid size-11 shrink-0 place-items-center rounded-xl bg-brand-500/10 text-brand-800 ring-1 ring-brand-600/15"
                    >
                        <Icon :name="icon" />
                    </span>
                    <div class="grid min-w-0 gap-1">
                        <h1 class="text-2xl font-semibold tracking-tight text-zinc-900">{{ title }}</h1>
                        <p v-if="description" class="text-sm text-zinc-600">{{ description }}</p>
                    </div>
                </header>
                <slot />
            </div>
            <template v-if="$slots.links" #footer>
                <div class="flex flex-wrap gap-x-5 gap-y-2 text-sm font-medium text-brand-800 sm:px-2">
                    <slot name="links" />
                </div>
            </template>
        </Card>
        <slot name="aside" />
    </div>
</template>
