<script setup lang="ts">
import { Form, Head } from '@inertiajs/vue3';

import AuthCard from '../../../components/AuthCard.vue';
import Button from '../../../components/Button.vue';

defineProps<{ email: string }>();
</script>

<template>
    <Head title="Conferma email" />

    <AuthCard title="Conferma il tuo indirizzo email">
        <p class="text-sm text-zinc-600">
            Per accedere al tuo account, apri il link inviato a <strong>{{ email }}</strong>.
        </p>
        <Form action="/verify-email" method="post" v-slot="{ processing }">
            <Button type="submit" icon="envelope" :disabled="processing">
                {{ processing ? 'Invio in corso…' : 'Invia un nuovo link' }}
            </Button>
        </Form>
        <Form action="/logout" method="post" v-slot="{ processing }">
            <Button type="submit" variant="cielo" :disabled="processing">Esci</Button>
        </Form>
    </AuthCard>
</template>
