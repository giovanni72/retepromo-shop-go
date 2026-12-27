<script setup lang="ts">
import { Head, router, usePage } from '@inertiajs/vue3';
import RemoVisionEvidence from '../../../components/admin/RemoVisionEvidence.vue';
import type { VisualResult } from '../../../types/adminRemo';
import { computed, ref, watch, nextTick, onBeforeUnmount } from 'vue';
import Alert from '../../../components/Alert.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import Icon from '../../../components/Icon.vue';
import PageHeader from '../../../components/PageHeader.vue';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messages from '../../../../translations/ui/remoInstructions.json';

type Area = 'categories' | 'printing';
type Section = 'general' | Area;
type Draft = { text: string; enabled: boolean };
type Rule = {
    prefer_menswear?: boolean;
    visual?: string;
    area: Area | 'both';
    source: string;
    labels: string[] | null;
    all: string[] | null;
    any: string[] | null;
    none: string[] | null;
};
type Version = Draft & { section: Section; id: number; created: string; author: string };
type Check = { token?: string; issues?: string[]; rules: Rule[] | null };
type Simulation = {
    token: string;
    visual: number;
    total: number;
    affected: number;
    more: boolean;
    rows: {
        id: number;
        visual?: boolean;
        observation?: VisualResult;
        model: string;
        name: string;
        before: string;
        after: string;
        note: string;
        reason: string;
    }[];
};

const props = defineProps<{
    book: Partial<Record<Section, Draft & { rules: Rule[] | null }>>;
    revision: number;
    history: Version[];
    stale: Partial<Record<Section, boolean>>;
    targets: { categories: { path: string }[] | null; printing: { code: string; name: string }[] | null };
}>();
const page = usePage();
const tr = useInterfaceLanguage(messages);
const title = tr('Remo instructions');
const sections = [
    { id: 'general', name: tr('General instructions'), icon: 'sparkles' },
    { id: 'categories', name: tr('Category matching'), icon: 'folder' },
    { id: 'printing', name: tr('Print code matching'), icon: 'printer' },
] as const;
function initial(id: Section) {
    const current = props.book[id];
    return { enabled: current?.enabled ?? true, text: current?.text ?? '' };
}
const drafts = ref({ general: initial('general'), categories: initial('categories'), printing: initial('printing') });
const section = ref<Section>('general');
const current = computed(() => drafts.value[section.value]);
const area = ref<Area>('categories');
const tabs = computed(() =>
    sections.filter((s) => s.id !== 'general' && (section.value === 'general' || section.value === s.id)),
);
const historyOpen = ref(false);
const historyRows = computed(() => props.history.filter((h) => h.section === section.value));
const term = ref('');
const search = ref('');
const editor = ref<HTMLTextAreaElement>();
const busy = ref('');
const error = ref('');
const saved = ref(false);
const check = ref<Check>();
const simulation = ref<Simulation>();
let stop: AbortController | undefined;

