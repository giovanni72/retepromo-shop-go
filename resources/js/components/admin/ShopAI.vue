<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import modelList from '../../../../internal/shopmodules/ai_models.json';
import messagesIT from '../../../translations/ui/adminPanel.json';
import { jsonRequest } from '../../types/requests';
import Alert from '../Alert.vue';
import Button from '../Button.vue';
import PropertyRow from '../PropertyRow.vue';

const props = defineProps<{
    store?: { domain: string; reference: string };
    node?: string;
    generation?: number;
    open: boolean;
}>();
defineEmits<{ toggle: [] }>();
const tr = useInterfaceLanguage(messagesIT);
type Policy = { backend: string; parallel: number; queue: number; wait: number; timeout: number };
type Settings = { inference_id: string; policy: Policy; model: string; version: number; revision: number };
const options = Object.fromEntries(modelList.map((model) => [model.id, model.label]));
const conflict = ref(false);
const state = ref<Settings>();
const selected = ref(modelList[0].id);
const policy = ref<Policy>();
const limits = [
    ['parallel', tr('Concurrent requests'), 1, 4],
    ['queue', tr('Queue capacity'), 1, 32],
    ['wait', tr('Maximum wait (s)'), 1, 8],
    ['timeout', tr('Search timeout (s)'), 5, 40],
] as const;
type Stats = {
    requests: number;
    completed: number;
    running: number;
    waiting: number;
    input: number;
    output: number;
    milliseconds: number;
    failures: Record<string, number>;
    last: string;
};
const stats = ref<Stats>();
const unavailable = ref(false);
const refreshing = ref(false);
async function refreshStats() {
    if (refreshing.value) return;
    refreshing.value = true;
    try {
        stats.value = await jsonRequest<Stats>('/admin/shops/ai?' + new URLSearchParams({ ...scope, stats: 'true' }));
        unavailable.value = false;
    } catch {
        stats.value = undefined;
        unavailable.value = true;
    } finally {
        refreshing.value = false;
    }
}
const password = ref('');
const product = ref('');
const output = ref('');
const error = ref('');
const busy = ref(false);
const saved = ref(false);
const scope: Record<string, string> = props.store
    ? { domain: props.store.domain, reference: props.store.reference }
    : { domain: '@catalog', reference: '' };
if (props.node && props.generation) {
    scope.node = props.node;
    scope.generation = String(props.generation);
}

async function execute(action: 'load' | 'save' | 'preview') {
    if (busy.value) return;
    busy.value = true;
    error.value = '';
    conflict.value = false;
    output.value = '';
    saved.value = false;
    try {
        if (action === 'load') {
            state.value = await jsonRequest<Settings>('/admin/shops/ai?' + new URLSearchParams(scope));
            policy.value = { ...state.value.policy };
            selected.value = state.value.model || modelList[0].id;
        } else if (state.value) {
            const data = {
                ...scope,
                generation: props.generation ?? 0,
                revision: state.value.revision,
                version: state.value.version,
            };
            if (action === 'save') {
                state.value = await jsonRequest<Settings>('/admin/shops/ai', 'put', {
                    ...data,
                    model: selected.value,
                    policy: policy.value,
                    password: password.value,
                });
                saved.value = true;
                void refreshStats();
            } else {
                const result = await jsonRequest<{ text: string }>('/admin/shops/ai/preview', 'post', {
                    ...data,
                    product: product.value,
                });
                output.value = result.text;
                void refreshStats();
            }
        }
    } catch (e) {
        conflict.value = e instanceof Error && e.cause === 409;
        error.value = conflict.value
            ? tr('Inference settings changed. Reload before saving.')
            : e instanceof Error
              ? e.message
              : tr('The operation failed.');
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
                        <template v-if="store">{{
                            tr('One local model for all AI operations in this store.')
                        }}</template>
                        <strong>{{ store?.domain ?? tr('Central catalogue') }}</strong>
                    </p>
                    <fieldset
                        v-if="policy"
                        class="grid gap-3 sm:grid-cols-2"
                        :disabled="busy"
                        @input="
                            saved = false;
                            output = '';
                        "
                    >
                        <legend class="mb-2 text-sm font-medium">
                            {{ tr('Dedicated inference') }} · <code class="break-all">{{ state.inference_id }}</code>
                        </legend>
                        <label class="col-span-full"
                            >{{ tr('Local backend alias')
                            }}<input
                                v-model.trim="policy.backend"
                                required
                                pattern="[a-z][a-z0-9_\-]{0,31}"
                                class="form-field"
                                maxlength="32"
                        /></label>
                        <label v-for="[field, label, min, max] in limits" :key="field"
                            >{{ label
                            }}<input
                                v-model.number="policy[field]"
                                required
                                type="number"
                                :min="min"
                                :max="max"
                                class="form-field"
                        /></label>
                    </fieldset>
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
                    <Alert v-if="saved" tone="success">
                        {{ tr('Connection verified and model saved.') }}
                    </Alert>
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
                <div v-if="state" class="grid gap-3 border-t border-zinc-200 pt-3">
                    <Button
                        size="sm"
                        type="button"
                        class="justify-self-start"
                        variant="secondary"
                        :disabled="refreshing"
                        @click="refreshStats"
                        >{{ tr('Refresh inference statistics') }}</Button
                    >
                    <Alert v-if="unavailable" tone="warning">{{ tr('Worker unavailable') }}</Alert>
                    <div v-if="stats" class="grid gap-2 text-sm">
                        <strong>{{ tr('Current worker session') }}</strong>
                        <dl class="grid grid-cols-2 gap-3 rounded-lg bg-zinc-50 p-3 tabular-nums">
                            <div>
                                <dt>{{ tr('Completed / total') }}</dt>
                                <dd>{{ stats.completed }} / {{ stats.requests }}</dd>
                            </div>
                            <div>
                                <dt>{{ tr('Active / queued') }}</dt>
                                <dd>{{ stats.running }} / {{ stats.waiting }}</dd>
                            </div>
                            <div>
                                <dt>{{ tr('Input / output tokens') }}</dt>
                                <dd>{{ stats.input }} / {{ stats.output }}</dd>
                            </div>
                            <div>
                                <dt>{{ tr('Average duration') }}</dt>
                                <dd>{{ stats.requests ? Math.round(stats.milliseconds / stats.requests) : 0 }} ms</dd>
                            </div>
                            <div>
                                <dt>{{ tr('Last outcome') }}</dt>
                                <dd>{{ stats.last || '—' }}</dd>
                            </div>
                            <div>
                                <dt>{{ tr('Errors') }}</dt>
                                <dd v-for="(count, reason) in stats.failures" :key="reason">
                                    {{ reason }} · {{ count }}
                                </dd>
                                <dd v-if="!Object.keys(stats.failures).length">0</dd>
                            </div>
                        </dl>
                    </div>
                </div>
                <p v-if="busy" role="status">{{ tr('Checking local AI…') }}</p>
                <Alert v-if="error" tone="error">
                    <span>{{ error }} {{ conflict ? '' : tr('Check oMLX and reload the settings.') }}</span>
                    <div><Button variant="secondary" @click="execute('load')">{{ tr('Reload') }}</Button></div>
                </Alert>
            </div>
        </template>
    </PropertyRow>
</template>
