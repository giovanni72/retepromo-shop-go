<script setup lang="ts">
import { useGuideLanguage } from '@/composables/guideLanguage';
const guideText = useGuideLanguage();
import { useRegionalFormat } from '../../../resources/js/composables/regionalFormat';
import { useInterfaceLanguage } from '../../../resources/js/composables/interfaceLanguage';
import messagesIT from '../../../resources/translations/ui/configurator.json';

import PrintPricingGuide from './PrintPricingGuide.vue';
import { printGuides } from './printGuides';
import { useVersion } from './version';
import FormCheckbox from '@/components/FormCheckbox.vue';
import { Link, router, useForm, usePage } from '@inertiajs/vue3';
import { computed, nextTick, onMounted, ref } from 'vue';
import { tierRanges, type CodeLink, type Directory, type PrintEntry } from './customizations';
import { positionFigures, positionImage } from './positionImages';
import Alert from '@/components/Alert.vue';
import Badge from '@/components/Badge.vue';
import Button from '@/components/Button.vue';
import GuideButton from '@/components/GuideButton.vue';
import Icon from '@/components/Icon.vue';
import type { IconName } from '@/components/icons';
import FormSelect from '@/components/FormSelect.vue';
import FormInput from '@/components/FormInput.vue';
import ModelInput from '@/components/catalog/ModelInput.vue';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT, 'configurator');
const version = useVersion();
const props = defineProps<{
    kind: Directory;
    positions: PrintEntry[];
    types: PrintEntry[];
    links: CodeLink[];
    rows: PrintEntry[];
    canWrite: boolean;
}>();
const sections: Record<Directory, { noun: string; female: boolean; icon: IconName; intro: string; empty: string }> = {
    types: {
        noun: 'tecnica',
        female: true,
        icon: 'sliders',
        intro: 'Le tecniche di stampa proposte al cliente, nell’ordine in cui compaiono nel configuratore.',
        empty: 'Nessuna tecnica: aggiungi la prima, ad esempio «Serigrafia 1 colore».',
    },
    positions: {
        noun: 'posizione',
        female: true,
        icon: 'columns',
        intro: 'Dove si può stampare sul prodotto. L’immagine aiuta il cliente a riconoscere la posizione.',
        empty: 'Nessuna posizione: aggiungi la prima, ad esempio «Fronte».',
    },
    codes: {
        noun: 'codice',
        female: false,
        icon: 'tag',
        intro: 'I codici stampa raggruppano i prodotti che condividono lo stesso listino di personalizzazione.',
        empty: 'Nessun codice stampa: aggiungine uno per poterne creare il listino.',
    },
    tiers: {
        noun: 'scaglione',
        female: false,
        icon: 'list',
        intro: 'Le fasce di quantità su cui si basano i prezzi dei listini.',
        empty: 'Nessuno scaglione: aggiungi almeno la quantità di partenza, ad esempio 1 pezzo.',
    },
};
const section = computed(() => sections[props.kind]);
const imageChoices = [
    { value: '', label: tr('No images') },
    ...Object.entries(positionFigures).map(([value, label]) => ({ value, label })),
    { value: 'url', label: tr('Image from URL') },
];
const statusChoices = [
    { value: 'all', label: tr('All') },
    { value: 'active', label: tr('Active') },
    { value: 'inactive', label: tr('Inactive [2]') },
] as const;
const search = ref('');
const status = ref<(typeof statusChoices)[number]['value']>('all');
const activeCount = computed(() => props.rows.filter((row) => row.active).length);
const ranges = computed(() => tierRanges(props.rows));
const visible = computed(() => {
    const words = search.value.trim().toLowerCase();
    return props.rows.filter(
        (row) =>
            (status.value === 'all' || row.active === (status.value === 'active')) &&
            (!words || [row.code, row.name].join(' ').toLowerCase().includes(words)),
    );
});
const guideOpen = ref(false);
const guide = computed(() => (props.kind === 'codes' ? null : guideText(printGuides[props.kind])));
const guideId = computed(() => (props.kind === 'codes' ? 'print-code-guide' : 'print-' + props.kind + '-guide'));
const editing = ref<number | null>(null);
const editingCode = computed(() => props.kind === 'codes' && editing.value !== null && props.canWrite);
const codePositions = ref<{ position: PrintEntry; links: CodeLink[]; selected: number[] }[]>([]);
const enabledPositions = computed(() => codePositions.value.filter((row) => row.selected.length).length);

