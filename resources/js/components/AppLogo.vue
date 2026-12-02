<script setup lang="ts">
import { Link, usePage } from '@inertiajs/vue3';

withDefaults(defineProps<{ href?: string; inverted?: boolean }>(), { href: '/' });

const page = usePage();
</script>

<template>
    <Link
        :href="href"
        class="inline-flex items-center gap-2.5 font-semibold tracking-tight"
        :class="inverted ? 'text-white' : 'text-zinc-900'"
    >
        <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-brand-600 text-sm font-bold text-white">
            {{ page.props.name.charAt(0) }}
        </span>
        <span>{{ page.props.name }}</span>
    </Link>
</template>
