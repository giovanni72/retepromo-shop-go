<script setup lang="ts">
import Button from '../Button.vue';
import Icon from '../Icon.vue';

defineProps<{ name: string; domain: string; url?: string; node: string }>();
const emit = defineEmits<{ back: [] }>();
</script>

<template>
    <div class="grid gap-3">
        <Button variant="text" size="sm" icon="arrow-left" class="w-fit" @click="emit('back')">Tutti i negozi</Button>
        <header class="surface-frame flex flex-wrap items-center gap-x-4 gap-y-3 p-5">
            <span
                aria-hidden="true"
                class="grid size-12 shrink-0 place-items-center rounded-xl bg-mare-600 text-lg font-semibold text-white"
                >{{ [...(name || domain)][0]?.toUpperCase() }}</span
            >
            <div class="min-w-0 grow">
                <h2 class="text-lg font-semibold break-words text-zinc-950">{{ name || domain }}</h2>
                <p class="flex flex-wrap items-center gap-x-2 text-sm text-zinc-600">
                    <a
                        v-if="url"
                        :href="url"
                        target="_blank"
                        rel="noreferrer"
                        class="inline-flex items-center gap-1 break-all text-mare-800 hover:underline"
                        >{{ domain }} <Icon name="external" size="sm"
                    /></a>
                    <span v-else class="break-all">{{ domain }}</span>
                    <span aria-hidden="true">·</span>
                    <span>{{ node }}</span>
                </p>
            </div>
            <div class="flex flex-wrap items-center gap-2">
                <slot />
            </div>
        </header>
    </div>
</template>