function interrupt() {
    stop?.abort();
}
const pendingPhotos = computed(() => simulation.value?.rows.filter((row) => row.visual && !row.observation) ?? []);
let disposed = false;
onBeforeUnmount(() => {
    disposed = true;
    stop?.abort();
});
async function inspectPhotos() {
    const sample = simulation.value;
    if (!sample?.token || disposed) return;
    stop = new AbortController();
    busy.value = 'vision';
    try {
        for (const row of pendingPhotos.value) {
            if (stop.signal.aborted || simulation.value !== sample) break;
            const outcome = await request<VisualResult>(
                '/vision',
                { token: sample.token, product: row.id },
                stop.signal,
            );
            if (stop.signal.aborted || simulation.value !== sample) break;
            row.observation = outcome;
            row.after = outcome.after;
        }
    } catch (e) {
        if (!stop.signal.aborted) throw e;
    } finally {
        stop = undefined;
    }
}
const active = computed(() => props.book[section.value]);
const verified = computed(() => check.value?.token);
const dirty = computed(
    () =>
        current.value.text !== (active.value?.text ?? '') || current.value.enabled !== (active.value?.enabled ?? true),
);
const rules = computed(() => (check.value ? check.value.rules : !dirty.value ? active.value?.rules : []));
const lines = computed(() =>
    current.value.text
        .split('\n')
        .map((l) => l.trim())
        .filter(Boolean),
);
const invalid = computed(
    () =>
        lines.value.length > 20 ||
        lines.value.some((l) => [...l].length > 400) ||
        (current.value.enabled && !lines.value.length),
);
const options = computed(() => {
    const items =
        area.value === 'categories'
            ? (props.targets.categories ?? []).map((c) => ({ name: c.path, value: c.path }))
            : (props.targets.printing ?? []).map((c) => ({ name: c.code + ' · ' + c.name, value: c.code }));
    return items.filter((o) => o.name.toLowerCase().includes(term.value.toLowerCase())).slice(0, 60);
});
watch([section, () => current.value.text, () => current.value.enabled], () => {
    interrupt();
    check.value = undefined;
    simulation.value = undefined;
    error.value = '';
    saved.value = false;
});
watch(section, (id) => {
    area.value = id === 'printing' ? 'printing' : 'categories';
    term.value = '';
    historyOpen.value = false;
    search.value = '';
});
watch([area, search], () => {
    interrupt();
    simulation.value = undefined;
});
async function insert(value: string) {
    const input = editor.value;
    if (!input) return;
    const start = input.selectionStart;
    const end = input.selectionEnd;
    const addition = '«' + value + '»';
    if (current.value.text.length + addition.length - (end - start) > 4000) return;
    current.value.text = current.value.text.slice(0, start) + addition + current.value.text.slice(end);
    await nextTick();
    input.focus();
    input.setSelectionRange(start + addition.length, start + addition.length);
}
function restore(row: Version) {
    drafts.value[section.value] = { enabled: row.enabled, text: row.text };
    historyOpen.value = false;
    editor.value?.focus();
}
const path = '/admin/remo/instructions';
async function request<T>(suffix: string, body: unknown, signal?: AbortSignal): Promise<T> {
    const response = await fetch(path + suffix, {
        method: suffix ? 'POST' : 'PUT',
        signal,
        headers: {
            Accept: 'application/json',
            'Content-Type': 'application/json',
            'X-CSRF-TOKEN': page.props.adminCsrfToken ?? '',
        },
        body: JSON.stringify(body),
        cache: 'no-store',
        redirect: 'error',
    });
    if (!response.ok) {
        const errors: Record<number, string> = {
            409: tr('The preview or catalogue has changed. Reload and verify again.'),
            412: tr('Choose a model in Remo settings.'),
            403: tr('Check your access and enable Remo in the back office.'),
            422: tr('Check the text and the length of each instruction.'),
            426: tr('Update the AI module to version 1.9.0 or later.'),
            503: tr(
                'Remo could not complete the check. Try again or rephrase the instruction with a clear condition and destination.',
            ),
        };
        throw new Error(errors[response.status] ?? tr('The operation failed. Try again.'));
    }
    return response.json();
}
async function run(action: 'check' | 'save' | 'simulate' | 'resume') {
    if (busy.value) return;
    busy.value = action;
    error.value = '';
    saved.value = false;
    try {
        if (action === 'check') {
            check.value = undefined;
            simulation.value = undefined;
            const draft = { section: section.value, ...current.value, revision: props.revision };
            const result = draft.enabled ? await request('/interpret', draft) : undefined;
            check.value = await request<Check>('/check', { draft, result });
        } else if (action === 'resume') {
            await inspectPhotos();
        } else if (action === 'simulate') {
            simulation.value = await request<Simulation>('/simulation', {
                token: verified.value ?? '',
                area: area.value,
                search: search.value,
            });
            await inspectPhotos();
        } else if (verified.value) {
            await request('', { token: verified.value });
            check.value = undefined;
            simulation.value = undefined;
            saved.value = true;
            await new Promise<void>((resolve) =>
                router.reload({ only: ['revision', 'history', 'book', 'stale', 'targets'], onFinish: () => resolve() }),
            );
        }
    } catch (e) {
        error.value = (e as Error).message;
    } finally {
        busy.value = '';
    }
}
const date = (v: string) =>
    new Intl.DateTimeFormat(page.props.adminLocale ?? 'it', { dateStyle: 'short', timeStyle: 'short' }).format(
        new Date(v),
    );
