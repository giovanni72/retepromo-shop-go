<script setup lang="ts">
import { Head } from '@inertiajs/vue3';
import ButtonLink from '../../../components/ButtonLink.vue';
import PageHeader from '../../../components/PageHeader.vue';
</script>

<template>
    <Head title="Impostazioni checkout" />
    <PageHeader
        title="Impostazioni checkout"
        description="Le opzioni di checkout sono ora nelle impostazioni del negozio."
    />
    <ButtonLink href="/admin/settings?section=checkout" class="w-fit">Apri la scheda Checkout</ButtonLink>
</template>
