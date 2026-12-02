<script setup lang="ts">
import { Link, usePage } from '@inertiajs/vue3';

import FlashStatus from '../components/FlashStatus.vue';
import Icon from '../components/Icon.vue';
import type { NavItem } from '../types/navigation';

defineProps<{ title: string; description: string; returnLink: NavItem }>();

const page = usePage();
</script>

<template>
    <div class="flex min-h-screen items-center justify-center bg-zinc-100 px-4 py-8 font-sans text-zinc-900">
        <main class="w-full max-w-md overflow-hidden rounded-xl border border-zinc-200 bg-white shadow-sm">
            <div class="flex items-center gap-3 bg-zinc-900 px-6 py-5 font-semibold text-white sm:px-8">
                <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-brand-600 text-sm font-bold">
                    {{ page.props.name.charAt(0) }}
                </span>
                {{ page.props.name }}
            </div>

            <div class="flex flex-col gap-6 p-6 sm:p-8">
                <div class="flex flex-col gap-2">
                    <h1 class="text-2xl font-semibold tracking-tight">{{ title }}</h1>
                    <p class="text-sm text-zinc-600">{{ description }}</p>
                </div>

                <FlashStatus />
                <slot />

                <Link
                    :href="returnLink.href"
                    class="flex w-fit items-center gap-2 text-sm font-medium text-zinc-600 hover:text-brand-800"
                >
                    <Icon v-if="returnLink.icon" :name="returnLink.icon" size="md" />
                    {{ returnLink.label }}
                </Link>
            </div>
        </main>
    </div>
</template>
