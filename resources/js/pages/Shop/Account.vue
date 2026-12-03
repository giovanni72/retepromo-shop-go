<script setup lang="ts">
import { Form, Head, Link } from '@inertiajs/vue3';

import Button from '../../components/Button.vue';
import Card from '../../components/Card.vue';
import type { CustomerType } from '../../types/customer-fields';

defineProps<{
    profile: { firstName: string; lastName: string; email: string; phone: string | null; type: CustomerType };
}>();
</script>

<template>
    <Head title="Il mio account" />

    <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">Il mio account</h1>
    <div class="grid w-full max-w-4xl gap-4 md:grid-cols-2">
        <Card title="I miei dati">
            <template #actions>
                <Link href="/account/profile" class="text-sm font-medium text-brand-800 hover:underline">Modifica</Link>
            </template>
            <dl class="grid gap-4 sm:grid-cols-2">
                <div v-if="profile.firstName || profile.lastName">
                    <dt class="text-sm text-zinc-600">Nome e cognome</dt>
                    <dd>{{ profile.firstName }} {{ profile.lastName }}</dd>
                </div>
                <div class="min-w-0">
                    <dt class="text-sm text-zinc-600">Email</dt>
                    <dd class="break-words">{{ profile.email }}</dd>
                </div>
                <div v-if="profile.phone">
                    <dt class="text-sm text-zinc-600">Telefono</dt>
                    <dd>{{ profile.phone }}</dd>
                </div>
                <div>
                    <dt class="text-sm text-zinc-600">Tipo di cliente</dt>
                    <dd>{{ profile.type === 'business' ? 'Azienda' : 'Privato' }}</dd>
                </div>
            </dl>
            <Form action="/logout" method="post" v-slot="{ processing }">
                <Button type="submit" icon="logout" variant="cielo" :disabled="processing">Esci</Button>
            </Form>
        </Card>
        <div class="grid gap-4">
            <Card title="Indirizzi di spedizione">
                <Link href="/account/addresses" class="w-fit text-sm font-medium text-brand-800 hover:underline"
                    >Gestisci indirizzi</Link
                >
            </Card>
            <Card title="Dati di fatturazione">
                <Link href="/account/billing" class="w-fit text-sm font-medium text-brand-800 hover:underline"
                    >Gestisci fatturazione</Link
                >
            </Card>
        </div>
    </div>
</template>
