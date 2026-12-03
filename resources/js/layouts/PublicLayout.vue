<script setup lang="ts">
import { Link, usePage } from '@inertiajs/vue3';
import { computed, ref, watch } from 'vue';

import AppLogo from '../components/AppLogo.vue';
import Toaster from '../components/Toaster.vue';
import Icon from '../components/Icon.vue';
import NavLink from '../components/NavLink.vue';
import type { NavItem } from '../types/navigation';

const navigation: NavItem[] = [
    { label: 'Home', href: '/' },
    { label: 'Prodotti', href: '/products' },
    { label: 'Promozioni', href: '/promotions' },
    { label: 'Contatti', href: '/contacts' },
];

const page = usePage();
const accountLink = computed(() =>
    page.props.customer ? { label: 'Il mio account', href: '/account' } : { label: 'Accedi', href: '/login' },
);
const menuOpen = ref(false);
const year = new Date().getFullYear();

watch(
    () => page.url,
    () => (menuOpen.value = false),
);
</script>

<template>
    <div class="flex min-h-screen flex-col bg-zinc-50 font-sans text-zinc-700">
        <header class="sticky top-0 z-30 border-b border-zinc-200/80 bg-white/80 backdrop-blur">
            <div class="mx-auto flex h-16 max-w-6xl items-center justify-between gap-6 px-4 sm:px-6">
                <AppLogo />

                <nav class="hidden items-center gap-1 md:flex" aria-label="Navigazione principale">
                    <NavLink v-for="item in navigation" :key="item.href" :item="item" />
                </nav>

                <div class="flex items-center gap-2">
                    <Link
                        :href="accountLink.href"
                        class="hidden rounded-lg bg-zinc-900 px-3.5 py-2 text-sm font-medium text-white transition-colors hover:bg-zinc-700 sm:inline-flex"
                    >
                        {{ accountLink.label }}
                    </Link>
                    <button
                        type="button"
                        class="grid size-9 place-items-center rounded-lg text-zinc-600 hover:bg-zinc-100 md:hidden"
                        :aria-expanded="menuOpen"
                        aria-controls="mobile-menu"
                        aria-label="Apri menu"
                        @click="menuOpen = !menuOpen"
                    >
                        <Icon :name="menuOpen ? 'close' : 'menu'" />
                    </button>
                </div>
            </div>

            <nav
                v-show="menuOpen"
                id="mobile-menu"
                class="flex flex-col gap-1 border-t border-zinc-200 px-4 py-3 md:hidden"
                aria-label="Navigazione mobile"
            >
                <NavLink v-for="item in navigation" :key="item.href" :item="item" />
                <NavLink :item="accountLink" />
            </nav>
        </header>

        <main class="mx-auto flex w-full max-w-6xl grow flex-col gap-6 px-4 py-10 sm:px-6">
            <Toaster />
            <slot />
        </main>

        <footer class="border-t border-zinc-200 bg-white">
            <div class="mx-auto grid max-w-6xl gap-8 px-4 py-10 sm:grid-cols-3 sm:px-6">
                <div class="flex flex-col gap-3">
                    <AppLogo />
                    <p class="text-sm text-zinc-500">Le migliori promozioni, selezionate per te.</p>
                </div>
                <div class="flex flex-col gap-2 text-sm">
                    <h2 class="font-semibold text-zinc-900">Esplora</h2>
                    <Link
                        v-for="item in navigation"
                        :key="item.href"
                        :href="item.href"
                        class="text-zinc-500 hover:text-zinc-900"
                    >
                        {{ item.label }}
                    </Link>
                </div>
                <div class="flex flex-col gap-2 text-sm">
                    <h2 class="font-semibold text-zinc-900">Informazioni</h2>
                    <Link href="/privacy" class="text-zinc-500 hover:text-zinc-900">Privacy</Link>
                    <Link href="/terms" class="text-zinc-500 hover:text-zinc-900">Termini e condizioni</Link>
                </div>
            </div>
            <div class="border-t border-zinc-100 py-5 text-center text-xs text-zinc-400">
                © {{ year }} {{ page.props.name }}. Tutti i diritti riservati.
            </div>
        </footer>
    </div>
</template>
