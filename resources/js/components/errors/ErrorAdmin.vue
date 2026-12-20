<script setup lang="ts">
import { usePage } from '@inertiajs/vue3';
import { ref } from 'vue';
import type { errorText } from '../../pages/errorText';
import ErrorHeading from './ErrorHeading.vue';
const props = defineProps<{
    status: number;
    copy: ReturnType<typeof errorText>;
    method?: string;
    reference?: string;
}>();
const page = usePage();
const feedback = ref('');
async function copyReference() {
    if (!props.reference) return;
    try {
        await navigator.clipboard.writeText(props.reference);
        feedback.value = props.copy.t('Riferimento copiato', 'Reference copied');
    } catch {
        feedback.value = props.copy.t('Seleziona e copia il codice manualmente.', 'Select and copy the code manually.');
    }
}
</script>
<template>
    <div class="flex min-h-dvh flex-col bg-zinc-100">
        <header class="bg-zinc-900 px-6 py-5 font-semibold text-white">
            {{ page.props.name }}
            <span class="ml-2 font-normal text-zinc-300">{{ copy.t('Amministrazione', 'Administration') }}</span>
        </header>
        <main class="m-auto w-full max-w-xl p-4 text-center">
            <div class="rounded-2xl border border-zinc-200 bg-white px-5 py-10 shadow-sm sm:px-10">
                <ErrorHeading :status :copy :method />
                <div v-if="reference" class="mt-5 rounded-lg bg-zinc-50 p-4 text-sm">
                    <p>{{ copy.t('Riferimento errore', 'Error reference') }}</p>
                    <code class="my-2 block select-all break-all">{{ reference }}</code>
                    <button class="font-semibold text-brand-800 underline" @click="copyReference">
                        {{ copy.t('Copia riferimento', 'Copy reference') }}
                    </button>
                    <p role="status">{{ feedback }}</p>
                </div>
                <nav class="mt-7 flex flex-wrap items-center justify-center gap-5 text-sm font-semibold">
                    <a
                        class="rounded-lg bg-zinc-900 px-5 py-3 text-white hover:bg-zinc-700"
                        v-if="page.props.admin && status !== 401"
                        href="/admin"
                        >{{ copy.t('Vai alla dashboard', 'Go to dashboard') }}</a
                    >
                    <a
                        class="rounded-lg bg-zinc-900 px-5 py-3 text-white hover:bg-zinc-700"
                        v-else
                        href="/admin/login"
                        >{{ copy.t('Accedi', 'Sign in') }}</a
                    >
                    <a v-if="method === 'GET' && status >= 500" href="" class="underline">{{
                        copy.t('Ricarica la pagina', 'Reload page')
                    }}</a>
                    <a v-else href="/" class="underline">{{ copy.t('Vai al negozio', 'Go to store') }}</a>
                </nav>
            </div>
        </main>
    </div>
</template>
