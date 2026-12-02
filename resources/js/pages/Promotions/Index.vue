<script setup lang="ts">
import { Head } from '@inertiajs/vue3';

import Card from '../../components/Card.vue';

const promotions = [
    { title: 'Weekend tech', discount: 20, description: 'Sconti su smartphone e accessori fino a domenica.' },
    { title: 'Casa e cucina', discount: 15, description: 'Piccoli elettrodomestici a prezzo ridotto.' },
    { title: 'Back to sport', discount: 30, description: 'Abbigliamento tecnico e attrezzatura fitness.' },
];
</script>

<template>
    <Head title="Promozioni" />

    <div class="flex flex-col gap-2">
        <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">Promozioni</h1>
        <p class="text-zinc-500">Le offerte attive questa settimana.</p>
    </div>

    <div class="grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
        <Card v-for="promotion in promotions" :key="promotion.title">
            <span class="w-fit rounded-full bg-brand-50 px-2.5 py-1 text-xs font-semibold text-brand-800">
                -{{ promotion.discount }}%
            </span>
            <h2 class="text-lg font-semibold text-zinc-900">{{ promotion.title }}</h2>
            <p class="text-sm text-zinc-500">{{ promotion.description }}</p>
        </Card>
    </div>
</template>
