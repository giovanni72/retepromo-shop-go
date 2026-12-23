<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import ModelInput from '../catalog/ModelInput.vue';
import { ref } from 'vue';

import Icon from '../Icon.vue';
import Button from '../Button.vue';
import { jsonRequest } from '../../types/requests';

const tr = useInterfaceLanguage(messagesIT);
type ReadinessChange = {
    id: string;
    digest: string;
    installation: string;
    required: boolean;
};

const props = defineProps<{ required: boolean; change?: ReadinessChange }>();
const emit = defineEmits<{ changed: [] }>();
const showing = ref(false);
const password = ref('');
const saving = ref(false);
const error = ref('');

function cancel() {
    showing.value = false;
    password.value = '';
    error.value = '';
}

async function submit() {
    const change = props.change;
    if (!change || saving.value) return;
    saving.value = true;
    error.value = '';
    try {
        await jsonRequest('/admin/modules/readiness', 'put', {
            ...change,
            required: !change.required,
            password: password.value,
        });
        cancel();
        emit('changed');
    } catch (cause) {
        error.value = cause instanceof Error ? cause.message : tr("Can't update the form availability.");
    } finally {
        password.value = '';
        saving.value = false;
    }
}
</script>

<template>
    <details class="group/readiness text-sm" @toggle="!($event.target as HTMLDetailsElement).open && cancel()">
        <summary
            class="flex w-fit cursor-pointer list-none items-center gap-1.5 text-xs font-medium text-zinc-600 hover:text-mare-800 [&::-webkit-details-marker]:hidden"
        >
            <Icon name="chevron-down" size="sm" class="transition-transform group-open/readiness:rotate-180" />
            {{ tr('·') }} {{ required ? tr('Necessary') : tr('Accessories') }}
        </summary>
        <div class="mt-2 grid max-w-xl justify-items-start gap-3 rounded-lg bg-zinc-50 p-4">
            <p class="text-zinc-700">
                {{
                    required
                        ? tr('If the enabled form does not respond, the store is not available.')
                        : tr('The store remains available even if the module does not respond.')
                }}
            </p>
            <p v-if="change?.id === 'product-configurator'" class="text-zinc-600">
                {{
                    tr(
                        'If the configurator is accessory, you can continue to sell ordinary items. Configurations will still require recalculation.',
                    )
                }}
            </p>
            <Button v-if="change && !showing" type="button" size="sm" variant="secondary" @click="showing = true">
                {{ required ? tr('Rendi accessorio', 'Make optional') : tr('Make it necessary') }}
            </Button>

            <form v-if="change && showing" class="grid gap-3" @submit.prevent="submit">
                <p class="text-sm text-zinc-700">
                    {{
                        required
                            ? tr('If the module stops responding, the store can continue to serve customers.')
                            : tr('When the module is enabled, it must respond because the store is ready.')
                    }}
                </p>
                <ModelInput
                    :id="`module-readiness-password-${change.id}`"
                    :label="tr('Confirm with your password')"
                    :error="error"
                    v-model="password"
                    type="password"
                    autocomplete="current-password"
                    required
                />
                <div class="flex flex-wrap gap-2">
                    <Button type="submit" :disabled="saving">{{ tr('Confirm availability') }}</Button>
                    <Button type="button" variant="secondary" :disabled="saving" @click="cancel">{{
                        tr('Cancel')
                    }}</Button>
                </div>
            </form>
        </div>
    </details>
</template>
