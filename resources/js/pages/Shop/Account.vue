<script setup lang="ts">
import { Form, Head } from '@inertiajs/vue3';

import Button from '../../components/Button.vue';
import Card from '../../components/Card.vue';

defineProps<{ profile: { firstName: string; lastName: string; email: string; phone: string | null } }>();
</script>

<template>
    <Head title="Il mio account" />

    <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">Il mio account</h1>
    <div class="w-full max-w-xl">
        <Card title="I miei dati">
            <dl class="grid gap-4 sm:grid-cols-2">
                <div>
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
            </dl>
            <Form action="/logout" method="post" v-slot="{ processing }">
                <Button type="submit" icon="logout" variant="cielo" :disabled="processing">Esci</Button>
            </Form>
        </Card>
    </div>
</template>
