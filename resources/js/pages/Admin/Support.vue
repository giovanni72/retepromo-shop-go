<script setup lang="ts">
import { Head } from '@inertiajs/vue3';
import { onMounted, ref } from 'vue';
import { jsonRequest } from '../../types/requests';

const props = defineProps<{ csrfToken: string; returnUrl: string | null }>();
const failed = ref(false);
onMounted(async () => {
    if (props.returnUrl) {
        window.close();
        return;
    }
    const token = window.location.hash.slice(1);
    window.history.replaceState(window.history.state, '', window.location.pathname);
    if (!token) {
        failed.value = true;
        return;
    }
    try {
        await jsonRequest('/admin/support', 'post', { token, _token: props.csrfToken });
        window.location.replace('/admin');
    } catch {
        failed.value = true;
    }
});
</script>

<template>
    <Head title="Assistenza negozio" />
    <main class="grid min-h-screen place-items-center bg-zinc-50 p-6 text-center">
        <section class="surface-frame max-w-md space-y-3 p-8">
            <h1 class="text-xl font-semibold">Assistenza negozio</h1>
            <div v-if="returnUrl" class="space-y-3">
                <p role="status">Assistenza terminata. Puoi chiudere questa scheda.</p>
                <a :href="returnUrl" class="font-semibold text-mare-800 underline">Torna al centrale</a>
            </div>
            <p v-else-if="failed" role="alert">
                Accesso non riuscito. Torna all’elenco dei negozi e riprova. Il codice è monouso e scade dopo 5 minuti.
            </p>
            <p v-else role="status">Apertura del pannello in corso…</p>
        </section>
    </main>
</template>
