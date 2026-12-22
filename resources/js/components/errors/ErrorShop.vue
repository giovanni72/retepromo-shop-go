<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';

import { Form, usePage } from '@inertiajs/vue3';
import { computed } from 'vue';
import AppLogo from '../AppLogo.vue';
import { useStoreLanguage } from '../../composables/storeLanguage';
import type { errorText } from '../../pages/errorText';
import ErrorHeading from './ErrorHeading.vue';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    reference?: string;
    status: number;
    copy: ReturnType<typeof errorText>;
    method?: string;
}>();
const page = usePage();
const { path } = useStoreLanguage();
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
                {{ tr('Error reference') }} <code class="select-all">{{ reference }}</code>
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
                    :aria-label="tr('Search products')"
                    :placeholder="tr('Product name or code')"
                    class="form-field min-w-0 flex-1"
                />
                <button class="rounded-lg bg-brand-600 px-5 py-3 font-semibold text-white hover:bg-brand-800">
                    {{ tr('Search') }}
                </button>
            </Form>
            <nav
                class="mt-6 flex flex-wrap items-center justify-center gap-5 text-sm font-semibold text-brand-800 underline underline-offset-4"
            >
                <a v-if="missing" :href="path('/products')">{{ tr('Browse catalogue') }}</a>
                <a v-else-if="status === 401" :href="path('/login')">{{ tr('Sign in') }}</a>
                <a v-else-if="method === 'GET' && (status >= 500 || status === 419)" href="">{{ tr('Reload page') }}</a>
                <a :href="path('/')">{{ tr('Go to homepage') }}</a>
            </nav>
        </main>
        <a
            v-if="page.props.storeContact?.email"
            class="text-sm text-zinc-600 underline underline-offset-4"
            :href="'mailto:' + page.props.storeContact.email"
            >{{ tr('Need help? Contact us') }}</a
        >
    </div>
</template>
