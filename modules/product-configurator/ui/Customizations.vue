<script setup lang="ts">
import { useRegionalFormat } from '../../../resources/js/composables/regionalFormat';
import { useInterfaceLanguage } from '../../../resources/js/composables/interfaceLanguage';
import messagesIT from '../../../resources/translations/ui/configurator.json';

import PrintPricingGuide from './PrintPricingGuide.vue';
import { useVersion } from './version';
import FormCheckbox from '@/components/FormCheckbox.vue';
import { Head, Link, router, setLayoutProps, useForm } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import FormSelect from '@/components/FormSelect.vue';
import ModelInput from '@/components/catalog/ModelInput.vue';
import { lostCombinations, lossWarning, printCodeChoices, tierRanges } from './customizations';
import { positionImage } from './positionImages';
import Alert from '@/components/Alert.vue';
import Badge from '@/components/Badge.vue';
import ButtonLink from '@/components/ButtonLink.vue';
import Button from '@/components/Button.vue';
import GuideButton from '@/components/GuideButton.vue';
import Icon from '@/components/Icon.vue';
import PrintRateTools from './PrintRateTools.vue';
import PrintDuplicates from './PrintDuplicates.vue';
import type { DuplicateGroup } from './customizations';
import PrintBatch from './PrintBatch.vue';
import type { ListTarget } from './customizations';
import PrintDirectory from './PrintDirectory.vue';
import { useAdminPermissions } from '@/composables/adminPermissions';
import type { CodeLink, Directory, PrintCombination, PrintEntry, PrintList, PrintPrice } from './customizations';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT, 'configurator');
const version = useVersion();
const guideOpen = ref(false);
defineOptions({ inheritAttrs: false });
const props = withDefaults(
    defineProps<{
        section: Directory | 'matrix' | 'lists';
        lists?: PrintList[];
        duplicates?: DuplicateGroup[];
        types?: PrintEntry[];
        positions?: PrintEntry[];
        codeLinks?: CodeLink[];
        codes?: PrintEntry[];
        tiers?: PrintEntry[];
        tierVersion?: string;
        availableIds?: number[];
        selectedCode?: number;
        combinations?: PrintCombination[];
        prices?: PrintPrice[];
        currency?: string;
        priceMode?: string;
    }>(),
    {
        lists: () => [],
        duplicates: () => [],
        types: () => [],
        positions: () => [],
        codeLinks: () => [],
        codes: () => [],
        tiers: () => [],
        tierVersion: '',
        availableIds: () => [],
        selectedCode: 0,
        combinations: () => [],
        prices: () => [],
        currency: '',
        priceMode: '',
    },
);
const base = '/admin/catalog/customizations';
const titles = {
    matrix: 'Matrice',
    lists: 'Listini di stampa',
    types: 'Tecniche',
    positions: 'Posizioni',
    codes: 'Codici Stampa',
    tiers: 'Scaglioni',
};
const title = computed(() => titles[props.section]);
setLayoutProps({ title: title.value });
const dir = computed(() => (props.section === 'matrix' || props.section === 'lists' ? null : props.section));
const can = useAdminPermissions();
const editing = ref<number | null>(null);
const amount = (cents: number) => (cents / 100).toFixed(2);
const ratesByCombination = computed(() => {
    const grouped = new Map<number, Map<number, PrintPrice>>();
    for (const price of props.prices) {
        const rates = grouped.get(price.combination_id) ?? new Map<number, PrintPrice>();
        rates.set(price.tier_id, price);
        grouped.set(price.combination_id, rates);
    }
    return grouped;
});
const activeTiers = computed(() => props.tiers.filter((t) => t.active));
function complete(c: PrintCombination) {
    return activeTiers.value.every((t) => ratesByCombination.value.get(c.id)?.has(t.id));
}
const ranges = computed(() => tierRanges(props.tiers));
const selected = computed(() => props.codes.find((c) => c.id === props.selectedCode));
const positionsById = computed(() => new Map(props.positions.map((p) => [p.id, p])));
const summary = computed(() => {
    const active = props.combinations.filter((c) => c.active);
    const done = active.filter(complete).length;
    return { total: props.combinations.length, done, missing: active.length - done };
});
const money = computed(() =>
    props.currency
        ? new Intl.NumberFormat(formats.locale.value, { style: 'currency', currency: props.currency })
        : new Intl.NumberFormat(formats.locale.value, { minimumFractionDigits: 2 }),
);
function startingPrice(c: PrintCombination) {
    const prices = ratesByCombination.value.get(c.id);
    const rates = activeTiers.value.flatMap((t) => prices?.get(t.id)?.unit_cents ?? []);
    return rates.length ? money.value.format(Math.min(...rates) / 100) : '';
}
function filledRates(c: PrintCombination) {
    return activeTiers.value.filter((t) => ratesByCombination.value.get(c.id)?.has(t.id)).length;
}
const groups = computed(() => {
    const byPosition = new Map<number, PrintCombination[]>();
    for (const c of props.combinations) byPosition.set(c.position_id, [...(byPosition.get(c.position_id) ?? []), c]);
    return [...byPosition].map(([id, rows]) => ({
        id,
        position: positionsById.value.get(id),
        name: rows[0].position,
        rows,
    }));
});
const checked = ref<number[]>([]);
const library = computed(() => props.section === 'lists' || form.targets.length > 0);
const editingCombination = computed(() =>
    library.value ? undefined : props.combinations.find((c) => c.id === editing.value),
);
const currentList = computed(() =>
    props.lists.find((l) => l.id === (library.value ? editing.value : editingCombination.value?.list_id)),
);
const target = ref(0);
const source = computed(() => props.lists.find((l) => l.id === target.value));
const assignment = useForm({
    tier_version: '',
    confirmed_loss: 0,
    action: '',
    id: 0,
    revision: 0,
    code_id: 0,
    list_id: 0,
    list_revision: 0,
    currency: '',
    price_mode: '',
});
async function assign(action: string) {
    const c = editingCombination.value;
    if (!c || !(await version.check())) return;
    const loss =
        source.value && action !== 'detach'
            ? lostCombinations(props.tiers, source.value.prices, props.availableIds, [c])
            : 0;
    if (
        action !== 'detach' &&
        !window.confirm(
            'Sostituire tutti i prezzi, impianti e minimo garantito con quelli del listino ' +
                source.value?.code +
                '?' +
                lossWarning(loss),
        )
    )
        return;
    Object.assign(assignment, {
        action,
        id: c.id,
        tier_version: form.tier_version,
        confirmed_loss: loss,
        revision: c.revision,
        code_id: c.code_id,
        list_id: target.value,
        list_revision: source.value?.revision ?? 0,
        currency: props.currency,
        price_mode: props.priceMode,
    });
    assignment.post(base + '/assignments', {
        headers: version.headers,
        onSuccess: () => {
            closeEditor();
        },
    });
}
const form = useForm({
    tier_version: '',
    confirmed_loss: 0,
    targets: [] as ListTarget[],
    code: '',
    name: '',
    code_id: 0,
    type_id: 0,
    position_id: 0,
    revision: 0,
    active: true,
    guaranteed_quantity: 0,
    guaranteed: '',
    rates: [] as { tier_id: number; unit: string; setup: string }[],
    currency: props.currency,
    price_mode: props.priceMode,
});
function edit(c?: PrintCombination) {
    guideOpen.value = false;
    target.value = 0;
    assignment.clearErrors();
    form.reset();
    form.tier_version = props.tierVersion;
    form.currency = props.currency;
    form.price_mode = props.priceMode;
    form.clearErrors();
    editing.value = c?.id ?? 0;
    form.code_id = props.selectedCode;
    form.type_id = c?.type_id ?? 0;
    form.position_id = c?.position_id ?? 0;
    form.revision = c?.revision ?? 0;
    form.active = c?.active ?? true;
    form.guaranteed = c?.guaranteed_cents ? amount(c.guaranteed_cents) : '';
    form.guaranteed_quantity = c?.guaranteed_quantity ?? 0;
    form.rates = props.tiers.map((t) => {
        const p = ratesByCombination.value.get(c?.id ?? 0)?.get(t.id);
        return {
            tier_id: t.id,
            unit: p ? amount(p.unit_cents) : '',
            setup: p?.setup_cents ? amount(p.setup_cents) : '',
        };
    });
}
function newBatchList(targets: ListTarget[]) {
    edit();
    form.targets = targets;
}
function closeEditor() {
    editing.value = null;
    form.targets = [];
    checked.value = [];
}
function editList(list?: PrintList, duplicate = false) {
    edit();
    if (!list) return;
    if (!duplicate) {
        editing.value = list.id;
        form.code = list.code;
        form.revision = list.revision;
    }
    form.name = list.name;
    form.guaranteed_quantity = list.guaranteed_quantity;
    form.guaranteed = list.guaranteed_cents ? amount(list.guaranteed_cents) : '';
    for (const row of form.rates) {
        const rate = list.prices.find((r) => r.tier_id === row.tier_id);
        if (rate) {
            row.unit = amount(rate.unit_cents);
            row.setup = rate.setup_cents ? amount(rate.setup_cents) : '';
        }
    }
}
async function save() {
    if (!(await version.check())) return;
    const options = {
        headers: version.headers,
        preserveScroll: true,
        onSuccess: () => {
            closeEditor();
        },
    };
    const targets = library.value
        ? form.targets.length
            ? form.targets
            : (currentList.value?.links ?? [])
        : editingCombination.value
          ? [editingCombination.value]
          : [];
    const loss = lostCombinations(
        props.tiers,
        !library.value && !form.active ? [] : form.rates.filter((r) => r.unit.trim()),
        props.availableIds,
        targets,
    );
    let question = '';
    if (form.targets.length)
        question = 'Creare il listino e applicarne gli importi a ' + form.targets.length + ' combinazioni?';
    else if (library.value && targets.length)
        question = 'Aggiornare tutte le ' + targets.length + ' combinazioni collegate a questo listino?';
    if ((question || loss) && !window.confirm((question + lossWarning(loss)).trim())) return;
    form.confirmed_loss = loss;
    if (library.value) {
        if (editing.value) form.put(base + '/lists/' + editing.value, options);
        else form.post(base + '/lists', options);
        return;
    }
    if (editing.value) form.put(base + '/combinations/' + editing.value, options);
}
</script>
<template>
    <Head :title="title" />
    <PrintDirectory
        v-if="dir"
        :key="dir"
        :kind="dir"
        :rows="props[dir]"
        :positions="positions"
        :types="types"
        :links="codeLinks"
        :can-write="can('products.write')"
    />
    <div v-else class="space-y-4">
        <section v-if="library && editing === null" class="rounded-xl border border-zinc-200 bg-white shadow-xs">
            <header class="flex flex-wrap items-center gap-3 p-5">
                <div class="flex-1">
                    <h2 class="font-semibold">{{ tr('Print price lists') }}</h2>
                    <p class="text-sm text-zinc-500">
                        {{ tr('Share the amounts between more techniques, positions and print codes.') }}
                    </p>
                </div>
                <GuideButton v-model="guideOpen" controls="print-list-guide" />
                <Button v-if="can('products.write')" icon="plus" @click="editList()">{{ tr('New list') }}</Button>
            </header>
            <section
                id="print-list-guide"
                v-show="guideOpen"
                aria-labelledby="print-guide-title"
                class="mx-5 mb-4 space-y-4 rounded-lg border border-mare-600/20 bg-mare-500/5 p-4 text-sm leading-6 text-zinc-700 sm:p-5"
            >
                <div class="max-w-3xl">
                    <h3 id="print-guide-title" class="text-base font-semibold text-zinc-900">
                        {{ tr('How Shared Lists Work') }}
                    </h3>
                    <p class="mt-1">
                        {{
                            tr(
                                'A list collects print costs per batch of quantities. You can use it for multiple processing, even with different print codes.',
                            )
                        }}
                    </p>
                    <p class="mt-2">
                        <strong>{{ tr('Example.') }}</strong>
                        {{
                            tr(
                                'If the screen printing on the front and back costs the same, connect both positions to the same price list. If you change the price for 100 pieces, the new amount is valid for both.',
                            )
                        }}
                    </p>
                </div>
                <div class="grid gap-5 border-t border-mare-600/15 pt-4 lg:grid-cols-2">
                    <div>
                        <h4 class="font-semibold text-zinc-900">{{ tr('If you start from scratch') }}</h4>
                        <ol class="mt-2 list-decimal space-y-2 pl-5 marker:font-semibold marker:text-mare-800">
                            <li>
                                {{ tr('Choose') }} <strong>{{ tr('New list') }}</strong
                                >{{ tr('. Enter a recognizable code, for example SER-01, and a description.') }}
                            </li>
                            <li>
                                {{
                                    tr(
                                        'For each quantity range, enter the price per piece and any setup fee, charged once for processing.',
                                    )
                                }}
                            </li>
                            <li>
                                {{ tr('Press') }} <strong>{{ tr('Save list') }}</strong>. Nella
                                <strong>{{ tr('Matrix') }}</strong>
                                {{ tr('select the jobs, choose the list and press') }}
                                <strong>{{ tr('Assign list') }}</strong
                                >{{ tr('. The amounts of the list replace those of the selected rows.') }}
                            </li>
                        </ol>
                    </div>
                    <div>
                        <h4 class="font-semibold text-zinc-900">
                            {{ tr('If you have already entered the same prices several times') }}
                        </h4>
                        <ol class="mt-2 list-decimal space-y-2 pl-5 marker:font-semibold marker:text-mare-800">
                            <li>
                                {{ tr('Open') }} <strong>{{ tr('Identify identical lists') }}</strong>
                                {{
                                    tr(
                                        'and choose a group. The comparison includes prices and setup fees of all the tiers, even inactive, and the minimum charge.',
                                    )
                                }}
                            </li>
                            <li>
                                {{
                                    tr(
                                        'Select only the jobs you want to update together in the future. To create a new list select at least two and indicate code and description. If a compatible list appears, you can choose it as a',
                                    )
                                }}
                                <strong>{{ tr('Destination') }}</strong> {{ tr('also for only one processing.') }}
                            </li>
                            <li>
                                {{ tr('Press') }} <strong>{{ tr('Merge selection') }}</strong>
                                {{
                                    tr(
                                        'The current prices remain the same, since then every change to the price list applies to all related jobs.',
                                    )
                                }}
                            </li>
                        </ol>
                    </div>
                </div>
                <PrintPricingGuide>
                    {{
                        tr(
                            'If front and back share a complete list and cancel the price from 100 pieces, both processing becomes unavailable for all quantities, even for 10 pieces.',
                        )
                    }}
                </PrintPricingGuide>
                <p class="rounded-md bg-white p-3">
                    <strong>{{ tr('Do you want to keep independent prices?') }}</strong> {{ tr('In the Matrix') }}
                    <strong>{{ tr('Copy prices') }}</strong>
                    {{ tr('to copy the amounts only once. If a processing is already connected, open it and choose') }}
                    <strong>{{ tr('Unplug keeping prices') }}</strong> {{ tr('before you change it.') }}
                </p>
            </section>
            <details v-if="can('products.write')" class="mx-5 mb-4 rounded-lg bg-zinc-50 p-4 text-sm">
                <summary class="cursor-pointer font-medium">
                    {{ tr('Identify identical lists ·') }} {{ duplicates.length }} {{ tr('Groups') }}
                </summary>
                <p class="mt-2">
                    {{
                        tr(
                            'Comparison of independent processes and shared lists on all codes, including setup fees, minimum and inactive tiers. Price lists without prices are excluded.',
                        )
                    }}
                </p>
                <PrintDuplicates
                    v-for="group in duplicates"
                    :key="group.rows.map((r) => r.id + '-' + r.revision).join(',')"
                    :group="group"
                    :ranges="ranges"
                    :currency="currency"
                    :mode="priceMode"
                />
            </details>
            <p v-if="!lists.length" class="p-5 text-sm">
                {{ tr('No shared list. Existing processing keeps its prices.') }}
            </p>
            <div
                v-for="l in lists"
                :key="l.id"
                class="flex flex-wrap items-center gap-4 border-t border-zinc-100 p-5 text-sm"
            >
                <div class="min-w-48 flex-1">
                    <strong>{{ l.code }}</strong> · {{ l.name }}
                    <p class="text-xs text-zinc-500">
                        {{ activeTiers.filter((t) => l.prices.some((r) => r.tier_id === t.id)).length }}/{{
                            activeTiers.length
                        }}
                        {{ tr('active tiers') }}
                    </p>
                </div>
                <span>{{ l.links.length }} {{ tr('combinations') }}</span>
                <Button size="sm" variant="secondary" @click="editList(l)">{{ tr('Open') }}</Button>
                <Button v-if="can('products.write')" size="sm" variant="secondary" @click="editList(l, true)">{{
                    tr('Duplicate')
                }}</Button>
            </div>
        </section>
        <header
            v-if="!library && editing === null"
            class="flex flex-wrap items-end gap-4 rounded-xl border border-zinc-200 bg-white px-5 py-4 shadow-xs"
        >
            <span class="grid size-10 shrink-0 place-items-center self-center rounded-lg bg-mare-500/10 text-mare-800">
                <Icon name="card" />
            </span>
            <div class="min-w-56 flex-1">
                <FormSelect
                    v-if="codes.length"
                    id="matrix-code"
                    :label="tr('Print code')"
                    :model-value="String(selectedCode)"
                    :options="printCodeChoices(codes)"
                    @update:model-value="router.get(base + '/matrix', { code: Number($event) })"
                />
                <p v-else class="text-sm text-zinc-600">
                    {{ tr('To create a list at least one needs') }}
                    <Link :href="base + '/codes'" class="font-medium text-mare-800 hover:underline">{{
                        tr('Print code [2]')
                    }}</Link
                    >.
                </p>
            </div>
            <dl v-if="selected" class="flex flex-wrap gap-2 text-center">
                <div class="min-w-24 rounded-lg bg-zinc-50 px-3 py-2 ring-1 ring-zinc-200">
                    <dt class="text-xs text-zinc-500">{{ tr('Print options') }}</dt>
                    <dd class="text-lg font-semibold text-zinc-900 tabular-nums">{{ summary.total }}</dd>
                </div>
                <div class="min-w-24 rounded-lg bg-mare-500/5 px-3 py-2 ring-1 ring-mare-600/15">
                    <dt class="text-xs text-mare-800">Complete</dt>
                    <dd class="text-lg font-semibold text-mare-800 tabular-nums">{{ summary.done }}</dd>
                </div>
                <div
                    class="min-w-24 rounded-lg px-3 py-2 ring-1"
                    :class="summary.missing ? 'bg-sabbia-200/40 ring-sabbia-700/20' : 'bg-zinc-50 ring-zinc-200'"
                >
                    <dt class="text-xs" :class="summary.missing ? 'text-sabbia-900' : 'text-zinc-500'">
                        {{ tr('Incomplete') }}
                    </dt>
                    <dd
                        class="text-lg font-semibold tabular-nums"
                        :class="summary.missing ? 'text-sabbia-900' : 'text-zinc-900'"
                    >
                        {{ summary.missing }}
                    </dd>
                </div>
            </dl>
            <div class="ml-auto flex flex-wrap items-center justify-end gap-3 self-center">
                <GuideButton v-model="guideOpen" controls="matrix-guide" />
                <ButtonLink
                    v-if="selected && can('products.write')"
                    icon="pencil"
                    :href="base + '/codes?edit=' + selected.id"
                    >{{ tr('Manage combinations') }}</ButtonLink
                >
            </div>
            <section
                id="matrix-guide"
                v-show="guideOpen"
                aria-labelledby="matrix-guide-title"
                class="w-full space-y-4 rounded-lg border border-mare-600/20 bg-mare-500/5 p-4 text-sm leading-6 text-zinc-700 sm:p-5"
            >
                <div class="max-w-3xl">
                    <h3 id="matrix-guide-title" class="text-base font-semibold text-zinc-900">
                        {{ tr('How to use lists in the Matrix') }}
                    </h3>
                    <p class="mt-1">
                        {{ tr('Choose a') }} <strong>{{ tr('Print code') }}</strong
                        >{{
                            tr(
                                '. Each row pairs a technique with a position, such as screen printing on the front. To add a missing combination, use',
                            )
                        }}
                        <strong>{{ tr('Manage combinations') }}</strong>.
                    </p>
                    <p class="mt-2">
                        {{ tr('For a single line, press') }} <strong>{{ tr('Open') }}</strong
                        >{{ tr('. For multiple rows, check the boxes or use') }}
                        <strong>{{ tr('Select by technique') }}</strong
                        >{{ tr('. Check the number of selected combinations before proceeding.') }}
                    </p>
                </div>
                <div class="grid gap-4 border-t border-mare-600/15 pt-4 lg:grid-cols-3">
                    <div>
                        <h4 class="font-semibold text-zinc-900">{{ tr('Assign a list') }}</h4>
                        <p>
                            {{ tr('Choose the list and press') }} <strong>{{ tr('Connect') }}</strong>
                            {{ tr('for a single line or') }} <strong>{{ tr('Assign list') }}</strong>
                            {{ tr('future changes to the list will update all linked rows.') }}
                        </p>
                        <p class="mt-2">
                            {{ tr('If the list does not yet exist, select the rows and press') }}
                            <strong>{{ tr('Create and assign new list') }}</strong>.
                        </p>
                    </div>
                    <div>
                        <h4 class="font-semibold text-zinc-900">{{ tr('Copy prices [2]') }}</h4>
                        <p>
                            {{ tr('Choose the starting list and rewards') }} <strong>{{ tr('Copy prices') }}</strong
                            >{{
                                tr(
                                    '. Each line receives an independent copy and loses the previous link. You can then edit it with',
                                )
                            }}
                            <strong>{{ tr('Open') }}</strong>.
                        </p>
                    </div>
                    <div>
                        <h4 class="font-semibold text-zinc-900">{{ tr('Unplug a list') }}</h4>
                        <p>
                            {{ tr('To keep current amounts, open the line and rewards') }}
                            <strong>{{ tr('Unplug keeping prices') }}</strong>{{ tr('. For multiple lines use') }}
                            <strong>{{ tr('Disconnect list') }}</strong
                            >{{ tr('. The command only appears if all selected rows are connected.') }}
                        </p>
                    </div>
                </div>
                <PrintPricingGuide>
                    {{
                        tr(
                            'If you assign or copy a price list with 9 of 10 active tiers filled in to three rows, one already incomplete, the warning counts the two rows that will become unavailable at all quantities.',
                        )
                    }}
                </PrintPricingGuide>
                <p class="rounded-md bg-white p-3">
                    <strong>{{ tr('Before confirming.') }}</strong>
                    {{
                        tr(
                            'Assigning a price list or copying the prices replaces prices per piece, setup fees and minimum charge of the selected rows. If you want to change only the price of the back, disconnect the line first and then reopen it. The front will stay linked.',
                        )
                    }}
                </p>
            </section>
        </header>

        <Alert v-if="!activeTiers.length" tone="warning">
            <p>
                {{ tr('No active tier: define') }}
                <Link :href="base + '/tiers'" class="font-medium underline">{{ tr('quantity tiers') }}</Link>
                {{ tr('before entering the prices.') }}
            </p>
        </Alert>

        <section
            v-if="!library && editing === null && selected"
            class="overflow-hidden rounded-xl border border-zinc-200 bg-white shadow-xs"
        >
            <header class="flex flex-wrap items-center justify-between gap-3 border-b border-zinc-100 px-5 py-4">
                <div class="min-w-0">
                    <h2 class="text-sm font-semibold text-zinc-900">
                        <span class="mr-1.5 rounded-md bg-zinc-100 px-1.5 py-0.5 font-mono text-xs">{{
                            selected.code
                        }}</span>
                        {{ selected.name }}
                    </h2>
                    <p class="mt-1 text-xs text-zinc-500">
                        {{ tr('Amounts in') }} {{ currency }},
                        {{ priceMode === 'inclusive' ? tr('Including VAT') : tr('Excluding VAT') }}.
                    </p>
                </div>
            </header>
            <PrintBatch
                v-if="can('products.write') && combinations.length"
                :key="selectedCode"
                :tiers="tiers"
                :tier-version="tierVersion"
                :available-ids="availableIds"
                v-model="checked"
                :code="selectedCode"
                :types="types"
                :lists="lists"
                :rows="combinations"
                :currency="currency"
                :mode="priceMode"
                @create="newBatchList"
            />
            <div v-if="!combinations.length" class="grid justify-items-center gap-3 px-6 py-14 text-center">
                <span class="grid size-12 place-items-center rounded-full bg-zinc-100 text-zinc-500">
                    <Icon name="card" />
                </span>
                <p class="max-w-sm text-sm text-zinc-600">
                    {{ tr('No processing for this code.') }}
                    <span v-if="can('products.write')"
                        >{{ tr('Open') }} <strong>{{ tr('Manage combinations') }}</strong>
                        {{ tr('to match print positions and techniques.') }}</span
                    >
                </p>
            </div>
            <div v-else class="overflow-x-auto">
                <table class="w-full text-sm">
                    <caption class="sr-only">
                        {{ tr('Print code list') }}
                    </caption>
                    <thead>
                        <tr class="text-left text-xs text-zinc-500">
                            <th scope="col" class="px-5 py-2.5 font-medium">{{ tr('Technique') }}</th>
                            <th scope="col" class="px-4 py-2.5 font-medium">{{ tr('Prices') }}</th>
                            <th scope="col" class="px-4 py-2.5 text-right font-medium">{{ tr('Starting from') }}</th>
                            <th scope="col" class="px-4 py-2.5 font-medium">{{ tr('Price list') }}</th>
                            <th scope="col" class="px-5 py-2.5"><span class="sr-only">{{ tr('Actions') }}</span></th>
                        </tr>
                    </thead>
                    <tbody v-for="group in groups" :key="group.id" class="border-t border-zinc-200">
                        <tr class="bg-zinc-50/80">
                            <th colspan="5" scope="colgroup" class="px-5 py-2 text-left">
                                <span class="flex items-center gap-3">
                                    <span
                                        class="relative grid size-9 shrink-0 place-items-center overflow-hidden rounded-lg bg-white ring-1 ring-zinc-200"
                                    >
                                        <img
                                            v-if="positionImage(group.position?.image)"
                                            loading="lazy"
                                            decoding="async"
                                            :src="positionImage(group.position?.image)"
                                            alt=""
                                            class="absolute inset-0 size-full object-contain p-0.5"
                                        />
                                        <Icon v-else name="columns" size="md" class="text-zinc-300" />
                                    </span>
                                    <span class="font-semibold text-zinc-900">{{ group.name }}</span>
                                    <span class="text-xs font-normal text-zinc-500"
                                        >{{ group.rows.length }}
                                        {{ group.rows.length === 1 ? 'lavorazione' : 'lavorazioni' }}</span
                                    >
                                </span>
                            </th>
                        </tr>
                        <tr
                            v-for="c in group.rows"
                            :key="c.id"
                            class="border-t border-zinc-100 transition-colors hover:bg-zinc-50"
                        >
                            <th scope="row" class="py-2.5 pr-4 pl-17 text-left font-medium text-zinc-800">
                                <input
                                    v-if="can('products.write')"
                                    v-model="checked"
                                    class="mr-2"
                                    type="checkbox"
                                    :aria-label="c.technique + ' · ' + c.position"
                                    :value="c.id"
                                />
                                {{ c.technique }}
                            </th>
                            <td class="px-4 py-2.5">
                                <span class="flex items-center gap-2 text-xs text-zinc-500 tabular-nums">
                                    <span class="h-1.5 w-16 overflow-hidden rounded-full bg-zinc-100">
                                        <span
                                            class="block h-full rounded-full"
                                            :class="complete(c) ? 'bg-mare-600' : 'bg-sabbia-700'"
                                            :style="{
                                                width:
                                                    (activeTiers.length
                                                        ? (filledRates(c) / activeTiers.length) * 100
                                                        : 0) + '%',
                                            }"
                                        />
                                    </span>
                                    {{ filledRates(c) }}/{{ activeTiers.length }}
                                </span>
                            </td>
                            <td class="px-4 py-2.5 text-right font-medium text-zinc-900 tabular-nums">
                                {{ startingPrice(c) || '—' }}
                            </td>
                            <td class="px-4 py-2.5">
                                <span v-if="c.list_id" class="mr-2 font-medium">{{
                                    lists.find((l) => l.id === c.list_id)?.code
                                }}</span>
                                <Badge dot :variant="!c.active ? 'secondary' : complete(c) ? 'primary' : 'sabbia'">{{
                                    !c.active ? tr('Inactive') : complete(c) ? tr('Complete') : tr('Incomplete')
                                }}</Badge>
                            </td>
                            <td class="px-5 py-2 text-right">
                                <Button variant="secondary" size="sm" @click="edit(c)">{{ tr('Open') }}</Button>
                            </td>
                        </tr>
                    </tbody>
                </table>
            </div>
        </section>

        <section v-if="editing !== null" class="rounded-xl border border-zinc-200 bg-white shadow-xs">
            <header class="flex flex-wrap items-center justify-between gap-3 border-b border-zinc-100 px-5 py-4">
                <div>
                    <p class="text-xs font-medium tracking-wide text-zinc-500 uppercase">
                        {{ library ? tr('Shared list') : tr('Processing prices') }}
                    </p>
                    <h2 class="text-sm font-semibold text-zinc-900">
                        {{
                            library
                                ? currentList?.code || 'Nuovo listino'
                                : editingCombination
                                  ? editingCombination.technique + ' · ' + editingCombination.position
                                  : selected?.code + ' · ' + selected?.name
                        }}
                    </h2>
                </div>
                <Button
                    variant="secondary"
                    size="sm"
                    icon="close"
                    :aria-label="tr('Close list')"
                    @click="closeEditor"
                />
            </header>
            <form class="space-y-6 p-5" @submit.prevent="save">
                <fieldset class="space-y-6" :disabled="!can('products.write')">
                    <div v-if="library" class="grid gap-4 sm:grid-cols-2">
                        <ModelInput
                            id="list-code"
                            v-model="form.code"
                            :label="tr('List code')"
                            maxlength="64"
                            required
                        />
                        <ModelInput
                            id="list-name"
                            v-model="form.name"
                            :label="tr('Description')"
                            maxlength="120"
                            required
                        />
                        <details
                            v-if="currentList?.links.length"
                            class="col-span-full rounded-lg bg-sabbia-200/40 p-3 text-sm"
                        >
                            <summary class="cursor-pointer">
                                {{ tr('The change will update') }} {{ currentList.links.length }}
                                {{ tr('combinations. View list') }}
                            </summary>
                            <p v-for="link in currentList.links" :key="link.id">{{ link.label }}</p>
                        </details>
                    </div>
                    <div v-else-if="editing && lists.length" class="space-y-3 rounded-lg bg-zinc-50 p-4 text-sm">
                        <p v-if="currentList">
                            {{ tr('Connected to') }} <strong>{{ currentList.code }} · {{ currentList.name }}</strong
                            >{{ tr('. To change only this processing disconnects the list.') }}
                        </p>
                        <div class="flex flex-wrap items-end gap-2">
                            <FormSelect
                                id="list-source"
                                :label="tr('Shared list')"
                                :model-value="String(target)"
                                :options="[
                                    { value: '0', label: 'Scegli listino' },
                                    ...lists.map((l) => ({ value: String(l.id), label: l.code + ' · ' + l.name })),
                                ]"
                                @update:model-value="target = Number($event)"
                            />
                            <Button :disabled="!source || assignment.processing" @click="assign('link')">{{
                                tr('Connect')
                            }}</Button>
                            <Button
                                variant="secondary"
                                :disabled="!source || assignment.processing"
                                @click="assign('copy')"
                                >{{ tr('Copy prices') }}</Button
                            >
                            <Button
                                v-if="currentList"
                                variant="secondary"
                                :disabled="assignment.processing"
                                @click="assign('detach')"
                                >{{ tr('Unplug keeping prices') }}</Button
                            >
                        </div>
                        <Alert v-if="Object.keys(assignment.errors).length" tone="error">{{
                            Object.values(assignment.errors).join(' ')
                        }}</Alert>
                    </div>
                    <fieldset :disabled="!!editingCombination?.list_id" class="space-y-6">
                        <div>
                            <div class="mb-2 flex flex-wrap items-baseline justify-between gap-2">
                                <h3 class="text-sm font-semibold text-zinc-900">{{ tr('Price per tier') }}</h3>
                                <p class="text-xs text-zinc-500">
                                    {{ tr('Amounts in') }} {{ currency }},
                                    {{ priceMode === 'inclusive' ? tr('Including VAT') : tr('Excluding VAT')
                                    }}{{ tr('. The setup fee is applied once for processing.') }}
                                </p>
                            </div>
                            <PrintRateTools
                                v-if="can('products.write') && !editingCombination?.list_id"
                                v-model="form.rates"
                                :ranges="ranges"
                            />
                            <div class="overflow-x-auto rounded-lg border border-zinc-200">
                                <table class="w-full text-sm">
                                    <thead class="bg-zinc-50 text-left text-xs text-zinc-500">
                                        <tr>
                                            <th scope="col" class="px-4 py-2.5 font-medium">
                                                {{ tr('Quantity (pieces)') }}
                                            </th>
                                            <th scope="col" class="px-4 py-2.5 font-medium">
                                                {{ tr('Price per piece') }}
                                            </th>
                                            <th scope="col" class="px-4 py-2.5 font-medium">{{ tr('Setup fee') }}</th>
                                        </tr>
                                    </thead>
                                    <tbody class="divide-y divide-zinc-100">
                                        <tr
                                            v-for="(rate, i) in form.rates"
                                            :key="rate.tier_id"
                                            :class="{ 'bg-zinc-50/60 text-zinc-500': !tiers[i]?.active }"
                                        >
                                            <th scope="row" class="px-4 py-2 text-left font-medium whitespace-nowrap">
                                                <span class="tabular-nums">{{ ranges.get(rate.tier_id) }}</span>
                                                <Badge v-if="!tiers[i]?.active" variant="secondary" class="ml-2">{{
                                                    tr('Inactive')
                                                }}</Badge>
                                            </th>
                                            <td class="px-4 py-2">
                                                <label class="relative block max-w-40">
                                                    <span class="sr-only"
                                                        >{{ tr('Price from') }} {{ tiers[i]?.minimum }}
                                                        {{ tr('pieces') }}</span
                                                    >
                                                    <input
                                                        :id="'print-unit-' + rate.tier_id"
                                                        v-model="rate.unit"
                                                        inputmode="decimal"
                                                        placeholder="0,00"
                                                        :aria-invalid="
                                                            form.errors[`rates.${i}.unit`] ? true : undefined
                                                        "
                                                        class="form-field h-9 pr-12 text-right tabular-nums"
                                                    />
                                                    <span
                                                        class="pointer-events-none absolute inset-y-0 right-3 grid place-items-center text-xs text-zinc-400"
                                                        >{{ currency }}</span
                                                    >
                                                </label>
                                            </td>
                                            <td class="px-4 py-2">
                                                <label class="relative block max-w-40">
                                                    <span class="sr-only"
                                                        >{{ tr('Setup fee from') }} {{ tiers[i]?.minimum }}
                                                        {{ tr('pieces') }}</span
                                                    >
                                                    <input
                                                        :id="'print-setup-' + rate.tier_id"
                                                        v-model="rate.setup"
                                                        inputmode="decimal"
                                                        placeholder="0,00"
                                                        :aria-invalid="
                                                            form.errors[`rates.${i}.setup`] ? true : undefined
                                                        "
                                                        class="form-field h-9 pr-12 text-right tabular-nums"
                                                    />
                                                    <span
                                                        class="pointer-events-none absolute inset-y-0 right-3 grid place-items-center text-xs text-zinc-400"
                                                        >{{ currency }}</span
                                                    >
                                                </label>
                                            </td>
                                        </tr>
                                    </tbody>
                                </table>
                            </div>
                        </div>

                        <div class="rounded-lg bg-zinc-50 p-4 ring-1 ring-zinc-200">
                            <h3 class="text-sm font-semibold text-zinc-900">{{ tr('Guaranteed minimum') }}</h3>
                            <p class="mb-3 text-xs text-zinc-500">
                                {{
                                    tr(
                                        'Under this quantity the minimum applies only if it increases the printing cost and the total with setup fee.',
                                    )
                                }}
                            </p>
                            <div class="grid gap-4 sm:grid-cols-2">
                                <ModelInput
                                    id="print-guaranteed-quantity"
                                    :label="tr('Under the pieces')"
                                    v-model="form.guaranteed_quantity"
                                    type="number"
                                    min="0"
                                    max="999999"
                                    required
                                />
                                <ModelInput
                                    id="print-guaranteed"
                                    :label="'Importo minimo (' + currency + ')'"
                                    v-model="form.guaranteed"
                                    inputmode="decimal"
                                    placeholder="0,00"
                                />
                            </div>
                        </div>
                    </fieldset>
                    <label
                        v-if="!library && !editingCombination?.list_id"
                        class="flex cursor-pointer items-start gap-3 rounded-lg border border-zinc-200 px-3 py-2.5 hover:bg-zinc-50"
                    >
                        <FormCheckbox v-model="form.active" class="mt-0.5" />
                        <span class="grid text-sm"
                            ><span class="font-medium text-zinc-900">{{ tr('Active print option') }}</span
                            ><span class="text-zinc-500">{{
                                tr('Proposed to customers when all prices are complete.')
                            }}</span></span
                        >
                    </label>
                </fieldset>
                <Alert v-if="Object.keys(form.errors).length" tone="error">
                    <p v-for="(message, key) in form.errors" :key="key">{{ message }}</p>
                </Alert>
                <div class="flex gap-2 border-t border-zinc-100 pt-4">
                    <Button
                        v-if="can('products.write') && !editingCombination?.list_id"
                        type="submit"
                        icon="check"
                        :disabled="form.processing"
                        >{{ tr('Save list') }}</Button
                    ><Button variant="secondary" @click="closeEditor">{{ tr('Close') }}</Button>
                </div>
            </form>
        </section>
    </div>
</template>
