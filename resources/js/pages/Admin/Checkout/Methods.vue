<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminPanel.json';

import { Head } from '@inertiajs/vue3';
import ButtonLink from '../../../components/ButtonLink.vue';
import PageHeader from '../../../components/PageHeader.vue';

const tr = useInterfaceLanguage(messagesIT);
</script>

<template>
    <Head :title="tr('Checkout settings')" />
    <PageHeader :title="tr('Checkout settings')" :description="tr('Checkout options are now in the store settings.')" />
    <ButtonLink href="/admin/settings?section=checkout" class="w-fit">{{ tr('Open the Checkout tab') }}</ButtonLink>
</template>
