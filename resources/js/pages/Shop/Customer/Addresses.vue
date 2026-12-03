<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';

import Badge from '../../../components/Badge.vue';
import Card from '../../../components/Card.vue';

defineProps<{ addresses: { id: number; label: string; isDefault: boolean }[]; limit: number }>();
</script>

<template>
    <Head title="Indirizzi di spedizione" />
    <div class="flex w-full max-w-2xl flex-col gap-4">
        <Link href="/account" class="w-fit text-sm font-medium text-brand-800 hover:underline"
            >Torna al mio account</Link
        >
        <div class="flex flex-wrap items-center justify-between gap-3">
            <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">Indirizzi di spedizione</h1>
            <Link
                v-if="addresses.length < limit"
                href="/account/addresses/create"
                class="inline-flex min-h-11 items-center rounded-lg border border-brand-800 px-4 text-sm font-semibold text-brand-800 hover:bg-brand-50"
            >
                Nuovo indirizzo
            </Link>
        </div>
        <Card>
            <p v-if="addresses.length === 0" class="text-sm text-zinc-600">Non hai ancora salvato indirizzi.</p>
            <ul v-else class="divide-y divide-zinc-100">
                <li
                    v-for="address in addresses"
                    :key="address.id"
                    class="flex flex-wrap items-center justify-between gap-3 py-3"
                >
                    <div class="flex min-w-0 flex-wrap items-center gap-2">
                        <span class="break-all font-medium text-zinc-900">{{ address.label }}</span>
                        <Badge v-if="address.isDefault">Predefinito</Badge>
                    </div>
                    <Link
                        :href="`/account/addresses/${address.id}/edit`"
                        :aria-label="`Modifica l’indirizzo ${address.label}`"
                        class="text-sm font-medium text-brand-800 hover:underline"
                    >
                        Modifica
                    </Link>
                </li>
            </ul>
        </Card>
    </div>
</template>
