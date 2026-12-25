<script setup lang="ts">
import { computed, ref } from 'vue';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import type { Choice } from '../../types/catalog';

const tr = useInterfaceLanguage({});
const props = defineProps<{ options: Choice[]; label: string; error?: string; disabled?: boolean }>();
const ids = defineModel<number[]>({ required: true });
const search = ref('');
const expanded = ref(false);
const chosen = computed(() => props.options.filter((row) => ids.value.includes(row.id)));
const matches = computed(() => {
    const words = search.value.toLowerCase().trim().split(/\s+/);
    return props.options.filter((row) => words.every((word) => (row.path ?? row.name).toLowerCase().includes(word)));
});
</script>

<template>
    <div class="grid min-w-48 gap-2 text-sm">
        <details @toggle="expanded = ($event.target as HTMLDetailsElement).open">
            <summary
                class="cursor-pointer rounded-lg border border-zinc-300 bg-white px-3 py-2 font-semibold text-zinc-800"
            >
                {{ label }} ({{ ids.length }})
            </summary>
            <div v-if="expanded" class="mt-2 grid gap-2 rounded-lg border border-zinc-200 p-2">
                <input
                    v-model="search"
                    type="search"
                    class="form-field"
                    :placeholder="tr('Cerca categoria', 'Search categories')"
                    :aria-label="tr('Cerca categoria', 'Search categories')"
                    @keydown.enter.prevent
                />
                <div class="max-h-60 overflow-y-auto">
                    <label
                        v-for="row in matches"
                        :key="row.id"
                        class="flex cursor-pointer items-start gap-2 rounded-md p-2 hover:bg-zinc-50"
                    >
                        <input type="checkbox" class="mt-1" :value="row.id" v-model="ids" :disabled="disabled" />
                        <span
                            >{{ row.path ?? row.name }}
                            <small v-if="!row.active">({{ tr('inattiva', 'inactive category') }})</small></span
                        >
                    </label>
                    <p v-if="!matches.length" class="p-2 text-zinc-500">
                        {{ tr('Nessuna categoria trovata', 'No categories found') }}
                    </p>
                </div>
            </div>
        </details>
        <div v-if="chosen.length" class="flex flex-wrap gap-1">
            <button
                type="button"
                v-for="row in chosen"
                :key="row.id"
                class="rounded-md bg-zinc-100 px-2 py-1 text-left text-xs text-zinc-800 hover:bg-zinc-200"
                :title="row.path ?? row.name"
                :disabled="disabled"
                :aria-label="tr('Rimuovi', 'Remove') + ' ' + (row.path ?? row.name)"
                @click="ids = ids.filter((id) => id !== row.id)"
            >
                {{ row.name }} <span v-if="!row.active">({{ tr('inattiva', 'inactive category') }})</span> ×
            </button>
        </div>
        <p v-if="error" tabindex="-1" data-panel-error role="alert" class="text-red-700">{{ error }}</p>
    </div>
</template>
