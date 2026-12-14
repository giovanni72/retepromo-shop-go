<script setup lang="ts">
import { computed, ref } from 'vue';
import { Head, Link, usePage } from '@inertiajs/vue3';
import AppLogo from '../components/AppLogo.vue';
import Icon from '../components/Icon.vue';
import Stores from './Stores.vue';
import Products from './Products.vue';
import type { Report } from './types';
const props = defineProps<{ report: Report }>();
const page = usePage();
const open = ref(false);
const nav = [
    { label: 'Negozi', icon: 'home', href: '/', key: 'stores' },
    { label: 'Prodotti', icon: 'box', href: '/catalog', key: 'products' },
    { label: 'Importazioni Koala', icon: 'refresh', href: '/catalog?view=imports', key: 'imports' },
    { label: 'Colori', icon: 'tag', href: '/catalog?view=imports&category=colors', key: 'colors' },
    { label: 'Categorie', icon: 'folder', href: '/catalog?view=categories', key: 'categories' },
    { label: 'Opzioni e specifiche', icon: 'list', href: '/catalog?view=options', key: 'options' },
    { label: 'Marchi', icon: 'tag', href: '/catalog?view=brands', key: 'brands' },
    { label: 'Listini e varianti', icon: 'list', href: '/catalog?view=prices', key: 'prices' },
    { label: 'Libreria immagini', icon: 'image', href: '/catalog?view=images', key: 'images' },
    { label: 'Storico revisioni', icon: 'refresh', href: '/catalog?view=history', key: 'history' },
] as const;
const current = computed(() =>
    page.url.startsWith('/catalog?view=imports&category=colors')
        ? nav.find((n) => n.key === 'colors')!
        : page.url.startsWith('/catalog')
          ? (nav.slice(1).find((n) => n.key === new URL(page.url, location.origin).searchParams.get('view')) ?? nav[1])
          : nav[0],
);
const title = computed(() => (props.report.Catalog?.Products[0]?.Detail ? 'Scheda prodotto' : current.value.label));
</script>
<template>
    <Head :title="title + ' · RetePromo SaaS'" />
    <div class="min-h-screen bg-zinc-100 font-sans text-sm text-zinc-700" @keydown.esc="open = false">
        <button
            v-if="open"
            class="fixed inset-0 z-40 bg-zinc-900/50 lg:hidden"
            aria-label="Chiudi menu"
            @click="open = false"
        ></button>
        <aside
            class="admin-sidebar-surface fixed inset-y-0 left-0 z-50 flex w-60 flex-col transition-transform lg:translate-x-0"
            :class="open ? 'translate-x-0' : '-translate-x-full'"
        >
            <div class="flex h-16 items-center justify-between px-5">
                <AppLogo inverted /><button class="lg:hidden" aria-label="Chiudi menu" @click="open = false">
                    <Icon name="close" />
                </button>
            </div>
            <nav class="flex grow flex-col gap-[3px] overflow-y-auto px-3 py-4" aria-label="Piattaforma">
                <template v-for="item in nav" :key="item.key">
                    <p
                        v-if="item.key === 'products' || item.key === 'stores'"
                        class="px-2 pb-2 text-[11px] font-semibold tracking-widest text-white/55 uppercase"
                        :class="{ 'mt-6': item.key === 'products' }"
                    >
                        {{ item.key === 'products' ? 'Catalogo centrale' : 'Piattaforma' }}
                    </p>
                    <Link
                        :href="item.href"
                        class="admin-menu-row"
                        :aria-current="current.key === item.key ? 'page' : undefined"
                        @click="open = false"
                        ><Icon :name="item.icon" size="md" />{{ item.label }}</Link
                    >
                </template>
            </nav>
            <div class="mx-4 border-t border-white/15 py-5 text-xs text-white/65">Amministrazione SaaS</div>
        </aside>
        <div class="min-h-screen lg:pl-60">
            <header
                class="sticky top-0 z-30 flex h-16 items-center gap-4 border-b border-zinc-200 bg-white/90 px-4 backdrop-blur sm:px-6"
            >
                <button aria-label="Apri menu" class="lg:hidden" @click="open = true"><Icon name="menu" /></button>
                <h1 class="grow truncate text-base font-semibold text-zinc-900">{{ title }}</h1>
                <span class="flex items-center gap-2 font-medium"
                    ><span class="grid size-8 place-items-center rounded-full bg-zinc-100"
                        ><Icon name="users" size="md" /></span
                    >Operatore</span
                >
            </header>
            <main class="flex flex-col gap-6 p-4 sm:p-6 lg:p-8">
                <p
                    v-if="report.Message"
                    role="status"
                    class="surface-frame p-4"
                    :class="report.Failed ? 'text-red-700' : 'text-mare-800'"
                >
                    {{ report.Domain }} {{ report.Message }}
                </p>
                <Products
                    v-if="report.Catalog"
                    :key="page.url + report.Catalog.Revision"
                    :catalog="report.Catalog"
                    :view="current.key === 'colors' ? 'imports' : current.key"
                />
                <Stores v-else-if="current.key === 'stores'" :report="report" />
            </main>
        </div>
    </div>
</template>
