<script setup lang="ts">
import { Head } from '@inertiajs/vue3';
import PageHeader from '../../../components/PageHeader.vue';
import PropertyGroup from '../../../components/PropertyGroup.vue';
import ShopAI from '../../../components/admin/ShopAI.vue';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminPanel.json';

const tr = useInterfaceLanguage(messagesIT);
const title = tr('Artificial intelligence');
</script>

<template>
    <Head :title="title" />
    <PageHeader
        :title="title"
        :description="
            tr('Choose the model and request limits for the central catalogue. Each store has its own settings.')
        "
    />
    <PropertyGroup :title="tr('Central catalogue')" class="rounded-xl border border-zinc-200 bg-white">
        <ShopAI />
    </PropertyGroup>
</template>
