<script setup lang="ts">
import { Link } from '@inertiajs/vue3';

import AppLogo from '../components/AppLogo.vue';
import Toaster from '../components/Toaster.vue';
import Icon from '../components/Icon.vue';
import type { NavItem } from '../types/navigation';

defineProps<{ title: string; description: string; returnLink: NavItem }>();
</script>

<template>
    <div class="flex min-h-screen items-center justify-center bg-zinc-100 px-4 py-8 font-sans text-zinc-900">
        <main class="w-full max-w-md overflow-hidden rounded-xl border border-zinc-200 bg-white shadow-sm">
            <div class="flex items-center bg-zinc-900 px-6 py-5 sm:px-8">
                <AppLogo href="/admin/login" inverted />
            </div>

            <div class="flex flex-col gap-6 p-6 sm:p-8">
                <div class="flex flex-col gap-2">
                    <h1 class="text-2xl font-semibold tracking-tight">{{ title }}</h1>
                    <p class="text-sm text-zinc-600">{{ description }}</p>
                </div>

                <Toaster />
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
