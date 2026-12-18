<script setup lang="ts">
import { computed } from 'vue';

import PageNav from '../../../components/PageNav.vue';

const props = defineProps<{ current?: string }>();
const base = '/admin/settings/taxes';
const links = [
    { key: 'settings', label: 'Preferenze IVA', href: base, exact: true },
    { key: 'rates', label: 'Aliquote', href: base + '/rates' },
    { key: 'classes', label: 'Classi fiscali', href: base + '/classes' },
    { key: 'zones', label: 'Zone fiscali', href: base + '/zones' },
    { key: 'coverage', label: 'Copertura fiscale', href: base + '/coverage' },
    { key: 'preview', label: 'Simulatore IVA', href: base + '/preview' },
    { key: 'overview', label: 'Panoramica', href: '/admin/catalog/taxes' },
];
const current = computed(() => links.find((link) => link.key === props.current)?.href);
</script>

<template>
    <PageNav label="Configurazione fiscale" :items="links" :current="current" />
</template>
