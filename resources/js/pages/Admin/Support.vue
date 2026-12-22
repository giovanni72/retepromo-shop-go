<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { Head } from '@inertiajs/vue3';
import { onMounted, ref } from 'vue';
import { jsonRequest } from '../../types/requests';

const tr = useInterfaceLanguage(messagesIT);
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
    <Head :title="tr('Shop service')" />
    <main class="grid min-h-screen place-items-center bg-zinc-50 p-6 text-center">
        <section class="surface-frame max-w-md space-y-3 p-8">
            <h1 class="text-xl font-semibold">{{ tr('Shop service') }}</h1>
            <div v-if="returnUrl" class="space-y-3">
                <p role="status">{{ tr('End of service. You can close this tab.') }}</p>
                <a :href="returnUrl" class="font-semibold text-mare-800 underline">{{
                    tr('Back to the central panel')
                }}</a>
            </div>
            <p v-else-if="failed" role="alert">
                {{
                    tr(
                        'Unsuccessful access. Return to the list of shops and try again. The code is unused and expires after 5 minutes.',
                    )
                }}
            </p>
            <p v-else role="status">{{ tr('Opening of the current panel…') }}</p>
        </section>
    </main>
</template>
