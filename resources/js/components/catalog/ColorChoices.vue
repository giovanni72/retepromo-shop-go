<script setup lang="ts">
import { computed } from 'vue';
import type { OptionValue } from '../../types/catalog';
import ColorSwatch from './ColorSwatch.vue';

const props = defineProps<{ name: string; label: string; values: OptionValue[]; disabled?: boolean }>();
const selected = defineModel<string>();
const current = computed(() => props.values.find(({ id }) => String(id) === selected.value));
</script>

<template>
    <fieldset class="flex flex-col gap-2" :disabled="disabled">
        <legend class="mb-2 text-sm font-medium text-zinc-900">
            {{ label }}<span v-if="current" class="font-normal text-zinc-600">: {{ current.name }}</span>
        </legend>
        <div class="flex flex-wrap gap-2">
            <label
                v-for="value in values"
                :key="value.id"
                :title="value.name"
                class="relative grid min-h-10 min-w-10 cursor-pointer place-items-center rounded-full border border-zinc-300 bg-white p-0.5 transition-colors hover:border-zinc-500 has-checked:border-mare-600 has-checked:ring-2 has-checked:ring-mare-600 has-focus-visible:ring-3 has-focus-visible:ring-mare-500/30 has-disabled:cursor-not-allowed has-disabled:opacity-50"
            >
                <input v-model="selected" type="radio" class="sr-only" :name="name" :value="String(value.id)" />
                <ColorSwatch v-if="value.swatch" :swatch="value.swatch" />
                <span v-if="value.swatch" class="sr-only">{{ value.name }}</span>
                <span v-else class="px-3 text-sm text-zinc-900">{{ value.name }}</span>
            </label>
        </div>
    </fieldset>
</template>
