<script setup lang="ts">
import { Link, usePage } from '@inertiajs/vue3';
import { ref, watch } from 'vue';

import FlashStatus from '../components/FlashStatus.vue';
import Icon from '../components/Icon.vue';
import NavLink from '../components/NavLink.vue';
import type { NavItem } from '../types/navigation';

defineProps<{ title?: string }>();

const navigation: NavItem[] = [
    { label: 'Dashboard', href: '/admin', icon: 'dashboard', exact: true },
    { label: 'Componenti', href: '/admin/components', icon: 'box' },
];

const page = usePage();
const sidebarOpen = ref(false);

watch(
    () => page.url,
    () => (sidebarOpen.value = false),
);
</script>

<template>
    <div class="min-h-screen bg-zinc-100 font-sans text-zinc-700">
        <div
            v-show="sidebarOpen"
            class="fixed inset-0 z-40 bg-zinc-900/50 lg:hidden"
            aria-hidden="true"
            @click="sidebarOpen = false"
        ></div>

        <aside
            :class="[
                'fixed inset-y-0 left-0 z-50 flex w-64 flex-col bg-zinc-900 transition-transform lg:translate-x-0',
                sidebarOpen ? 'translate-x-0' : '-translate-x-full',
            ]"
        >
            <div class="flex h-16 items-center justify-between gap-2.5 px-5">
                <Link href="/admin" class="flex items-center gap-2.5 font-semibold tracking-tight text-white">
                    <span class="grid size-8 place-items-center rounded-lg bg-brand-500 text-sm font-bold">
                        {{ page.props.name.charAt(0) }}
                    </span>
                    {{ page.props.name }}
                </Link>
                <button
                    type="button"
                    class="grid size-8 place-items-center rounded-lg text-zinc-400 hover:text-white lg:hidden"
                    aria-label="Chiudi menu"
                    @click="sidebarOpen = false"
                >
                    <Icon name="close" />
                </button>
            </div>

            <nav class="flex grow flex-col gap-1 overflow-y-auto px-3 py-4" aria-label="Navigazione amministrazione">
                <NavLink v-for="item in navigation" :key="item.href" :item="item" variant="side" />
                <div class="mt-auto flex flex-col gap-1 border-t border-white/10 pt-4">
                    <NavLink :item="{ label: 'Vai al sito', href: '/', icon: 'external' }" variant="side" />
                    <Link
                        href="/admin/logout"
                        method="post"
                        as="button"
                        type="button"
                        class="flex items-center gap-3 rounded-lg px-3 py-2.5 text-sm font-medium text-zinc-400 transition-colors hover:bg-white/5 hover:text-white"
                    >
                        <Icon name="logout" />
                        Esci
                    </Link>
                </div>
            </nav>
        </aside>

        <div class="flex min-h-screen flex-col lg:pl-64">
            <header
                class="sticky top-0 z-30 flex h-16 items-center gap-4 border-b border-zinc-200 bg-white/80 px-4 backdrop-blur sm:px-6"
            >
                <button
                    type="button"
                    class="grid size-9 place-items-center rounded-lg text-zinc-600 hover:bg-zinc-100 lg:hidden"
                    aria-label="Apri menu"
                    @click="sidebarOpen = true"
                >
                    <Icon name="menu" />
                </button>
                <h1 class="grow truncate text-base font-semibold text-zinc-900">{{ title }}</h1>
                <span v-if="page.props.admin" class="max-w-[40%] truncate text-sm font-medium text-zinc-600">
                    {{ page.props.admin.name }}
                </span>
            </header>

            <main class="flex grow flex-col gap-6 p-4 sm:p-6 lg:p-8">
                <FlashStatus />
                <slot />
            </main>
        </div>
    </div>
</template>
