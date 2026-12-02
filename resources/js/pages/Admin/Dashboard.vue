<script setup lang="ts">
import { Head, setLayoutProps } from '@inertiajs/vue3';

import Card from '../../components/Card.vue';

setLayoutProps({ title: 'Dashboard' });

const stats = [
    { label: 'Ordini oggi', value: '24' },
    { label: 'Fatturato mese', value: '€ 12.480' },
    { label: 'Promozioni attive', value: '7' },
    { label: 'Nuovi clienti', value: '38' },
];

const orders = [
    { id: '#1042', customer: 'Mario Rossi', total: '€ 89,90', status: 'Spedito' },
    { id: '#1041', customer: 'Laura Bianchi', total: '€ 154,00', status: 'In lavorazione' },
    { id: '#1040', customer: 'Paolo Verdi', total: '€ 42,50', status: 'Consegnato' },
];
</script>

<template>
    <Head title="Dashboard" />

    <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <Card v-for="stat in stats" :key="stat.label">
            <p class="text-sm text-zinc-500">{{ stat.label }}</p>
            <p class="text-2xl font-semibold tracking-tight text-zinc-900">{{ stat.value }}</p>
        </Card>
    </div>

    <Card title="Ultimi ordini">
        <table class="w-full text-left text-sm">
            <thead class="text-xs text-zinc-400 uppercase">
                <tr>
                    <th class="pb-3 font-medium">Ordine</th>
                    <th class="pb-3 font-medium">Cliente</th>
                    <th class="pb-3 font-medium">Totale</th>
                    <th class="pb-3 font-medium">Stato</th>
                </tr>
            </thead>
            <tbody class="divide-y divide-zinc-100">
                <tr v-for="order in orders" :key="order.id">
                    <td class="py-3 font-medium text-zinc-900">{{ order.id }}</td>
                    <td class="py-3">{{ order.customer }}</td>
                    <td class="py-3">{{ order.total }}</td>
                    <td class="py-3">{{ order.status }}</td>
                </tr>
            </tbody>
        </table>
    </Card>
</template>
