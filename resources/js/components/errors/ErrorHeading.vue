<script setup lang="ts">
import { Head } from '@inertiajs/vue3';
import type { errorText } from '../../pages/errorText';
defineProps<{ status: number; copy: ReturnType<typeof errorText>; method?: string }>();
</script>
<template>
    <Head :title="copy.title" />
    <svg
        aria-hidden="true"
        viewBox="0 0 120 86"
        fill="none"
        stroke="currentColor"
        stroke-width="3"
        stroke-linecap="round"
        stroke-linejoin="round"
        class="mx-auto mb-4 w-32 text-brand-600"
    >
        <circle cx="60" cy="43" r="41" fill="currentColor" opacity=".09" stroke="none" />
        <path d="M12 27h10m-5-5v10m79 26h10m-5-5v10M87 12l4-4M29 70l-4 4" />
        <g v-if="status === 401 || status === 403 || status === 419">
            <rect x="39" y="35" width="42" height="32" rx="6" />
            <path d="M47 35V26a13 13 0 0 1 26 0v9m-13 12v8" />
        </g>
        <g v-else-if="status === 404 || status === 410">
            <circle cx="54" cy="37" r="21" />
            <path d="m69 52 16 16M48 31l12 12m0-12L48 43" />
        </g>
        <path v-else d="M55 19q5-9 10 0l23 40q4 8-5 8H37q-9 0-5-8ZM60 34v13m0 9v1" />
    </svg>
    <p class="text-sm font-bold tracking-widest text-brand-600">{{ status }}</p>
    <h1 class="mt-2 text-3xl font-semibold tracking-tight text-zinc-950 sm:text-4xl">{{ copy.title }}</h1>
    <p class="mx-auto mt-3 max-w-md text-pretty leading-6 text-zinc-600">
        {{
            status >= 500 && method !== 'GET'
                ? copy.t(
                      'Verifica l’esito dell’operazione prima di ripeterla.',
                      'Check the outcome before repeating the operation.',
                  )
                : copy.description
        }}
    </p>
</template>
