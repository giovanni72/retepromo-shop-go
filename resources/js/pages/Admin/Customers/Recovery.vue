<script setup lang="ts">
import Alert from '../../../components/Alert.vue';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head } from '@inertiajs/vue3';
import PageHeader from '../../../components/PageHeader.vue';
import { onMounted, ref } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormInput from '../../../components/FormInput.vue';
import { useAdminLanguage } from '../../../composables/adminLanguage';

const props = defineProps<{
    active: boolean;
    email: string;
    action: string;
    back: string;
    revision: number;
    csrfToken: string;
    code?: string;
    resetURL?: string;
    issues?: Record<string, string[]>;
}>();

const { t } = useAdminLanguage();
const error = (key: string) => props.issues?.[key]?.[0];
const canCopy = ref(false);
const notice = ref('');
onMounted(() => {
    canCopy.value = Boolean(navigator.clipboard && props.code);
});
async function copyCode() {
    if (!props.code) return;
    try {
        await navigator.clipboard.writeText(props.code);
        notice.value = t('Codice copiato.', 'Code copied.');
    } catch {
        notice.value = t('Seleziona il codice per copiarlo.', 'Select the code to copy it.');
    }
}
</script>

<template>
    <Head :title="t('Recupero assistito', 'Assisted recovery')" />
    <PageHeader
        :title="t('Recupero assistito', 'Assisted recovery')"
        :back-href="back"
        :back-label="t('Scheda cliente', 'Customer record')"
        :description="
            t(
                'Codice monouso per aiutare un cliente verificato a reimpostare la password.',
                'One-time code to help a verified customer reset their password.',
            )
        "
    />
    <Card v-if="code" :title="t('Codice generato', 'Recovery code created')" icon="refresh">
        <p class="text-sm text-zinc-700">
            {{
                t(
                    'Consegna il codice al cliente verificato. Il codice vale 30 minuti e si usa una sola volta.',
                    'Give the code to the verified customer. It is valid for 30 minutes and can be used once.',
                )
            }}
        </p>
        <FormInput
            id="customer-recovery-code"
            :label="t('Codice di recupero', 'Recovery code')"
            :value="code"
            autocomplete="off"
            :spellcheck="false"
            readonly
            class="font-mono"
        />
        <div class="flex flex-wrap items-center gap-4">
            <Button v-if="canCopy" variant="secondary" @click="copyCode">
                {{ t('Copia codice', 'Copy code') }}
            </Button>
            <a v-if="resetURL" :href="resetURL" class="text-sm font-medium text-mare-800 hover:underline">
                {{ t('Pagina per usare il codice', 'Use the code on the storefront') }}
            </a>
        </div>
        <p v-if="notice" role="status" class="text-sm text-zinc-700">{{ notice }}</p>
    </Card>
    <Card v-else :title="t('Recupero assistito', 'Assisted recovery')" icon="refresh">
        <p class="break-words text-sm font-semibold text-zinc-800">{{ email }}</p>
        <Alert v-if="error('revision')" tone="error">
            {{ error('revision') }}
            <a :href="action" class="block w-fit font-semibold underline">{{
                t('Riapri la scheda', 'Reopen the form')
            }}</a>
        </Alert>
        <p v-else-if="!active" class="text-sm text-zinc-700">
            {{ t('Riattiva l’account prima di generare un codice.', 'Reactivate the account before creating a code.') }}
        </p>
        <form v-else :action="action" method="post" class="grid gap-3">
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="revision" :value="revision" />
            <p class="text-sm text-zinc-700">
                {{
                    t(
                        'Generare un codice revoca le sessioni attive del cliente.',
                        'Creating a code signs the customer out of their active sessions.',
                    )
                }}
            </p>
            <label class="flex items-center gap-2 text-sm">
                <FormCheckbox name="confirm" value="true" required />
                {{ t('Ho verificato l’identità del cliente', 'I verified the customer’s identity') }}
            </label>
            <Alert v-if="error('confirm') || error('active')" tone="error">
                {{ error('confirm') || error('active') }}
            </Alert>
            <Button type="submit" class="w-fit">{{ t('Genera codice di recupero', 'Create recovery code') }}</Button>
        </form>
    </Card>
</template>
