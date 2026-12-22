<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminPanel.json';

import { computed } from 'vue';

import PageNav from '../../../components/PageNav.vue';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{ current?: string }>();
const base = '/admin/settings/taxes';
const links = [
    { key: 'settings', label: tr('VAT Preferences'), href: base, exact: true },
    { key: 'rates', label: tr('Tax rates'), href: base + '/rates' },
    { key: 'classes', label: tr('Tax classes'), href: base + '/classes' },
    { key: 'zones', label: tr('Taxation [3]'), href: base + '/zones' },
    { key: 'coverage', label: tr('Tax cover'), href: base + '/coverage' },
    { key: 'preview', label: tr('VAT simulator'), href: base + '/preview' },
    { key: 'overview', label: tr('Overview'), href: '/admin/catalog/taxes' },
];
const current = computed(() => links.find((link) => link.key === props.current)?.href);
</script>

<template>
    <PageNav :label="tr('Tax configuration')" :items="links" :current="current" />
</template>