</script>
<template>
    <Head :title="title" />
    <PageHeader
        :title="title"
        :description="
            tr(
                'These instructions only affect matching in this catalogue. Specific instructions take priority over general ones.',
            )
        "
    >
        <template #actions
            ><Button
                variant="secondary"
                icon="history"
                :disabled="!!busy"
                :aria-pressed="historyOpen"
                @click="historyOpen = !historyOpen"
                >{{ tr('Version history') }}</Button
            ></template
        >
    </PageHeader>
    <div class="grid gap-4 text-sm">
        <nav class="grid gap-2 sm:grid-cols-3" :aria-label="title">
            <button
                v-for="s in sections"
                :key="s.id"
                type="button"
                class="flex items-center gap-3 rounded-xl border p-3 text-left font-semibold transition-colors hover:border-mare-600"
                :class="
                    section === s.id
                        ? 'border-mare-700 bg-mare-500/10 text-mare-900 ring-1 ring-mare-700'
                        : 'border-zinc-200 bg-white text-zinc-700'
                "
                :disabled="!!busy"
                :aria-pressed="section === s.id"
                @click="section = s.id"
            >
                <Icon :name="s.icon" /><span>{{ s.name }}</span>
                <span class="ms-auto flex items-center gap-1 text-xs font-medium"
                    ><span
                        class="size-2 rounded-full"
                        :class="book[s.id]?.enabled ? 'bg-emerald-500' : 'bg-zinc-300'"
                    />{{ book[s.id]?.enabled ? tr('Active') : tr('Off') }}</span
                >
            </button>
        </nav>
        <Alert v-if="stale[section]" tone="warning">{{
            tr('A destination has changed. Check the affected lines before matching again.')
        }}</Alert>
        <fieldset
            :disabled="!!busy"
            class="grid min-w-0 items-start gap-4 lg:grid-cols-[minmax(0,1.8fr)_minmax(18rem,1fr)]"
        >
            <Card :title="sections.find((s) => s.id === section)?.name">
                <template #actions>
                    <label class="flex items-center gap-2 text-xs font-medium text-zinc-700"
                        ><input v-model="current.enabled" type="checkbox" class="size-4 accent-mare-700" />{{
                            tr('Enable on save')
                        }}</label
                    >
                </template>
                <label for="instructions" class="text-zinc-600">{{
                    tr('Write one instruction per line. Use the exact name, path or print code.')
                }}</label>
                <p class="text-xs text-zinc-500">
                    {{
                        tr(
                            'Describe a visible detail, for example a chest pocket on a polo shirt. Remo checks photos only for matching products.',
                        )
                    }}
                </p>
                <textarea
                    id="instructions"
                    ref="editor"
                    v-model="current.text"
                    rows="9"
                    maxlength="4000"
                    class="min-h-52 w-full resize-y rounded-xl border border-zinc-300 bg-zinc-50/60 p-4 text-sm leading-7 text-zinc-900 placeholder:text-zinc-500 focus:border-mare-700 focus:outline-mare-700"
                    :placeholder="
                        section === 'printing'
                            ? tr('For polos and sweatshirts use code A02.')
                            : section === 'categories'
                              ? tr('Assign backpacks to the Travel category.')
                              : tr('Leave leather items for manual review.')
                    "
                />
                <div class="flex flex-wrap justify-between gap-2 text-xs text-zinc-500">
                    <span :class="invalid && lines.length ? 'text-red-700' : ''"
                        >{{ lines.length }} / 20 · {{ tr('Up to 400 characters per line') }}</span
                    ><span>{{ current.text.length }} / 4000</span>
                </div>
                <Alert v-if="!current.enabled">{{
                    tr('Saving keeps the text and disables these instructions.')
                }}</Alert>
                <Alert v-if="check?.issues?.length" tone="warning"
                    ><ul class="grid gap-1">
                        <li v-for="issue in check.issues" :key="issue">{{ issue }}</li>
                    </ul></Alert
                >
                <Alert v-else-if="verified" tone="success">{{
                    tr('Verified. Review the rules or run a simulation before saving.')
                }}</Alert>
                <Alert v-if="saved" tone="success">{{ tr('Instructions saved. Products are unchanged.') }}</Alert>
                <Alert v-if="error" tone="error">{{ error }}</Alert>
                <template #footer>
                    <Button
                        :variant="verified ? 'secondary' : 'primary'"
                        icon="sparkles"
                        :disabled="invalid || !!busy"
                        @click="run('check')"
                        >{{ busy === 'check' ? tr('Checking…') : tr('Verify instructions') }}</Button
                    >
                    <Button v-if="verified" icon="check" :disabled="!!busy" @click="run('save')">{{
                        tr('Save instructions')
                    }}</Button>
                    <Button v-if="dirty" variant="text" size="sm" @click="drafts[section] = initial(section)">{{
                        tr('Reset changes')
                    }}</Button>
                </template>
            </Card>
            <Card v-if="historyOpen" icon="history" :title="tr('Version history')">
                <p class="text-xs text-zinc-600">
                    {{ tr('Restore a version as a draft. Verify and save to apply it.') }}
                </p>
                <p v-if="!historyRows.length">{{ tr('No versions yet.') }}</p>
                <div class="grid max-h-80 gap-3 overflow-y-auto">
                    <details v-for="row in historyRows" :key="row.id" class="rounded-lg border border-zinc-200 p-3">
                        <summary class="cursor-pointer font-medium">
                            {{ date(row.created) }} · {{ row.author }} · {{ row.enabled ? tr('Active') : tr('Off') }}
                        </summary>
                        <p class="my-3 text-sm whitespace-pre-wrap wrap-anywhere">{{ row.text }}</p>
                        <Button variant="secondary" size="sm" icon="refresh" @click="restore(row)">{{
                            tr('Restore draft')
                        }}</Button>
                    </details>
                </div>
                <Button variant="text" @click="historyOpen = false">{{ tr('Back to catalogue references') }}</Button>
            </Card>
            <Card
                v-else
                :title="tr('Catalogue references')"
                :description="tr('Select a destination to insert it in the text.')"
                icon="search"
            >
                <select
                    v-if="section === 'general'"
                    v-model="area"
                    class="rounded-lg border border-zinc-300 p-2"
                    :aria-label="tr('Matching type')"
                >
                    <option v-for="tab in tabs" :key="tab.id" :value="tab.id">{{ tab.name }}</option>
                </select>
                <input
                    v-model="term"
                    type="search"
                    class="rounded-lg border border-zinc-300 px-3 py-2"
                    :placeholder="tr('Filter destinations')"
                    :aria-label="tr('Filter destinations')"
                />
                <div class="grid max-h-56 gap-1 overflow-y-auto">
                    <p v-if="!options.length" class="text-zinc-600">{{ tr('No matching destinations.') }}</p>
                    <button
                        v-for="(opt, index) in options"
                        :key="index"
                        class="flex items-center justify-between gap-3 rounded-md px-2 py-2 text-start text-xs font-medium text-zinc-700 hover:bg-mare-500/10 hover:text-mare-900"
                        type="button"
                        @click="insert(opt.value)"
                    >
                        <span class="wrap-anywhere">{{ opt.name }}</span><Icon name="plus" size="sm" class="shrink-0" />
                    </button>
                </div>
            </Card>
        </fieldset>
        <Card v-if="rules?.length" :title="tr('Rules recognised by Remo')" icon="sparkles">
            <div
                v-for="(rule, index) in rules"
                :key="index"
                class="grid gap-1 border-b border-zinc-100 pb-3 last:border-0 sm:grid-cols-[2fr_1fr]"
            >
                <div>
                    <p class="font-medium wrap-anywhere">{{ rule.source }}</p>
                    <p class="mt-1 flex flex-wrap items-center gap-2 text-xs text-mare-800">
                        <span class="rounded-full bg-mare-500/10 px-2 py-1 font-semibold">{{
                            rule.visual
                                ? rule.all?.length || rule.any?.length || rule.none?.length
                                    ? tr('Text and photos')
                                    : tr('Photos only')
                                : tr('Text rule')
                        }}</span>
                        <span v-if="rule.visual" class="wrap-anywhere"
                            >{{ tr('Check in photos') }} · {{ rule.visual }}</span
                        >
                    </p>
                    <p class="flex flex-wrap gap-2 text-xs text-zinc-600">
                        <span v-if="rule.all?.length">{{ tr('All terms') }} · {{ rule.all.join(' + ') }}</span
                        ><span v-if="rule.any?.length">{{ tr('Any term') }} · {{ rule.any.join(' / ') }}</span
                        ><span v-if="rule.none?.length">{{ tr('Exclude') }} · {{ rule.none.join(' / ') }}</span>
                    </p>
                </div>
                <div class="font-semibold text-mare-800">
                    <p class="text-xs font-normal text-zinc-500">
                        {{
                            rule.area === 'both'
                                ? tr('Both operations')
                                : rule.area === 'printing'
                                  ? sections[2].name
                                  : sections[1].name
                        }}
                    </p>
                    {{
                        rule.prefer_menswear
                            ? tr(
                                  'Prefer Men only when the garment has two equivalent Men and Women categories and no audience is specified.',
                              )
                            : rule.labels?.join(' + ') || tr('Needs review')
                    }}
                </div>
            </div>
        </Card>
        <Card
            :title="tr('Try on real products')"
            :description="
                tr(
                    'Compare up to 500 unassigned products. The first 20 results prioritise affected items. Products remain unchanged. Confirmed observations can be reused.',
                )
            "
            icon="search"
        >
            <div class="flex flex-wrap gap-2">
                <select
                    v-if="section === 'general'"
                    v-model="area"
                    :disabled="!!busy"
                    class="rounded-lg border border-zinc-300 p-2"
                    :aria-label="tr('Matching type')"
                >
                    <option v-for="tab in tabs" :key="tab.id" :value="tab.id">{{ tab.name }}</option>
                </select>
                <input
                    v-model="search"
                    type="search"
                    maxlength="75"
                    :disabled="!!busy"
                    class="min-w-0 flex-auto rounded-lg border border-zinc-300 px-3 py-2"
                    :aria-label="tr('Name, code or SKU')"
                    :placeholder="tr('Name, code or SKU')"
                />
                <Button
                    icon="search"
                    variant="secondary"
                    :disabled="
                        !!busy ||
                        (!verified && (dirty || !!check)) ||
                        (area === 'printing' && !targets.printing?.length)
                    "
                    @click="run('simulate')"
                    >{{ tr('Run simulation') }}</Button
                >
            </div>
            <template v-if="simulation">
                <p class="font-semibold text-mare-800" role="status">
                    {{ tr('Products reviewed') }} · {{ simulation.total }}{{ simulation.more ? '+' : '' }} &nbsp;
                    {{ tr('Affected by instructions') }} · {{ simulation.affected }}
                </p>
                <div
                    v-if="simulation.visual"
                    class="flex flex-wrap items-center gap-3 text-sm text-zinc-700"
                    role="status"
                >
                    {{ tr('Photo checks in this sample') }} ·
                    {{ Math.min(simulation.visual, simulation.rows.length) - pendingPhotos.length }} /
                    {{ Math.min(simulation.visual, simulation.rows.length) }}
                    <button v-if="busy === 'vision'" type="button" class="font-semibold underline" @click="interrupt">
                        {{ tr('Stop photo checks') }}
                    </button>
                    <button
                        v-else-if="pendingPhotos.length"
                        type="button"
                        class="font-semibold underline"
                        :disabled="!!busy"
                        @click="run('resume')"
                    >
                        {{ tr('Resume photo checks') }}
                    </button>
                </div>
                <div v-if="simulation.rows.length" class="overflow-x-auto">
                    <table class="w-full text-start text-sm">
                        <thead>
                            <tr class="bg-zinc-50">
                                <th
                                    v-for="col in [tr('Product'), tr('Standard rule'), tr('With instructions')]"
                                    :key="col"
                                    class="p-3 text-start"
                                >
                                    {{ col }}
                                </th>
                            </tr>
                        </thead>
                        <tbody>
                            <tr v-for="(row, i) in simulation.rows" :key="i" class="border-t border-zinc-100 align-top">
                                <td class="p-3 font-medium">
                                    {{ row.name }}
                                    <div class="text-xs text-zinc-500">{{ row.model }}</div>
                                </td>
                                <td class="p-3 text-zinc-600">{{ row.before || tr('Needs review') }}</td>
                                <td class="p-3" :class="row.note ? 'bg-mare-500/5 text-mare-900' : ''">
                                    <strong>{{
                                        row.visual && !row.observation
                                            ? tr('Photo check pending')
                                            : row.after || tr('Needs review')
                                    }}</strong>
                                    <RemoVisionEvidence
                                        v-if="row.observation"
                                        :result="row.observation"
                                        :product="row.id"
                                    />
                                    <template v-else>
                                        <p class="mt-1 text-xs">{{ row.note || row.reason }}</p>
                                        <p v-if="row.note && !row.after" class="text-xs text-amber-900">
                                            {{ row.reason }}
                                        </p></template
                                    >
                                </td>
                            </tr>
                        </tbody>
                    </table>
                </div>
            </template>
        </Card>
    </div>
</template>
