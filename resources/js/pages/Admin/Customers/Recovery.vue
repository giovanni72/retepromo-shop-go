<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminCustomers.json';

import Alert from '../../../components/Alert.vue';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head } from '@inertiajs/vue3';
import PageHeader from '../../../components/PageHeader.vue';
import { onMounted, ref } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormInput from '../../../components/FormInput.vue';

const tr = useInterfaceLanguage(messagesIT);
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
        notice.value = tr('Code copied.');
    } catch {
        notice.value = tr('Select the code to copy it.');
    }
}
</script>

<template>
    <Head :title="tr('Assisted recovery')" />
    <PageHeader
        :title="tr('Assisted recovery')"
        :back-href="back"
        :back-label="tr('Customer record')"
        :description="tr('One-time code to help a verified customer reset their password.')"
    />
    <Card v-if="code" :title="tr('Recovery code created')" icon="refresh">
        <p class="text-sm text-zinc-700">
            {{ tr('Give the code to the verified customer. It is valid for 30 minutes and can be used once.') }}
        </p>
        <FormInput
            id="customer-recovery-code"
            :label="tr('Recovery code')"
            :value="code"
            autocomplete="off"
            :spellcheck="false"
            readonly
            class="font-mono"
        />
        <div class="flex flex-wrap items-center gap-4">
            <Button v-if="canCopy" variant="secondary" @click="copyCode">
                {{ tr('Copy code') }}
            </Button>
            <a v-if="resetURL" :href="resetURL" class="text-sm font-medium text-mare-800 hover:underline">
                {{ tr('Use the code on the storefront') }}
            </a>
        </div>
        <p v-if="notice" role="status" class="text-sm text-zinc-700">{{ notice }}</p>
    </Card>
    <Card v-else :title="tr('Assisted recovery')" icon="refresh">
        <p class="break-words text-sm font-semibold text-zinc-800">{{ email }}</p>
        <Alert v-if="error('revision')" tone="error">
            {{ error('revision') }}
            <a :href="action" class="block w-fit font-semibold underline">{{ tr('Reopen the form') }}</a>
        </Alert>
        <p v-else-if="!active" class="text-sm text-zinc-700">
            {{ tr('Reactivate the account before creating a code.') }}
        </p>
        <form v-else :action="action" method="post" class="grid gap-3">
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="revision" :value="revision" />
            <p class="text-sm text-zinc-700">
                {{ tr('Creating a code signs the customer out of their active sessions.') }}
            </p>
            <label class="flex items-center gap-2 text-sm">
                <FormCheckbox name="confirm" value="true" required />
                {{ tr('I verified the customer’s identity') }}
            </label>
            <Alert v-if="error('confirm') || error('active')" tone="error">
                {{ error('confirm') || error('active') }}
            </Alert>
            <Button type="submit" class="w-fit">{{ tr('Create recovery code') }}</Button>
        </form>
    </Card>
</template>
