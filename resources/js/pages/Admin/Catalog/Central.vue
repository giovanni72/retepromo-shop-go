<script setup lang="ts">
import { useRegistry } from '../../../composables/storeLanguage';
import { useRegionalFormat } from '../../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminCatalog.json';

import { Head, Link, router, usePage } from '@inertiajs/vue3';
import PageHeader from '../../../components/PageHeader.vue';
import { computed, ref } from 'vue';
import FilterActions from '../../../components/admin/FilterActions.vue';
import CentralImportProgress, { type CatalogBatch } from '../../../components/admin/CentralImportProgress.vue';
import ProductThumbnail from '../../../components/ProductThumbnail.vue';
import Card from '../../../components/Card.vue';
import Button from '../../../components/Button.vue';
import { jsonRequest } from '../../../types/requests';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
type Row = {
    id: number;
    name: string;
    model: string;
    brand: string;
    category: string;
    variants: number;
    thumbnail: string;
    has_options: boolean;
    price_cents: number;
    basis_points: number;
    local_id: number;
};
const props = defineProps<{
    items: Row[];
    perPage: number;
    pageSizes: number[];
    brands: { id: number; name: string }[];
    brand: number;
    currency: string;
    localCurrency: string;
    centralMode: 'inclusive' | 'exclusive';
    localMode: 'inclusive' | 'exclusive';
    more: boolean;
    importStatus: 'pending' | 'imported';
    search: string;
    after: number;
}>();
const path = '/admin/catalog/central';
const page = usePage();
const size = ref(props.perPage);
const query = ref(props.search);
const brand = ref(props.brand);
const guide = computed(
    () => page.props.firstSteps && new URL(page.url, 'http://localhost').searchParams.get('guide') === 'product',
);
const listProps = [
    'items',
    'more',
    'currency',
    'localCurrency',
    'centralMode',
    'localMode',
    'brand',
    'search',
    'importStatus',
    'perPage',
    'after',
];
const resetHref = computed(() => path + '?status=' + props.importStatus + (guide.value ? '&guide=product' : ''));
const tabs = [
    { status: 'pending', label: tr('New import') },
    { status: 'imported', label: tr('Synchronization') },
] as const;
const money = computed(
    () => new Intl.NumberFormat(formats.locale.value, { style: 'currency', currency: props.currency }),
);
const action = computed(() => (props.importStatus === 'imported' ? 'sync' : 'import'));
const adjustment = ref<'markup' | 'discount'>('markup');
const percent = ref<number | ''>(0);
const limit = computed(() => (adjustment.value === 'discount' ? 100 : 1000));
const markup = computed(() => (adjustment.value === 'discount' ? -1 : 1) * Number(percent.value));
const validPercent = computed(
    () => percent.value !== '' && Number.isInteger(percent.value) && percent.value >= 0 && percent.value <= limit.value,
);
const convertTax = computed(() => props.centralMode && props.centralMode !== props.localMode);
function localPrice(row: Row) {
    const cents = Math.round((row.price_cents * (100 + markup.value)) / 100);
    if (cents > 999999999999) return tr('Price out of limit');
    const rate = BigInt(10000 + row.basis_points);
    const [numerator, denominator] = props.localMode === 'inclusive' ? [rate, 10000n] : [10000n, rate];
    const local = !convertTax.value ? cents : Number((BigInt(cents) * numerator + denominator / 2n) / denominator);
    if (local > 999999999999) return tr('Price out of limit');
    return (row.has_options ? tr('da', 'starting from') + ' ' : '') + money.value.format(local / 100);
}
const images = ref(true);
const colors = ref(false);
const { languageNames, codes } = useRegistry();
const translationLocale = ref('');
const restoreTexts = ref(false);
const translations = ref(false);
const stock = ref(false);
const prices = ref(false);
const restore = ref(false);
const selected = ref<number[]>([]);
const busy = ref(false);
const batch = ref<CatalogBatch | null>(null);
// Updating the progress dialog should not render the product list for each request.
const batchFinished = computed(() => batch.value?.current === null);
const showProgress = ref(false);
const isEligible = (row: Row) => (action.value === 'import' ? !row.local_id : !!row.local_id);
const eligible = computed(() => props.items.filter(isEligible));
const disabled = computed(
    () =>
        busy.value ||
        !selected.value.length ||
        ((action.value === 'import' || prices.value) && !validPercent.value) ||
        (action.value === 'sync' &&
            !images.value &&
            !colors.value &&
            !translations.value &&
            !stock.value &&
            !prices.value),
);
function visit(after = 0, status = props.importStatus, apply = false) {
    if (busy.value) return;
    const syncDraft = apply || status !== props.importStatus;
    router.get(
        path,
        {
            ...(guide.value ? { guide: 'product' } : {}),
            q: apply ? query.value.trim() : props.search,
            brand: apply ? brand.value : props.brand,
            status,
            per_page: size.value,
            after,
        },
        {
            only: listProps,
            preserveState: true,
            preserveScroll: true,
            onStart: () => (busy.value = true),
            onSuccess: () => resultsChanged(syncDraft),
            onFinish: () => (busy.value = false),
        },
    );
}
function resultsChanged(syncDraft = true) {
    if (syncDraft) {
        query.value = props.search;
        brand.value = props.brand;
    }
    size.value = props.perPage;
    selected.value = [];
    batch.value = null;
    restore.value = false;
    restoreTexts.value = false;
}
async function postProduct(data: Record<string, unknown>) {
    const send = () =>
        jsonRequest<{
            created: boolean;
            translation_conflicts?: string[];
            missing_colors: string[] | null;
        }>(path, 'post', data);
    try {
        return await send();
    } catch (error) {
        // A previous page may still be using the administrator's rate limit.
        if (!(error instanceof Error) || error.cause !== 429) throw error;
        await new Promise((resolve) => setTimeout(resolve, 1000));
        return send();
    }
}
async function submit() {
    if (disabled.value) return;
    const sync = action.value === 'sync';
    const replaceTexts = sync && translations.value && !!translationLocale.value && restoreTexts.value;
    if (
        replaceTexts &&
        !window.confirm(
            tr('Sostituire anche le traduzioni locali selezionate?', 'Replace selected local translations too?'),
        )
    )
        return;
    const replace = sync && images.value && restore.value;
    if (
        sync &&
        !window.confirm(
            replace
                ? tr('Also replace custom images of all selected products?')
                : tr('Update selected fields on related products?'),
        )
    )
        return;
    const list = eligible.value.filter((row) => selected.value.includes(row.id));
    if (!list.length) return;
    busy.value = true;
    batch.value = { sync, total: list.length, current: list[0], completed: 0, skipped: 0, failures: [], warnings: [] };
    showProgress.value = true;
    for (const row of list) {
        batch.value.current = row;
        try {
            const result = await postProduct({
                id: row.id,
                action: action.value,
                markup: !sync || prices.value ? markup.value : 0,
                stock: stock.value,
                images: images.value,
                colors: sync && colors.value,
                translations: sync && translations.value,
                translation_locale: translationLocale.value,
                restore_translations: replaceTexts,
                prices: prices.value,
                restore: replace,
            });
            if (sync || result.created) batch.value.completed++;
            else batch.value.skipped++;
            if (result.translation_conflicts?.length)
                batch.value.warnings.push(
                    row.model +
                        ' · ' +
                        tr('Traduzioni locali conservate', 'Local translations kept') +
                        ': ' +
                        result.translation_conflicts.join(', '),
                );
            if (result.missing_colors?.length) {
                batch.value.warnings.push(row.model + ' · Colori senza campione: ' + result.missing_colors.join(', '));
            }
        } catch (e) {
            batch.value.failures.push(
                row.model + ' · ' + (e instanceof Error ? e.message : tr('Unsuccessful operation')),
            );
        }
    }
    selected.value = [];
    restore.value = false;
    restoreTexts.value = false;
    batch.value.current = null;
    router.reload({ only: ['items', 'more'], onFinish: () => (busy.value = false) });
}
</script>

