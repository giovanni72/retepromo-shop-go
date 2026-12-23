<script setup lang="ts">
import { usePage } from '@inertiajs/vue3';
import { translator } from '../composables/translator';
import { useId, useTemplateRef } from 'vue';
import Icon from './Icon.vue';

const props = defineProps<{
    label: string;
    accept?: string;
    required?: boolean;
    locale?: import('../composables/storeLanguage').StoreLocale;
}>();
const file = defineModel<File>();
const input = useTemplateRef<HTMLInputElement>('input');
const id = useId();
const page = usePage();
const { text: t } = translator(
    () => props.locale ?? page.props.adminLocale ?? page.props.storeLocale ?? 'it',
    undefined,
    undefined,
    () => page.props.languageFallback,
);
function remove() {
    file.value = undefined;
    if (input.value) {
        input.value.value = '';
        input.value.focus();
    }
}
</script>
<template>
    <div class="grid min-w-0 gap-3 rounded-xl border border-mare-600/25 bg-mare-600/5 p-4">
        <div class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
            <label :for="id" class="font-semibold text-zinc-950">{{ label }}</label>
            <span :id="id + '-status'" class="text-xs text-zinc-600">{{
                required ? t('Obbligatorio', 'Required') : t('Facoltativo', 'Optional')
            }}</span>
        </div>
        <div class="flex min-w-0 flex-wrap items-center gap-3">
            <label
                class="relative inline-flex min-h-11 cursor-pointer items-center gap-2 rounded-lg bg-mare-600 px-4 py-2 text-sm font-semibold text-white hover:bg-mare-800 focus-within:ring-2 focus-within:ring-mare-600 focus-within:ring-offset-2"
            >
                <svg
                    aria-hidden="true"
                    class="size-5"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="1.7"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                >
                    <path d="M12 16V3m-5 5 5-5 5 5M4 16v4a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1v-4" />
                </svg>
                {{ file ? t('Sostituisci file', 'Replace file') : t('Seleziona file', 'Select file') }}
                <input
                    ref="input"
                    :id="id"
                    type="file"
                    :accept="accept"
                    :aria-required="required"
                    :aria-describedby="id + '-status ' + id + '-name'"
                    class="absolute inset-0 w-full cursor-pointer opacity-0"
                    @change="file = ($event.target as HTMLInputElement).files?.[0] ?? file"
                />
            </label>
            <span
                :id="id + '-name'"
                aria-live="polite"
                class="min-w-0 flex-1 basis-32 wrap-anywhere text-sm text-zinc-700"
                >{{ file?.name ?? t('Nessun file selezionato', 'No file selected') }}</span
            >
            <button
                v-if="file"
                type="button"
                class="grid size-11 shrink-0 place-items-center rounded-lg border border-zinc-300 bg-white hover:bg-zinc-50"
                :aria-label="t('Rimuovi', 'Remove') + ' ' + file.name"
                @click="remove"
            >
                <Icon name="close" size="sm" />
            </button>
        </div>
    </div>
</template>
