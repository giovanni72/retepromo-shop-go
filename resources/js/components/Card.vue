<script setup lang="ts">
import Icon from './Icon.vue';
import type { IconName } from './icons';

withDefaults(
    defineProps<{
        title?: string;
        description?: string;
        icon?: IconName;
        tone?: 'default' | 'danger';
    }>(),
    {
        tone: 'default',
    },
);
</script>

<template>
    <section
        class="flex flex-col rounded-xl border bg-white shadow-xs"
        :class="tone === 'danger' ? 'border-red-200' : 'border-zinc-200'"
    >
        <header
            v-if="title || $slots.actions"
            class="flex items-center justify-between gap-4 border-b px-5 py-4"
            :class="tone === 'danger' ? 'border-red-100 bg-red-50/50' : 'border-zinc-100'"
        >
            <div class="flex min-w-0 gap-3" :class="description ? 'items-start' : 'items-center'">
                <span
                    v-if="icon"
                    class="grid size-8 shrink-0 place-items-center rounded-lg ring-1"
                    :class="
                        tone === 'danger'
                            ? 'bg-red-100 text-red-700 ring-red-200'
                            : 'bg-brand-500/10 text-brand-800 ring-brand-600/15'
                    "
                >
                    <Icon :name="icon" size="md" />
                </span>
                <div class="grid min-w-0 gap-0.5">
                    <h2 class="text-sm font-semibold" :class="tone === 'danger' ? 'text-red-900' : 'text-zinc-900'">
                        {{ title }}
                    </h2>
                    <p v-if="description" class="text-sm text-zinc-600">
                        {{ description }}
                    </p>
                </div>
            </div>
            <slot name="actions" />
        </header>
        <div class="flex grow flex-col gap-3 p-5">
            <slot />
        </div>
        <footer v-if="$slots.footer" class="flex flex-wrap items-center gap-3 border-t border-zinc-100 px-5 py-3">
            <slot name="footer" />
        </footer>
    </section>
</template>