<template>
    <Head :title="tr('Central catalogue')" />
    <PageHeader
        :title="tr('Central catalogue')"
        :description="
            tr('Products shared by the network: choose which to import into the store and keep them updated.')
        "
    />
    <CentralImportProgress v-if="batch && showProgress" :batch="batch" @close="showProgress = false" />
    <div class="w-full min-w-0">
        <Card :title="tr('Products of the central catalogue')" icon="cart">
            <nav
                :aria-label="tr('Operation on catalog')"
                class="grid grid-cols-2 border-b border-zinc-200 sm:flex sm:gap-6"
            >
                <button
                    v-for="tab in tabs"
                    :key="tab.status"
                    type="button"
                    :aria-current="importStatus === tab.status ? 'page' : undefined"
                    :disabled="busy || importStatus === tab.status"
                    class="-mb-px border-b-2 px-1 pb-3 text-sm font-semibold enabled:cursor-pointer"
                    :class="
                        importStatus === tab.status
                            ? 'border-mare-700 text-mare-800'
                            : 'border-transparent text-zinc-500 enabled:hover:border-zinc-300 enabled:hover:text-zinc-900'
                    "
                    @click="visit(0, tab.status)"
                >
                    {{ tab.label }}
                </button>
            </nav>
            <form
                method="get"
                role="search"
                :action="path"
                :aria-busy="busy"
                class="grid gap-3 sm:grid-cols-2 sm:items-end lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto_auto]"
                @submit.prevent="visit(0, importStatus, true)"
            >
                <input type="hidden" name="status" :value="importStatus" />
                <input v-if="guide" type="hidden" name="guide" value="product" />
                <label class="grid min-w-0 gap-1 text-sm font-medium"
                    >{{ tr('Brand') }}
                    <select
                        v-model="brand"
                        name="brand"
                        class="h-10 w-full rounded-lg border border-zinc-300 bg-white px-3 font-normal"
                        :disabled="busy"
                    >
                        <option :value="0">{{ tr('All brands') }}</option>
                        <option :value="-1">{{ tr('Without trademark') }}</option>
                        <option v-for="option in brands" :key="option.id" :value="option.id">{{ option.name }}</option>
                    </select></label
                >
                <label class="grid gap-1 text-sm font-medium"
                    >{{ tr('Name or model') }}
                    <input
                        v-model="query"
                        name="q"
                        type="search"
                        :aria-label="tr('Search by name or model')"
                        :placeholder="tr('Search by name or model')"
                        maxlength="120"
                        class="h-10 min-w-0 rounded-lg font-normal border border-zinc-300 px-3 py-2 text-sm"
                        :disabled="busy"
                    />
                </label>
                <label class="grid gap-1 text-sm font-medium"
                    >{{ tr('Products per page') }}
                    <select
                        v-model="size"
                        name="per_page"
                        class="h-10 rounded-lg border border-zinc-300 bg-white px-3 font-normal"
                        :disabled="busy"
                        @change="visit()"
                    >
                        <option v-for="n in pageSizes" :key="n" :value="n">{{ n }}</option>
                    </select>
                </label>
                <FilterActions :processing="busy">
                    <Link
                        :href="resetHref"
                        :only="listProps"
                        preserve-state
                        preserve-scroll
                        class="text-sm font-semibold text-mare-800 hover:underline"
                        @before="() => !busy"
                        @start="busy = true"
                        @success="resultsChanged()"
                        @finish="busy = false"
                        >{{ tr('Reset') }}</Link
                    >
                </FilterActions>
            </form>
            <fieldset :disabled="busy" class="grid min-w-0 gap-3 border-t border-zinc-100 pt-4 text-sm">
                <p v-if="action === 'import'" class="text-zinc-600">
                    {{
                        tr(
                            'To import a product you need an active tax class with the same name and the same rate as the central. The store imports the missing color brands and samples and saves the products in draft with active variants and shared images.',
                        )
                    }}
                </p>
                <div v-else class="grid gap-2">
                    <label
                        ><input v-model="images" type="checkbox" />
                        {{ tr('Update your images while keeping those customized') }}</label
                    >
                    <label v-if="images" class="pl-5 text-amber-900"
                        ><input v-model="restore" type="checkbox" />
                        {{ tr('Restore custom photos, including gallery and variants') }}</label
                    >
                    <label
                        ><input v-model="colors" type="checkbox" />
                        {{ tr('Update colors and chromatic samples while maintaining local customizations') }}</label
                    >
                    <label><input v-model="stock" type="checkbox" /> {{ tr('Replace managed stocks') }}</label>
                    <label
                        ><input v-model="translations" type="checkbox" />
                        {{
                            tr(
                                'Aggiorna le traduzioni aggiuntive dei prodotti conservando le modifiche locali',
                                'Update additional product translations and keep local edits',
                            )
                        }}</label
                    >
                    <div v-if="translations" class="grid gap-2">
                        <select v-model="translationLocale" class="rounded border p-2" @change="restoreTexts = false">
                            <option value="">{{ tr('Tutte le traduzioni', 'All translations') }}</option>
                            <option v-for="code in codes.filter((c) => c !== 'it')" :key="code" :value="code">
                                {{ languageNames[code] }}
                            </option></select
                        ><label v-if="translationLocale"
                            ><input type="checkbox" v-model="restoreTexts" />
                            {{ tr('Ripristina dal centrale', 'Restore from central catalog') }}</label
                        >
                    </div>
                    <label><input v-model="prices" type="checkbox" /> {{ tr('Replace sales prices') }}</label>
                </div>
                <form class="grid gap-3" @submit.prevent="submit">
                    <div v-if="action === 'import' || prices" class="flex flex-wrap items-center gap-2">
                        <label for="price-adjustment" class="font-medium">{{ tr('On the central price') }}</label>
                        <select
                            id="price-adjustment"
                            v-model="adjustment"
                            class="h-10 rounded-lg border border-zinc-300 bg-white px-3"
                        >
                            <option value="markup">{{ tr('Markup') }}</option>
                            <option value="discount">{{ tr('Discount') }}</option>
                        </select>
                        <label class="flex items-center gap-2">
                            <input
                                v-model.number="percent"
                                :aria-label="tr('Percent')"
                                type="number"
                                min="0"
                                :max="limit"
                                step="1"
                                required
                                class="h-10 w-24 rounded-lg border border-zinc-300 p-2"
                            />
                            %
                        </label>
                        <span v-if="!validPercent" role="alert" class="text-red-700"
                            >{{ tr('Enter a whole from 0 to') }} {{ limit }}.</span
                        >
                        <span v-else-if="currency !== localCurrency" class="text-amber-900">
                            {{ tr('Different values (') }}{{ currency }} e {{ localCurrency
                            }}{{ tr('Import and update prices not available.') }}
                        </span>
                        <span v-else-if="markup === -100" class="text-amber-900">{{
                            tr('All prices will be reset.')
                        }}</span>
                        <span v-else-if="convertTax" class="text-zinc-600">
                            {{ tr('Automatic conversion from VAT') }}
                            {{ centralMode === 'inclusive' ? 'inclusa' : 'esclusa' }} {{ tr('VAT') }}
                            {{ localMode === 'inclusive' ? 'inclusa' : 'esclusa' }}
                            {{ tr('after any recurrence or discounts.') }}
                        </span>
                        <span v-else-if="!markup" class="text-zinc-500">{{
                            tr('Prices unchanged compared to the central')
                        }}</span>
                    </div>
                    <div class="flex flex-wrap items-center justify-between gap-3 rounded-lg bg-zinc-50 p-3">
                        <label
                            ><input
                                type="checkbox"
                                class="size-4 align-middle accent-mare-700"
                                :checked="!!eligible.length && selected.length === eligible.length"
                                :disabled="!eligible.length"
                                @change="
                                    selected = selected.length === eligible.length ? [] : eligible.map((row) => row.id)
                                "
                            />
                            {{ tr('Select all on page (') }}{{ eligible.length }})</label
                        >
                        <Button type="submit" :disabled="disabled"
                            >{{ action === 'import' ? tr('Import in draft') : tr('Synchronized') }} ({{
                                selected.length
                            }})</Button
                        >
                    </div>
                    <div
                        v-if="batch && batchFinished"
                        class="flex flex-wrap items-center justify-between gap-2 rounded-lg px-3 py-1"
                        :class="
                            batch.failures.length || batch.warnings.length
                                ? 'bg-amber-50 text-amber-900'
                                : 'bg-mare-500/10 text-mare-800'
                        "
                    >
                        <span
                            >{{ batch.sync ? tr('Synchronized [2]') : tr('Imported in draft') }} {{ batch.completed }}
                            {{ tr('of') }} {{ batch.total
                            }}<span v-if="batch.warnings.length">
                                {{ tr('· Advisers') }} {{ batch.warnings.length }}</span
                            ><span v-if="batch.failures.length">
                                {{ tr('· Errors') }} {{ batch.failures.length }}</span
                            ></span
                        >
                        <Button variant="text" size="sm" @click="showProgress = true">{{ tr('See summary') }}</Button>
                    </div>
                    <p v-if="!items.length && after">
                        {{ tr('No other product on this page. Go back to the first page to see previous results.') }}
                    </p>
                    <p v-else-if="!items.length">
                        {{ action === 'import' ? tr('No product to import.') : tr('No product to synchronize.') }}
                    </p>
                    <div v-else class="divide-y divide-zinc-100">
                        <div
                            class="hidden grid-cols-[1rem_4rem_minmax(0,2fr)_minmax(0,1fr)_6rem_7rem_8rem] gap-3 bg-zinc-50 px-3 py-2 text-xs font-medium text-zinc-600 lg:grid"
                        >
                            <span><span class="sr-only">{{ tr('Selection') }}</span></span
                            ><span class="text-center">{{ tr('Image') }}</span><span>{{ tr('Product and model') }}</span
                            ><span>{{ tr('Brand and category') }}</span
                            ><span class="text-right">{{ tr('Active variants') }}</span
                            ><span class="text-right">{{ tr('Central price') }}</span
                            ><span class="text-right">{{ tr('In the store') }}</span>
                        </div>
                        <div
                            v-for="row in items"
                            :key="row.id"
                            class="grid grid-cols-2 items-center gap-2 rounded-md px-3 py-3 hover:bg-zinc-50 lg:grid-cols-[1rem_4rem_minmax(0,2fr)_minmax(0,1fr)_6rem_7rem_8rem] lg:gap-3"
                            :class="{ 'bg-mare-50': selected.includes(row.id) }"
                        >
                            <div
                                class="col-span-2 grid grid-cols-[1rem_4rem_minmax(0,1fr)] items-center gap-3 lg:contents"
                            >
                                <input
                                    :id="`central-product-${row.id}`"
                                    v-model="selected"
                                    type="checkbox"
                                    class="size-4 enabled:cursor-pointer accent-mare-700"
                                    :disabled="!isEligible(row)"
                                    :value="row.id"
                                />
                                <div class="grid place-items-center">
                                    <ProductThumbnail :src="row.thumbnail" :name="row.name" />
                                </div>
                                <label
                                    :for="`central-product-${row.id}`"
                                    class="min-w-0 break-words"
                                    :class="{ 'cursor-pointer': isEligible(row) }"
                                >
                                    <strong class="block font-semibold text-zinc-900">{{ row.name }}</strong
                                    ><span class="text-xs text-zinc-500">{{ row.model }}</span></label
                                >
                            </div>
                            <div class="col-span-2 min-w-0 break-words lg:col-span-1">
                                <span class="block font-medium">{{ row.brand || tr('Senza marchio', 'No brand') }}</span
                                ><span class="text-xs text-zinc-500">{{
                                    row.category || tr('Senza categoria', 'No category')
                                }}</span>
                            </div>
                            <span class="tabular-nums lg:text-right"
                                ><span class="lg:hidden">{{ tr('Active variants ·') }} </span>{{ row.variants }}</span
                            >
                            <span class="text-right font-medium tabular-nums"
                                ><span class="text-xs font-normal lg:hidden">{{ tr('Central ·') }} </span
                                >{{ row.has_options ? tr('From ') : '' }}{{ money.format(row.price_cents / 100) }}
                                <span
                                    v-if="
                                        (action === 'import' || prices) &&
                                        validPercent &&
                                        (markup || convertTax) &&
                                        currency === localCurrency &&
                                        isEligible(row)
                                    "
                                    class="block text-xs text-mare-800"
                                    >{{ tr('Shop VAT') }} {{ localMode === 'inclusive' ? 'inclusa' : 'esclusa' }} ·
                                    {{ localPrice(row) }}</span
                                ></span
                            >
                            <div class="col-span-2 lg:col-span-1 lg:text-right">
                                <Link
                                    v-if="row.local_id && !busy"
                                    :href="'/admin/catalog/products/' + row.local_id"
                                    class="font-medium text-mare-800 underline"
                                    >{{ tr('Open the room') }}</Link
                                >
                                <span
                                    v-else
                                    class="inline-block rounded-full bg-zinc-100 px-2 py-1 text-xs text-zinc-600"
                                    >{{ row.local_id ? tr('Connected') : tr('To import') }}</span
                                >
                            </div>
                        </div>
                    </div>
                </form>
                <div class="flex justify-between">
                    <Button v-if="after" variant="secondary" @click="visit()">{{ tr('Page 1') }}</Button>
                    <Button
                        v-if="more"
                        class="ml-auto"
                        variant="secondary"
                        @click="visit(items[items.length - 1].id)"
                        >{{ tr('Next') }}</Button
                    >
                </div>
            </fieldset>
        </Card>
    </div>
</template>
