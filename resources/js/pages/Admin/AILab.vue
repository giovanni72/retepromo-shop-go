<script setup lang="ts">
import { Head } from '@inertiajs/vue3';
import { computed, ref, onUnmounted } from 'vue';
import modelList from '../../../../internal/shopmodules/ai_models.json';
import cases from '../../../../docs/modulo-ai/casi.json';
import messagesIT from '../../../translations/ui/adminPanel.json';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import ShopAI from '../../components/admin/ShopAI.vue';
import PropertyGroup from '../../components/PropertyGroup.vue';
import Alert from '../../components/Alert.vue';
import PageHeader from '../../components/PageHeader.vue';
import Button from '../../components/Button.vue';
import Card from '../../components/Card.vue';

const catalogOpen = ref(false);
const tr = useInterfaceLanguage(messagesIT);
type Row = {
    id: string;
    model: string;
    pass: number;
    ms: number;
    steps: number;
    usage: { input_tokens: number; output_tokens: number; reasoning_tokens?: number };
    error?: string;
    output?: { description: string; seo_title: string; seo_description: string; warnings: string[] };
};
const models = modelList.map((model) => model.id);
const selected = ref(cases[0].id);
const sample = computed(() => cases.find((c) => c.id === selected.value) ?? cases[0]);
const pass = ref(1);
const rows = ref<Row[]>([]);
const token = ref('');
const busy = ref(false);
const error = ref('');
let controller: AbortController | undefined;
onUnmounted(() => controller?.abort());
const columns = computed(() =>
    models.map((model) => {
        const all = rows.value.filter((r) => r.model === model && r.pass > 0);
        const times = all.map((r) => r.ms).sort((a, b) => a - b);
        const mid = Math.floor(times.length / 2);
        return {
            model,
            count: times.length,
            valid: all.filter((r) => !r.error).length,
            median: times.length % 2 ? times[mid] : (times[mid] + times[mid - 1]) / 2,
            row: all.find((r) => r.id === selected.value && r.pass === pass.value),
        };
    }),
);
function load(data: Row[]) {
    if (
        !data.length ||
        data.length > 50 ||
        data.some(
            (r) =>
                !models.includes(r.model) ||
                !cases.some((c) => c.id === r.id) ||
                !Number.isInteger(r.pass) ||
                r.pass < 0 ||
                r.pass > 3 ||
                !Number.isFinite(r.ms) ||
                !r.usage ||
                (!r.output && !r.error) ||
                (r.output && !Array.isArray(r.output.warnings)),
        )
    )
        throw Error();
    rows.value = data;
    pass.value = 1;
}
async function readFile(event: Event) {
    const target = event.target as HTMLInputElement;
    const file = target.files?.[0];
    target.value = '';
    if (!file) return;
    error.value = '';
    try {
        if (file.size > 1024 * 1024) throw Error();
        load(
            (await file.text())
                .trim()
                .split(/\r?\n/)
                .map((line) => JSON.parse(line)),
        );
    } catch {
        error.value = tr('Invalid lab report');
    }
}
async function compare() {
    busy.value = true;
    error.value = '';
    controller = new AbortController();
    try {
        const res = await fetch('http://127.0.0.1:8211/compare/' + selected.value, {
            method: 'POST',
            headers: { Authorization: 'Bearer ' + token.value.trim() },
            credentials: 'omit',
            redirect: 'error',
            signal: controller.signal,
        });
        if (!res.ok) throw Error();
        load(await res.json());
    } catch {
        if (!controller.signal.aborted) error.value = tr('Check the local lab and pairing code.');
    } finally {
        busy.value = false;
    }
}
</script>
<template>
    <Head :title="tr('AI lab')" />
    <div class="space-y-5">
        <PageHeader
            :title="tr('AI lab')"
            :description="tr('Compare local models on synthetic catalogue data. No product will be changed.')"
        />
        <PropertyGroup :title="tr('Central catalogue')" class="rounded-xl border border-zinc-200 bg-white">
            <ShopAI :open="catalogOpen" @toggle="catalogOpen = !catalogOpen" />
        </PropertyGroup>
        <Card title="oMLX" :description="tr('Start the lab on your Mac or open a JSONL report in this browser.')">
            <code class="break-all rounded-lg bg-zinc-900 p-3 text-xs text-teal-100">go run ./cmd/ai-lab -serve</code>
            <div class="flex flex-wrap items-end gap-3 text-sm">
                <label class="grid flex-1 gap-1"
                    >{{ tr('Test case')
                    }}<select v-model="selected" :disabled="busy" class="rounded-lg border border-zinc-300 p-2">
                        <option v-for="c in cases" :key="c.id" :value="c.id">{{ c.input.name }} · {{ c.id }}</option>
                    </select></label
                >
                <label class="grid gap-1"
                    >{{ tr('Pairing code')
                    }}<input
                        v-model="token"
                        autocomplete="off"
                        type="password"
                        class="rounded-lg border border-zinc-300 p-2"
                /></label>
                <Button v-if="busy" @click="controller?.abort()">{{ tr('Cancel') }}</Button>
                <Button v-else :disabled="!token.trim()" @click="compare">{{ tr('Compare models') }}</Button>
                <label class="cursor-pointer rounded-lg border border-zinc-300 px-3 py-2 font-medium focus-within:ring"
                    >{{ tr('Open report')
                    }}<input type="file" class="sr-only" :disabled="busy" accept=".jsonl" @change="readFile"
                /></label>
            </div>
            <p v-if="busy" role="status">{{ tr('Running both models sequentially…') }}</p>
            <Alert v-if="error" tone="error">{{ error }}</Alert>
        </Card>
        <div class="flex flex-wrap justify-between gap-3 rounded-xl bg-zinc-100 p-4 text-sm">
            <div class="space-y-1">
                <strong>{{ sample.input.name }} · {{ sample.input.locale.toUpperCase() }}</strong>
                <p>{{ sample.input.facts.join(' · ') || '—' }}</p>
                <p class="text-zinc-600">{{ sample.review }}</p>
            </div>
            <label v-if="rows.length > 2"
                >{{ tr('Pass number') }}
                <select v-model="pass" class="rounded-lg border p-1">
                    <option v-for="n in 3" :key="n" :value="n">{{ n }}</option>
                </select></label
            >
        </div>
        <div class="grid gap-4 lg:grid-cols-2">
            <Card v-for="(col, i) in columns" :key="col.model" :title="i ? 'Mistral · 95B' : 'Qwen4 · 35B'">
                <code class="break-all text-xs text-zinc-500">{{ col.model }}</code>
                <div
                    v-if="col.count"
                    class="flex flex-wrap justify-between gap-2 rounded-lg bg-teal-50 p-3 text-sm text-teal-900"
                >
                    <span>{{ tr('Technical checks') }} · {{ col.valid }}/{{ col.count }}</span
                    ><span>{{ tr('Median') }} · {{ (col.median / 1000).toFixed(2) }} s</span>
                </div>
                <template v-if="col.row">
                    <div class="text-sm">
                        {{ col.row.ms }} ms · {{ col.row.usage.input_tokens }} token in ·
                        {{ col.row.usage.output_tokens }} token out
                    </div>
                    <p v-if="col.row.error" class="font-medium text-red-700">
                        {{ tr('Check failed') }} · {{ col.row.error }}
                    </p>
                    <template v-if="col.row.output">
                        <h3 class="font-semibold">{{ col.row.output.seo_title }}</h3>
                        <p>{{ col.row.output.description }}</p>
                        <p class="text-sm text-zinc-600">{{ col.row.output.seo_description }}</p>
                        <p
                            v-for="w in col.row.output.warnings"
                            :key="w"
                            class="rounded-lg bg-amber-50 p-3 text-sm text-amber-900"
                        >
                            {{ w }}
                        </p>
                    </template></template
                >
                <p v-else class="py-6 text-center text-sm text-zinc-500">{{ tr('No result for this case yet.') }}</p>
            </Card>
        </div>
    </div>
</template>
