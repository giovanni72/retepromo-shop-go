<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';

import Card from '../components/Card.vue';
</script>

<template>
    <Head title="Home" />

    <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">Home</h1>

    <Card>
        <h2 class="text-lg font-semibold text-zinc-900">Promozioni della settimana</h2>
        <Link href="/promotions" class="w-fit font-medium text-brand-800 underline underline-offset-4">
            Scopri le promozioni
        </Link>
    </Card>
</template>