function changes() {
    const result = [];
    for (const { position, links, selected } of codePositions.value) {
        const added = new Set(selected);
        for (const { id, revision, type_id, active } of links) {
            const enabled = added.delete(type_id);
            if (enabled !== active) result.push({ id, revision, position_id: position.id, type_id, active: enabled });
        }
        for (const type_id of added) {
            result.push({ position_id: position.id, type_id, active: true });
        }
    }
    return result;
}
const editor = ref<HTMLElement>();
const initial = {
    image: '',
    name: '',
    code: '',
    sort_order: 0,
    minimum: 1,
    active: true,
    revision: 0,
    allows_upload: true,
    supports_format: false,
    a3_percent: '',
};
const form = useForm({ ...initial });
const checking = ref(false);
const busy = computed(() => checking.value || form.processing);
function edit(item?: PrintEntry) {
    if (busy.value) return;
    Object.assign(form, initial);
    form.clearErrors();
    editing.value = item?.id ?? 0;
    if (props.kind === 'codes') {
        const existing = props.links.filter((link) => link.code_id === item?.id);
        codePositions.value = props.positions.map((position) => {
            const links = existing.filter((link) => link.position_id === position.id);
            return { position, links, selected: links.filter((link) => link.active).map((link) => link.type_id) };
        });
    }
    if (item) {
        form.image = item.image ?? '';
        form.name = item.name;
        form.code = item.code;
        form.sort_order = item.sort_order;
        form.minimum = item.minimum;
        form.active = item.active;
        form.revision = item.revision;
        form.allows_upload = item.allows_upload;
        form.supports_format = item.supports_format;
        form.a3_percent = item.a3_percent_bp === null ? '' : String(item.a3_percent_bp / 100);
    } else if (props.kind === 'types' || props.kind === 'positions') {
        form.sort_order = Math.max(0, ...props.rows.map((row) => row.sort_order)) + 10;
    }
    void nextTick(() => {
        editor.value?.scrollIntoView({ block: editingCode.value ? 'start' : 'nearest', behavior: 'smooth' });
        editor.value?.querySelector<HTMLElement>('input, select')?.focus({ preventScroll: true });
    });
}
const page = usePage();
const matrixCode = ref<number | null>(null);
onMounted(() => {
    if (props.kind !== 'codes' || !props.canWrite) return;
    const id = new URL(page.url, window.location.origin).searchParams.get('edit');
    const code = props.rows.find((row) => String(row.id) === id);
    if (!code) return;
    matrixCode.value = code.id;
    edit(code);
});
function closeEditor() {
    if (matrixCode.value !== null) {
        router.get('/admin/catalog/customizations/matrix', { code: matrixCode.value }, { replace: true });
        return;
    }
    editing.value = null;
}
async function save() {
    if (busy.value || editing.value === null) return;
    const id = editing.value;
    checking.value = true;
    try {
        if (!(await version.check()) || editing.value !== id) return;
    } finally {
        checking.value = false;
    }
    const path = '/admin/catalog/customizations/' + props.kind;
    form.transform(({ a3_percent, ...data }) => ({
        ...data,
        changes: props.kind === 'codes' ? changes() : undefined,
        a3_percent_bp: a3_percent === '' ? null : Math.round(Number(a3_percent) * 100),
    }));
    const options = {
        headers: version.headers,
        preserveScroll: true,
        onSuccess: closeEditor,
    };
    if (id) form.put(path + '/' + id, options);
    else form.post(path, options);
}
const fieldErrors = ['code', 'name', 'sort_order', 'image', 'a3_percent_bp', 'minimum'];
const otherErrors = computed(() =>
    Object.entries(form.errors)
        .filter(([key]) => !fieldErrors.includes(key))
        .map(([, message]) => message),
);
const activeLabel = (active: boolean) => (active ? 'Attiv' : 'Inattiv') + (section.value.female ? 'a' : 'o');
const label = (row: PrintEntry) => (props.kind === 'tiers' ? 'Da ' + row.minimum + ' pezzi' : row.name);
const percent = (bp: number) => (bp / 100).toLocaleString(formats.locale.value, { maximumFractionDigits: 2 });
</script>
<template>
    <div class="space-y-4">
        <header
            class="flex flex-wrap items-center gap-4 rounded-xl border border-zinc-200 bg-white px-5 py-4 shadow-xs"
        >
            <span class="grid size-10 shrink-0 place-items-center rounded-lg bg-mare-500/10 text-mare-800">
                <Icon :name="section.icon" />
            </span>
            <div class="min-w-0 flex-1 basis-64">
                <p class="text-sm text-zinc-600">{{ section.intro }}</p>
                <p class="mt-1 text-xs font-medium text-zinc-500">
                    {{ rows.length }} {{ tr('in total ·') }} {{ activeCount }}
                    {{ section.female ? 'attive' : 'attivi' }}
                </p>
            </div>
            <GuideButton v-model="guideOpen" :controls="guideId" />
            <Button v-if="canWrite && !editingCode" icon="plus" @click="edit()">{{ tr('Add') }}</Button>
        </header>

        <section
            v-if="guide"
            v-show="guideOpen"
            :id="guideId"
            :aria-labelledby="guideId + '-title'"
            class="space-y-4 rounded-xl border border-mare-600/20 bg-mare-500/5 p-4 text-sm leading-6 text-zinc-700 sm:p-5"
        >
            <div class="max-w-3xl">
                <h3 :id="guideId + '-title'" class="text-base font-semibold text-zinc-900">{{ guide.title }}</h3>
                <p class="mt-1">{{ guide.introduction }}</p>
            </div>
            <div class="grid gap-4 border-t border-mare-600/15 pt-4 lg:grid-cols-3">
                <div v-for="(step, index) in guide.steps" :key="step.title">
                    <h4 class="font-semibold text-zinc-900">{{ index + 1 }}. {{ step.title }}</h4>
                    <p>{{ step.text }}</p>
                </div>
            </div>
            <p class="rounded-md bg-white p-3"><strong>{{ tr('Example.') }}</strong> {{ guide.example }}</p>
            <PrintPricingGuide v-if="kind === 'tiers'">
                {{
                    tr(
                        'If you activate the 50-piece threshold before entering prices, unpriced print options for that band also disappears for 10-piece orders.',
                    )
                }}
            </PrintPricingGuide>
        </section>
        <section
            v-else
            v-show="guideOpen"
            :id="guideId"
            aria-labelledby="print-code-guide-title"
            class="space-y-4 rounded-xl border border-mare-600/20 bg-mare-500/5 p-4 text-sm leading-6 text-zinc-700 sm:p-5"
        >
            <div class="max-w-3xl">
                <h3 id="print-code-guide-title" class="text-base font-semibold text-zinc-900">
                    {{ tr('How to create a print code and choose processing') }}
                </h3>
                <p class="mt-1">
                    {{
                        tr(
                            'The position indicates where to print, for example on the front. The technique indicates how to print, for example in silkscreen printing.',
                        )
                    }}
                </p>
            </div>
            <div class="grid gap-4 border-t border-mare-600/15 pt-4 lg:grid-cols-3">
                <div>
                    <h4 class="font-semibold text-zinc-900">{{ tr('1. Create code') }}</h4>
                    <p>
                        {{ tr('Press') }} <strong>{{ tr('Add') }}</strong>{{ tr('. Enter a') }}
                        <strong>{{ tr('Code') }}</strong> {{ tr('unique, for example POLO01, and a') }}
                        <strong>{{ tr('Description') }}</strong>
                        {{ tr('Leave the active code if you want to use it in the store.') }}
                    </p>
                    <p class="mt-2">
                        {{ tr('To update an existing code, choose') }} <strong>{{ tr('Edit') }}</strong>
                        {{ tr('in his line.') }}
                    </p>
                </div>
                <div>
                    <h4 class="font-semibold text-zinc-900">{{ tr('2. Match positions and techniques') }}</h4>
                    <p>
                        In <strong>{{ tr('Positions and printing techniques') }}</strong>
                        {{
                            tr(
                                'open a position and check out one or more techniques. Repeat for each position. A position without selected techniques remains disabled.',
                            )
                        }}
                    </p>
                    <p class="mt-2">
                        {{ tr('If a voice is missing, create it in the section') }}
                        <strong>{{ tr('Positions') }}</strong> o <strong>{{ tr('Techniques') }}</strong>
                        {{ tr('before we start.') }}
                    </p>
                </div>
                <div>
                    <h4 class="font-semibold text-zinc-900">{{ tr('3. Save and complete prices') }}</h4>
                    <p>
                        {{ tr('Press') }} <strong>{{ tr('Save') }}</strong>{{ tr('. In the list you choose') }}
                        <strong>{{ tr('Open list') }}</strong> {{ tr('under the code description to switch to') }}
                        <strong>{{ tr('Matrix') }}</strong
                        >{{ tr("If you're from the Matrix, you'll be back automatically.") }}
                    </p>
                    <p class="mt-2">
                        {{
                            tr(
                                'Assign a list or enter the prices for each active tier. The configurator shows only the active print options with complete prices.',
                            )
                        }}
                    </p>
                </div>
            </div>
            <p class="rounded-md bg-white p-3">
                <strong>{{ tr('Example.') }}</strong>
                {{
                    tr(
                        'If on the forehead of a polo selective and embroidery, and on the back only silkscreen, in the Matrix you will find three combinations. To remove the embroidery, uncheck it only on the forehead and save.',
                    )
                }}
            </p>
        </section>

        <Alert v-if="kind === 'tiers'">
            <p>
                {{
                    tr(
                        'Each tier is valid until the piece preceding the next active tier. Adding an active tier, the work is only available after completing the price in the lists.',
                    )
                }}
            </p>
        </Alert>

        <div
            class="grid items-start gap-4"
            :class="{
                'lg:grid-cols-[minmax(0,1fr)_minmax(19rem,24rem)]': editing !== null && canWrite && !editingCode,
            }"
        >
            <section v-if="!editingCode" class="overflow-hidden rounded-xl border border-zinc-200 bg-white shadow-xs">
                <div
                    v-if="kind !== 'tiers' && rows.length"
                    class="flex flex-wrap items-center gap-3 border-b border-zinc-100 bg-zinc-50/60 px-4 py-3"
                >
                    <label class="relative min-w-48 flex-1">
                        <span class="sr-only">{{ tr('Search') }}</span>
                        <Icon
                            name="search"
                            size="md"
                            class="pointer-events-none absolute inset-y-0 left-3 my-auto text-zinc-400"
                        />
                        <input
                            v-model="search"
                            type="search"
                            :placeholder="kind === 'codes' ? tr('Search by code or description') : tr('Search by name')"
                            class="form-field h-9 pl-9"
                        />
                    </label>
                    <div class="inline-flex rounded-lg bg-zinc-100 p-0.5" role="group" :aria-label="tr('Status')">
                        <button
                            v-for="choice in statusChoices"
                            :key="choice.value"
                            type="button"
                            :aria-pressed="status === choice.value"
                            class="rounded-md px-3 py-1.5 text-xs font-medium transition-colors"
                            :class="
                                status === choice.value
                                    ? 'bg-white text-zinc-900 shadow-xs'
                                    : 'text-zinc-600 hover:text-zinc-900'
                            "
                            @click="status = choice.value"
                        >
                            {{ choice.label }}
                        </button>
                    </div>
                </div>

                <div v-if="!rows.length" class="grid justify-items-center gap-3 px-6 py-14 text-center">
                    <span class="grid size-12 place-items-center rounded-full bg-zinc-100 text-zinc-500">
                        <Icon :name="section.icon" />
                    </span>
                    <p class="max-w-sm text-sm text-zinc-600">{{ section.empty }}</p>
                </div>
                <p v-else-if="!visible.length" class="px-6 py-10 text-center text-sm text-zinc-500">
                    {{ tr('No results with these filters.') }}
                </p>

                <ul
                    v-else-if="kind === 'positions'"
                    class="grid gap-3 p-4 sm:grid-cols-2"
                    :class="
                        editing !== null
                            ? 'lg:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4'
                            : 'md:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5 2xl:grid-cols-6'
                    "
                >
                    <li
                        v-for="row in visible"
                        :key="row.id"
                        class="group flex flex-col overflow-hidden rounded-xl border bg-white transition-shadow hover:shadow-md"
                        :class="editing === row.id ? 'border-mare-600 ring-2 ring-mare-500/20' : 'border-zinc-200'"
                    >
                        <div class="relative grid h-36 place-items-center overflow-hidden bg-zinc-50">
                            <img
                                v-if="positionImage(row.image)"
                                loading="lazy"
                                decoding="async"
                                :src="positionImage(row.image)"
                                alt=""
                                class="absolute inset-0 size-full object-contain p-3"
                                :class="{ 'opacity-50 grayscale': !row.active }"
                            />
                            <Icon v-else name="image" class="text-zinc-300" />
                            <span
                                v-if="row.code"
                                class="absolute top-2 left-2 rounded-md bg-white/90 px-1.5 py-0.5 font-mono text-xs font-semibold text-zinc-700 ring-1 ring-zinc-200"
                                >{{ row.code }}</span
                            >
                        </div>
                        <div class="flex flex-1 flex-col gap-2 p-3">
                            <div class="flex items-start justify-between gap-2">
                                <p class="min-w-0 font-semibold break-words text-zinc-900">{{ row.name }}</p>
                                <Badge :variant="row.active ? 'primary' : 'secondary'" dot>{{
                                    activeLabel(row.active)
                                }}</Badge>
                            </div>
                            <div class="flex flex-wrap gap-1.5">
                                <Badge v-if="row.allows_upload" variant="cielo">{{ tr('Graphic file') }}</Badge>
                                <Badge v-if="row.a3_percent_bp !== null" variant="sabbia"
                                    >A3 +{{ percent(row.a3_percent_bp) }}%</Badge
                                >
                            </div>
                            <Button
                                v-if="canWrite"
                                size="sm"
                                variant="secondary"
                                icon="pencil"
                                class="mt-auto self-start"
                                @click="edit(row)"
                                >{{ tr('Edit') }}</Button
                            >
                        </div>
                    </li>
                </ul>

                <ol v-else-if="kind === 'tiers'" class="grid gap-3 p-4 sm:grid-cols-2 xl:grid-cols-3">
                    <li
                        v-for="(row, i) in visible"
                        :key="row.id"
                        class="relative flex items-center gap-4 rounded-xl border p-4"
                        :class="[
                            editing === row.id ? 'border-mare-600 ring-2 ring-mare-500/20' : 'border-zinc-200',
                            row.active ? 'bg-white' : 'bg-zinc-50',
                        ]"
                    >
                        <span
                            class="grid size-10 shrink-0 place-items-center rounded-full text-sm font-semibold"
                            :class="row.active ? 'bg-mare-600 text-white' : 'bg-zinc-200 text-zinc-500'"
                            >{{ i + 1 }}</span
                        >
                        <div class="min-w-0 flex-1">
                            <p class="text-lg font-semibold text-zinc-900 tabular-nums">
                                {{ ranges.get(row.id) }}
                                <span class="text-sm font-normal text-zinc-500">{{ tr('pieces') }}</span>
                            </p>
                            <Badge v-if="!row.active" variant="secondary" dot>{{ activeLabel(false) }}</Badge>
                            <p v-else class="text-xs text-zinc-500">
                                {{ tr('Threshold:') }} {{ row.minimum }} {{ row.minimum === 1 ? 'pezzo' : 'pezzi' }}
                            </p>
                        </div>
                        <Button
                            v-if="canWrite"
                            size="sm"
                            variant="secondary"
                            icon="pencil"
                            :aria-label="'Modifica ' + label(row)"
                            @click="edit(row)"
                        />
                    </li>
                </ol>

                <table v-else class="w-full text-sm">
                    <thead>
                        <tr class="text-left text-xs font-medium text-zinc-500">
                            <th v-if="kind === 'types'" scope="col" class="w-20 px-4 py-2.5 font-medium">
                                {{ tr('Order') }}
                            </th>
                            <th v-if="kind === 'codes'" scope="col" class="w-32 px-4 py-2.5 font-medium">
                                {{ tr('Code') }}
                            </th>
                            <th scope="col" class="px-4 py-2.5 font-medium">
                                {{ kind === 'codes' ? tr('Description') : tr('Name') }}
                            </th>
                            <th scope="col" class="px-4 py-2.5 font-medium">{{ tr('Status') }}</th>
                            <th v-if="canWrite" scope="col" class="px-4 py-2.5">
                                <span class="sr-only">{{ tr('Actions') }}</span>
                            </th>
                        </tr>
                    </thead>
                    <tbody class="divide-y divide-zinc-100 border-t border-zinc-100">
                        <tr
                            v-for="row in visible"
                            :key="row.id"
                            class="transition-colors hover:bg-zinc-50"
                            :class="{ 'bg-mare-500/5': editing === row.id }"
                        >
                            <td v-if="kind === 'types'" class="px-4 py-3 text-zinc-500 tabular-nums">
                                {{ row.sort_order }}
                            </td>
                            <td v-if="kind === 'codes'" class="px-4 py-3">
                                <span
                                    class="rounded-md bg-zinc-100 px-2 py-1 font-mono text-xs font-semibold text-zinc-800"
                                    >{{ row.code }}</span
                                >
                            </td>
                            <th scope="row" class="px-4 py-3 text-left font-medium text-zinc-900">
                                <span :class="{ 'text-zinc-500': !row.active }">{{ row.name }}</span>
                                <Link
                                    v-if="kind === 'codes'"
                                    :href="'/admin/catalog/customizations/matrix?code=' + row.id"
                                    class="block text-xs font-medium text-mare-800 hover:underline"
                                    >{{ tr('Open list') }}</Link
                                >
                                <Badge v-if="kind === 'types' && row.supports_format" variant="sabbia" class="ml-2"
                                    >A4 / A3</Badge
                                >
                            </th>
                            <td class="px-4 py-3">
                                <Badge :variant="row.active ? 'primary' : 'secondary'" dot>{{
                                    activeLabel(row.active)
                                }}</Badge>
                            </td>
                            <td v-if="canWrite" class="px-4 py-2 text-right">
                                <Button size="sm" variant="secondary" icon="pencil" @click="edit(row)">{{
                                    tr('Edit')
                                }}</Button>
                            </td>
                        </tr>
                    </tbody>
                </table>
            </section>

            <aside
                v-if="editing !== null && canWrite"
                ref="editor"
                :inert="busy"
                :aria-busy="busy"
                class="rounded-xl border border-zinc-200 bg-white shadow-sm scroll-mt-20"
                :class="{ 'lg:sticky lg:top-4': !editingCode }"
                :aria-label="(editing ? tr('Edit ') : tr('Add ')) + section.noun"
            >
                <header class="flex items-center justify-between gap-3 border-b border-zinc-100 px-5 py-4">
                    <div>
                        <p class="text-xs font-medium tracking-wide text-zinc-500 uppercase">
                            {{ editing ? tr('Edit') : tr('New item') }}
                        </p>
                        <h2 class="text-sm font-semibold text-zinc-900">
                            {{
                                editing
                                    ? kind === 'tiers'
                                        ? 'Da ' + form.minimum + ' pezzi'
                                        : form.name || section.noun
                                    : 'Aggiungi ' + section.noun
                            }}
                        </h2>
                    </div>
                    <Button variant="secondary" size="sm" icon="close" :aria-label="tr('Close')" @click="closeEditor" />
                </header>
                <form class="grid gap-4 p-5" @submit.prevent="save">
                    <ModelInput
                        v-if="kind === 'codes' || kind === 'positions'"
                        id="print-code"
                        :label="tr('Code')"
                        v-model="form.code"
                        required
                        maxlength="64"
                        :error="form.errors.code"
                    />
                    <ModelInput
                        v-if="kind !== 'tiers'"
                        id="print-name"
                        :label="kind === 'codes' ? tr('Description') : tr('Name')"
                        v-model="form.name"
                        required
                        maxlength="120"
                        :error="form.errors.name"
                    />
                    <ModelInput
                        v-if="kind === 'positions' || kind === 'types'"
                        id="print-order"
                        :label="tr('Order')"
                        :hint="tr('The lowest numbers appear first.')"
                        v-model="form.sort_order"
                        type="number"
                        required
                        min="0"
                        max="999999"
                        :error="form.errors.sort_order"
                    />
                    <template v-if="kind === 'positions'">
                        <div class="flex items-center gap-3">
                            <span
                                class="relative grid size-16 shrink-0 place-items-center overflow-hidden rounded-lg border border-zinc-200 bg-zinc-50"
                            >
                                <img
                                    v-if="positionImage(form.image)"
                                    :src="positionImage(form.image)"
                                    alt=""
                                    class="absolute inset-0 size-full object-contain p-1"
                                />
                                <Icon v-else name="image" class="text-zinc-300" />
                            </span>
                            <div class="min-w-0 flex-1">
                                <FormSelect
                                    id="print-image"
                                    :label="tr('Position image')"
                                    :model-value="form.image in positionFigures ? form.image : form.image ? 'url' : ''"
                                    :options="imageChoices"
                                    @update:model-value="form.image = $event === 'url' ? 'https://' : ($event ?? '')"
                                />
                            </div>
                        </div>
                        <ModelInput
                            v-if="form.image && !(form.image in positionFigures)"
                            id="print-image-url"
                            :label="tr('URL image image')"
                            type="url"
                            required
                            v-model="form.image"
                            :error="form.errors.image"
                        />
                        <FormInput
                            id="print-a3"
                            :label="tr('A3 surcharge (%)')"
                            :hint="tr('Leaves blank if the position does not include the A3 format.')"
                            type="number"
                            min="0"
                            max="100"
                            step="0.01"
                            :placeholder="tr('No A3 format')"
                            :value="form.a3_percent"
                            :error="(form.errors as Record<string, string>).a3_percent_bp"
                            @input="form.a3_percent = ($event.target as HTMLInputElement).value"
                        />
                    </template>
                    <ModelInput
                        v-if="kind === 'tiers'"
                        id="print-minimum"
                        :label="tr('Initial amount')"
                        :hint="tr('This tier applies from this quantity upwards.')"
                        v-model="form.minimum"
                        type="number"
                        min="1"
                        max="999999"
                        required
                        :error="form.errors.minimum"
                    />
                    <fieldset class="grid gap-2">
                        <legend class="mb-1.5 text-sm font-medium text-zinc-900">{{ tr('Options') }}</legend>
                        <label
                            v-if="kind === 'positions'"
                            class="flex cursor-pointer items-start gap-3 rounded-lg border border-zinc-200 px-3 py-2.5 hover:bg-zinc-50"
                        >
                            <FormCheckbox v-model="form.allows_upload" class="mt-0.5" />
                            <span class="grid text-sm"
                                ><span class="font-medium text-zinc-900">{{ tr('Allows graphic file') }}</span
                                ><span class="text-zinc-500">{{
                                    tr('The customer can upload their own logo.')
                                }}</span></span
                            >
                        </label>
                        <label
                            v-if="kind === 'types'"
                            class="flex cursor-pointer items-start gap-3 rounded-lg border border-zinc-200 px-3 py-2.5 hover:bg-zinc-50"
                        >
                            <FormCheckbox v-model="form.supports_format" class="mt-0.5" />
                            <span class="grid text-sm"
                                ><span class="font-medium text-zinc-900">{{ tr('Allows A4/A3 choice') }}</span
                                ><span class="text-zinc-500">{{
                                    tr('Shows the choice of the print format.')
                                }}</span></span
                            >
                        </label>
                        <label
                            class="flex cursor-pointer items-start gap-3 rounded-lg border border-zinc-200 px-3 py-2.5 hover:bg-zinc-50"
                        >
                            <FormCheckbox v-model="form.active" class="mt-0.5" />
                            <span class="grid text-sm"
                                ><span class="font-medium text-zinc-900">{{ activeLabel(true) }}</span
                                ><span class="text-zinc-500">{{
                                    tr('Inactive voices are not proposed to customers.')
                                }}</span></span
                            >
                        </label>
                    </fieldset>
                    <fieldset v-if="kind === 'codes'" class="min-w-0">
                        <legend class="text-base font-semibold text-zinc-900">
                            {{ tr('Positions and printing techniques ·') }} {{ enabledPositions }} {{ tr('of') }}
                            {{ codePositions.length }} {{ tr('print positions') }}
                        </legend>
                        <p class="mt-1 mb-4 text-sm text-zinc-600">
                            {{
                                tr(
                                    'Open a position and select at least one technique to enable it. The configurator shows only active items with complete prices in the Matrix.',
                                )
                            }}
                        </p>
                        <Alert v-if="!codePositions.length || !types.length">{{
                            tr('Create at least one location and a technique to configure the code.')
                        }}</Alert>
                        <div v-else class="grid items-start gap-3 xl:grid-cols-2">
                            <details
                                v-for="row in codePositions"
                                :key="row.position.id"
                                :open="row.links.some((link) => link.active)"
                                class="rounded-lg border"
                                :class="row.selected.length ? 'border-mare-500' : 'border-zinc-200'"
                            >
                                <summary class="cursor-pointer rounded-lg bg-zinc-50 px-3 py-3 text-sm font-medium">
                                    <img
                                        v-if="positionImage(row.position.image)"
                                        :src="positionImage(row.position.image)"
                                        alt=""
                                        class="mx-1 inline-block size-10 object-contain"
                                    />
                                    {{ row.position.name }} {{ row.position.active ? '' : '(inattiva)' }}
                                    <Badge class="ml-1" :variant="row.selected.length ? 'primary' : 'secondary'"
                                        >{{ row.selected.length }} / {{ types.length }}</Badge
                                    >
                                </summary>
                                <div class="flex gap-4 px-4 pt-3 text-xs font-medium text-mare-800">
                                    <button type="button" @click="row.selected = types.map((t) => t.id)">
                                        {{ tr('Select all') }}
                                    </button>
                                    <button type="button" @click="row.selected = []">
                                        {{ tr('Disable position') }}
                                    </button>
                                </div>
                                <div class="grid gap-1 p-3 sm:grid-cols-2">
                                    <label
                                        v-for="technique in types"
                                        :key="technique.id"
                                        class="flex cursor-pointer items-center gap-2 rounded-md p-1.5 text-sm hover:bg-zinc-50"
                                    >
                                        <FormCheckbox v-model="row.selected" :value="technique.id" class="shrink-0" />
                                        {{ technique.name }} {{ technique.active ? '' : '(inattiva)' }}
                                    </label>
                                </div>
                            </details>
                        </div>
                    </fieldset>
                    <Alert v-if="otherErrors.length" tone="error"
                        ><p v-for="message in otherErrors" :key="message">{{ message }}</p></Alert
                    >
                    <div
                        class="flex gap-2 border-t border-zinc-100 bg-white pt-4"
                        :class="{ 'sticky bottom-0 pb-4': editingCode }"
                    >
                        <Button type="submit" icon="check" :disabled="busy">{{ tr('Save') }}</Button
                        ><Button variant="secondary" @click="closeEditor">{{ tr('Cancel') }}</Button>
                    </div>
                </form>
            </aside>
        </div>
    </div>
</template>
