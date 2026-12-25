<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';
import type { Store } from '../../composables/shopProvisioning';
import { jsonRequest } from '../../types/requests';
import Button from '../Button.vue';
import PropertyRow from '../PropertyRow.vue';

const props = defineProps<{ store: Store; open: boolean }>();
defineEmits<{ toggle: [] }>();
const tr = useInterfaceLanguage(messagesIT);
type Settings = { model: string; version: number; revision: number };
const options: Record<string, string> = {
    'qwen4-35b': 'Qwen4 · 35B',
    'NemoChonk-Nano-95B-A7B-Preview-oQ4e-mtp': 'Mistral · 95B',
};
const state = ref<Settings>();
const selected = ref('qwen4-35b');
const password = ref('');
const product = ref('');
const output = ref('');
const error = ref('');
const busy = ref(false);
const saved = ref(false);
const scope = { domain: props.store.domain, reference: props.store.reference };

async function execute(action: 'load' | 'save' | 'preview') {
    if (busy.value) return;
    busy.value = true;
    error.value = '';
    output.value = '';
    saved.value = false;
    try {
        if (action === 'load') {
            state.value = await jsonRequest<Settings>('/admin/shops/ai?' + new URLSearchParams(scope));
            selected.value = state.value.model || 'qwen4-35b';
        } else if (state.value) {
            const data = { ...scope, revision: state.value.revision, version: state.value.version };
            if (action === 'save') {
                state.value = await jsonRequest<Settings>('/admin/shops/ai', 'put', {
                    ...data,
                    model: selected.value,
                    password: password.value,
                });
                saved.value = true;
            } else {
                const result = await jsonRequest<{ text: string }>('/admin/shops/ai/preview', 'post', {
                    ...data,
                    product: product.value,
                });
                output.value = result.text;
            }
        }
    } catch (e) {
        error.value = e instanceof Error ? e.message : tr('The operation failed.');
    } finally {
        password.value = '';
        busy.value = false;
    }
}
onMounted(() => execute('load'));
</script>
<template>
    <PropertyRow :label="tr('AI assistant')" :open="open">
        {{
            state?.model
                ? 'oMLX · ' + options[state.model]
                : state
                  ? tr('Not configured')
                  : busy
                    ? '…'
                    : tr('Unavailable')
        }}
        <template #actions
            ><Button size="sm" variant="secondary" :aria-expanded="open" @click="$emit('toggle')">{{
                tr('Configure LLM')
            }}</Button></template
        >
        <template #panel>
            <div class="grid gap-4">
                <form v-if="state" class="grid gap-3" @submit.prevent="execute('save')">
                    <p>
                        {{ tr('One local model for all AI operations in this store.') }}
                        <strong>{{ store.domain }}</strong>
                    </p>
                    <fieldset class="flex flex-wrap items-end gap-3" :disabled="busy">
                        <label
                            >{{ tr('LLM to use')
                            }}<select
                                v-model="selected"
                                class="form-field"
                                @change="
                                    saved = false;
                                    output = '';
                                "
                            >
                                <option v-for="(label, id) in options" :key="id" :value="id">{{ label }}</option>
                            </select></label
                        >
                        <label
                            >{{ tr('Central admin password')
                            }}<input
                                v-model="password"
                                class="form-field"
                                type="password"
                                required
                                autocomplete="current-password"
                        /></label>
                        <Button type="submit">{{ tr('Verify and activate') }}</Button>
                    </fieldset>
                    <p v-if="saved" role="status" class="font-medium text-emerald-800">
                        {{ tr('Connection verified and model saved.') }}
                    </p>
                </form>
                <form
                    v-if="state?.model && selected === state.model"
                    class="grid gap-2 border-t border-zinc-200 pt-3"
                    @submit.prevent="execute('preview')"
                >
                    <label
                        >{{ tr('Try a description without saving a product')
                        }}<textarea
                            v-model="product"
                            class="form-field"
                            rows="2"
                            maxlength="300"
                            required
                            :disabled="busy"
                            @input="output = ''"
                        />
                    </label>
                    <Button
                        class="justify-self-start"
                        variant="secondary"
                        type="submit"
                        :disabled="busy || !product.trim()"
                        >{{ tr('Generate preview') }}</Button
                    >
                    <p v-if="output" role="status" class="rounded-lg border border-zinc-200 bg-white p-3">
                        {{ output }}
                    </p>
                </form>
                <p v-if="busy" role="status">{{ tr('Checking local AI…') }}</p>
                <div v-if="error" class="flex flex-wrap items-center gap-3">
                    <p role="alert" class="text-red-700">{{ error }} {{ tr('Check oMLX and reload the settings.') }}</p>
                    <Button variant="secondary" @click="execute('load')">{{ tr('Reload') }}</Button>
                </div>
            </div>
        </template>
    </PropertyRow>
</template>
