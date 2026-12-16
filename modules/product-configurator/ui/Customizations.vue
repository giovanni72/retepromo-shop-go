<script setup lang="ts">
import { useVersion } from './version';
import FormCheckbox from '@/components/FormCheckbox.vue';
import { Head, Link, router, setLayoutProps, useForm } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import FormSelect from '@/components/FormSelect.vue';
import ModelInput from '@/components/catalog/ModelInput.vue';
import { printCodeChoices, tierRanges } from './customizations';
import { positionImage } from './positionImages';
import Alert from '@/components/Alert.vue';
import Badge from '@/components/Badge.vue';
import Button from '@/components/Button.vue';
import Icon from '@/components/Icon.vue';
import PrintDirectory from './PrintDirectory.vue';
import { useAdminPermissions } from '@/composables/adminPermissions';
import type { CodeLink, Directory, PrintCombination, PrintEntry, PrintPrice } from './customizations';

const version = useVersion();
defineOptions({ inheritAttrs: false });
const props = withDefaults(
    defineProps<{
        section: Directory | 'matrix';
        types?: PrintEntry[];
        positions?: PrintEntry[];
        codeLinks?: CodeLink[];
        codes?: PrintEntry[];
        tiers?: PrintEntry[];
        selectedCode?: number;
        combinations?: PrintCombination[];
        prices?: PrintPrice[];
        currency?: string;
        priceMode?: string;
    }>(),
    {
        types: () => [],
        positions: () => [],
        codeLinks: () => [],
        codes: () => [],
        tiers: () => [],
        selectedCode: 0,
        combinations: () => [],
        prices: () => [],
        currency: '',
        priceMode: '',
    },
);
const base = '/admin/catalog/customizations';
const titles = {
    matrix: 'Listini',
    types: 'Tecniche',
    positions: 'Posizioni',
    codes: 'Codici Stampa',
    tiers: 'Scaglioni',
};
const title = computed(() => titles[props.section]);
setLayoutProps({ title: title.value });
const dir = computed(() => (props.section === 'matrix' ? null : props.section));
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
        ? new Intl.NumberFormat('it-IT', { style: 'currency', currency: props.currency })
        : new Intl.NumberFormat('it-IT', { minimumFractionDigits: 2 }),
);
function startingPrice(c: PrintCombination) {
    const rates = [...(ratesByCombination.value.get(c.id)?.values() ?? [])].map((p) => p.unit_cents);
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
const editingCombination = computed(() => props.combinations.find((c) => c.id === editing.value));
const form = useForm({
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
    form.reset();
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
async function save() {
    if (!(await version.check())) return;
    const options = {
        headers: version.headers,
        preserveScroll: true,
        onSuccess: () => {
            editing.value = null;
        },
    };
    if (editing.value) form.put(base + '/combinations/' + editing.value, options);
    else form.post(base + '/combinations', options);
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
        <header class="flex flex-wrap items-end gap-4 rounded-xl border border-zinc-200 bg-white px-5 py-4 shadow-xs">
            <span class="grid size-10 shrink-0 place-items-center self-center rounded-lg bg-mare-500/10 text-mare-800">
                <Icon name="card" />
            </span>
            <div class="min-w-56 flex-1">
                <FormSelect
                    v-if="codes.length"
                    id="matrix-code"
                    label="Codice stampa"
                    :model-value="String(selectedCode)"
                    :options="printCodeChoices(codes)"
                    @update:model-value="router.get(base + '/matrix', { code: Number($event) })"
                />
                <p v-else class="text-sm text-zinc-600">
                    Per creare un listino serve almeno un
                    <Link :href="base + '/codes'" class="font-medium text-mare-800 hover:underline">codice stampa</Link
                    >.
                </p>
            </div>
            <dl v-if="selected" class="flex flex-wrap gap-2 text-center">
                <div class="min-w-24 rounded-lg bg-zinc-50 px-3 py-2 ring-1 ring-zinc-200">
                    <dt class="text-xs text-zinc-500">Lavorazioni</dt>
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
                        Da completare
                    </dt>
                    <dd
                        class="text-lg font-semibold tabular-nums"
                        :class="summary.missing ? 'text-sabbia-900' : 'text-zinc-900'"
                    >
                        {{ summary.missing }}
                    </dd>
                </div>
            </dl>
        </header>

        <Alert v-if="!activeTiers.length" tone="warning">
            <p>
                Nessuno scaglione attivo: definisci gli
                <Link :href="base + '/tiers'" class="font-medium underline">scaglioni di quantità</Link> prima di
                inserire i prezzi.
            </p>
        </Alert>

        <section
            v-if="editing === null && selected"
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
                        Importi in {{ currency }}, {{ priceMode === 'inclusive' ? 'IVA inclusa' : 'IVA esclusa' }}.
                    </p>
                </div>
                <Button v-if="can('products.write')" icon="plus" size="sm" @click="edit()">Aggiungi lavorazione</Button>
            </header>
            <div v-if="!combinations.length" class="grid justify-items-center gap-3 px-6 py-14 text-center">
                <span class="grid size-12 place-items-center rounded-full bg-zinc-100 text-zinc-500">
                    <Icon name="card" />
                </span>
                <p class="max-w-sm text-sm text-zinc-600">
                    Nessuna lavorazione per questo codice. Aggiungi una combinazione di tecnica e posizione per
                    impostarne i prezzi.
                </p>
            </div>
            <div v-else class="overflow-x-auto">
                <table class="w-full text-sm">
                    <caption class="sr-only">
                        Listino per codice stampa
                    </caption>
                    <thead>
                        <tr class="text-left text-xs text-zinc-500">
                            <th scope="col" class="px-5 py-2.5 font-medium">Tecnica</th>
                            <th scope="col" class="px-4 py-2.5 font-medium">Prezzi</th>
                            <th scope="col" class="px-4 py-2.5 text-right font-medium">A partire da</th>
                            <th scope="col" class="px-4 py-2.5 font-medium">Listino</th>
                            <th scope="col" class="px-5 py-2.5"><span class="sr-only">Azioni</span></th>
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
                                <Badge dot :variant="!c.active ? 'secondary' : complete(c) ? 'primary' : 'sabbia'">{{
                                    !c.active ? 'Inattivo' : complete(c) ? 'Completo' : 'Da completare'
                                }}</Badge>
                            </td>
                            <td class="px-5 py-2 text-right">
                                <Button variant="secondary" size="sm" @click="edit(c)">Apri</Button>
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
                        {{ editing ? 'Prezzi della lavorazione' : 'Nuova lavorazione' }}
                    </p>
                    <h2 class="text-sm font-semibold text-zinc-900">
                        {{
                            editingCombination
                                ? editingCombination.technique + ' · ' + editingCombination.position
                                : selected?.code + ' · ' + selected?.name
                        }}
                    </h2>
                </div>
                <Button
                    variant="secondary"
                    size="sm"
                    icon="close"
                    aria-label="Chiudi listino"
                    @click="editing = null"
                />
            </header>
            <form class="space-y-6 p-5" @submit.prevent="save">
                <fieldset class="space-y-6" :disabled="!can('products.write')">
                    <div v-if="!editing" class="grid gap-4 sm:grid-cols-2">
                        <FormSelect
                            id="print-technique"
                            label="Tecnica"
                            :model-value="String(form.type_id)"
                            :options="[
                                { value: '0', label: 'Scegli tecnica', disabled: true },
                                ...types.map((t) => ({ value: String(t.id), label: t.name })),
                            ]"
                            @update:model-value="form.type_id = Number($event)"
                        />
                        <FormSelect
                            id="print-position"
                            label="Posizione"
                            :model-value="String(form.position_id)"
                            :options="[
                                { value: '0', label: 'Scegli posizione', disabled: true },
                                ...positions.map((p) => ({ value: String(p.id), label: p.name })),
                            ]"
                            @update:model-value="form.position_id = Number($event)"
                        />
                    </div>

                    <div>
                        <div class="mb-2 flex flex-wrap items-baseline justify-between gap-2">
                            <h3 class="text-sm font-semibold text-zinc-900">Prezzi per scaglione</h3>
                            <p class="text-xs text-zinc-500">
                                Importi in {{ currency }},
                                {{ priceMode === 'inclusive' ? 'IVA inclusa' : 'IVA esclusa' }}. L’impianto si applica
                                una volta per lavorazione.
                            </p>
                        </div>
                        <div class="overflow-x-auto rounded-lg border border-zinc-200">
                            <table class="w-full text-sm">
                                <thead class="bg-zinc-50 text-left text-xs text-zinc-500">
                                    <tr>
                                        <th scope="col" class="px-4 py-2.5 font-medium">Quantità (pezzi)</th>
                                        <th scope="col" class="px-4 py-2.5 font-medium">Prezzo per pezzo</th>
                                        <th scope="col" class="px-4 py-2.5 font-medium">Impianto</th>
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
                                            <Badge v-if="!tiers[i]?.active" variant="secondary" class="ml-2"
                                                >Inattivo</Badge
                                            >
                                        </th>
                                        <td class="px-4 py-2">
                                            <label class="relative block max-w-40">
                                                <span class="sr-only">Prezzo da {{ tiers[i]?.minimum }} pezzi</span>
                                                <input
                                                    :id="'print-unit-' + rate.tier_id"
                                                    v-model="rate.unit"
                                                    inputmode="decimal"
                                                    placeholder="0,00"
                                                    :aria-invalid="form.errors[`rates.${i}.unit`] ? true : undefined"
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
                                                <span class="sr-only">Impianto da {{ tiers[i]?.minimum }} pezzi</span>
                                                <input
                                                    :id="'print-setup-' + rate.tier_id"
                                                    v-model="rate.setup"
                                                    inputmode="decimal"
                                                    placeholder="0,00"
                                                    :aria-invalid="form.errors[`rates.${i}.setup`] ? true : undefined"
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
                        <h3 class="text-sm font-semibold text-zinc-900">Minimo garantito</h3>
                        <p class="mb-3 text-xs text-zinc-500">
                            Sotto questa quantità il cliente paga almeno l’importo indicato.
                        </p>
                        <div class="grid gap-4 sm:grid-cols-2">
                            <ModelInput
                                id="print-guaranteed-quantity"
                                label="Sotto i pezzi"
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

                    <label
                        class="flex cursor-pointer items-start gap-3 rounded-lg border border-zinc-200 px-3 py-2.5 hover:bg-zinc-50"
                    >
                        <FormCheckbox v-model="form.active" class="mt-0.5" />
                        <span class="grid text-sm"
                            ><span class="font-medium text-zinc-900">Lavorazione attiva</span
                            ><span class="text-zinc-500"
                                >Proposta ai clienti quando tutti i prezzi sono completi.</span
                            ></span
                        >
                    </label>
                </fieldset>
                <Alert v-if="Object.keys(form.errors).length" tone="error">
                    <p v-for="(message, key) in form.errors" :key="key">{{ message }}</p>
                </Alert>
                <div class="flex gap-2 border-t border-zinc-100 pt-4">
                    <Button v-if="can('products.write')" type="submit" icon="check" :disabled="form.processing"
                        >Salva listino</Button
                    ><Button variant="secondary" @click="editing = null">Chiudi</Button>
                </div>
            </form>
        </section>
    </div>
</template>
