<script setup lang="ts">
import { Form, usePage } from '@inertiajs/vue3';
import { computed } from 'vue';
import AppLogo from '../AppLogo.vue';
import { useStoreLanguage } from '../../composables/storeLanguage';
import type { errorText } from '../../pages/errorText';
import ErrorHeading from './ErrorHeading.vue';
const props = defineProps<{
    reference?: string;
    status: number;
    copy: ReturnType<typeof errorText>;
    method?: string;
}>();
const page = usePage();
const { path, text } = useStoreLanguage();
const missing = computed(() => [404, 410].includes(props.status));
const style = computed(() => page.props.storeStyle);
</script>
<template>
    <div
        class="store-shell flex min-h-dvh flex-col items-center bg-white px-5 py-8 text-zinc-800"
        :data-theme="style?.theme_id"
        :data-palette="style?.palette"
        :data-typography="style?.typography"
        :data-density="style?.density"
    >
        <AppLogo class="max-w-full" :href="path('/')" />
        <main class="my-auto w-full max-w-xl py-10 text-center">
            <ErrorHeading :status :copy :method />
            <p v-if="reference" class="mt-4 break-all text-sm text-zinc-600">
                {{ text('Riferimento errore', 'Error reference') }} <code class="select-all">{{ reference }}</code>
            </p>
            <Form
                v-if="missing"
                role="search"
                :action="path('/search')"
                method="get"
                class="mx-auto mt-7 flex max-w-md gap-2"
            >
                <input
                    required
                    type="search"
                    name="q"
                    maxlength="120"
                    :aria-label="text('Cerca prodotti', 'Search products')"
                    :placeholder="text('Nome o codice prodotto', 'Product name or code')"
                    class="form-field min-w-0 flex-1"
                />
                <button class="rounded-lg bg-brand-600 px-5 py-3 font-semibold text-white hover:bg-brand-800">
                    {{ text('Cerca', 'Search') }}
                </button>
            </Form>
            <nav
                class="mt-6 flex flex-wrap items-center justify-center gap-5 text-sm font-semibold text-brand-800 underline underline-offset-4"
            >
                <a v-if="missing" :href="path('/products')">{{ text('Esplora il catalogo', 'Browse catalogue') }}</a>
                <a v-else-if="status === 401" :href="path('/login')">{{ text('Accedi', 'Sign in') }}</a>
                <a v-else-if="method === 'GET' && (status >= 500 || status === 419)" href="">{{
                    text('Ricarica la pagina', 'Reload page')
                }}</a>
                <a :href="path('/')">{{ text('Vai alla home', 'Go to homepage') }}</a>
            </nav>
        </main>
        <a
            v-if="page.props.storeContact?.email"
            class="text-sm text-zinc-600 underline underline-offset-4"
            :href="'mailto:' + page.props.storeContact.email"
            >{{ text('Hai bisogno di aiuto? Contattaci', 'Need help? Contact us') }}</a
        >
    </div>
</template>
