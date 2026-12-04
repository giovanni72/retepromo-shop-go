<script setup lang="ts">
import { Link } from '@inertiajs/vue3';

defineProps<{ current?: string }>();
const base = '/admin/settings/taxes';
const links = [
    { key: 'settings', label: 'Preferenze IVA', href: base },
    { key: 'rates', label: 'Aliquote', href: base + '/rates' },
    { key: 'classes', label: 'Classi fiscali', href: base + '/classes' },
    { key: 'zones', label: 'Zone fiscali', href: base + '/zones' },
    { key: 'coverage', label: 'Copertura fiscale', href: base + '/coverage' },
    { key: 'preview', label: 'Simulatore IVA', href: base + '/preview' },
    { key: 'overview', label: 'Panoramica', href: '/admin/catalog/taxes' },
];
</script>

<template>
    <nav aria-label="Configurazione fiscale" class="flex flex-wrap gap-4 text-sm font-semibold text-brand-800">
        <template v-for="item in links" :key="item.key">
            <span v-if="current === item.key" aria-current="page" class="text-zinc-900">{{ item.label }}</span>
            <Link v-else :href="item.href" class="hover:underline">{{ item.label }}</Link>
        </template>
    </nav>
</template>
