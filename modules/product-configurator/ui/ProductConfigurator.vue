<script setup lang="ts">
import { usePage } from '@inertiajs/vue3';
import { translator } from '@/composables/translator';
import quoteMessages from '../../../resources/translations/ui/quote.json';
import messages from '../../../resources/translations/ui/configurator.json';
import { useConfiguratorSteps } from './useConfiguratorSteps';
import { useImagePreview } from '@/components/useImagePreview';
import { useVersion } from './version';
import ConfiguredCartButton from './ConfiguredCartButton.vue';
import { positionImage } from './positionImages';
import QuantityInput from './QuantityInput.vue';
import QuantityTable from './QuantityTable.vue';
import { classicSelections, transferPrint, type AssistedReview, type ClassicQuote } from '@/types/quoteTransfer';
import { computed, onMounted, onBeforeUnmount, shallowRef, ref, useId, watch } from 'vue';
import type { ConfiguratorData, ProductQuote, QuoteAxis, QuoteOption, QuotePrices, QuoteVariant } from './productQuote';
import { averageGross } from '@/types/cart';
import PriceAmount from '@/components/PriceAmount.vue';
import { useStoreMoney } from '@/composables/storeMoney';
import ColorSwatch from '@/components/catalog/ColorSwatch.vue';
import FormFile from '@/components/FormFile.vue';
import Button from '@/components/Button.vue';
import Icon from '@/components/Icon.vue';
import CatalogImage from '@/components/catalog/CatalogImage.vue';
import type { PhotoPresentation } from '@/components/catalog/photos';
import { compareValues } from '@/components/catalog/sizes';

const version = useVersion();

const props = defineProps<{
    sharedHeading?: boolean;
    connectQuote?: (api: ClassicQuote | null) => void;
    draft?: object;
    addToDraft?: (quote: ProductQuote, attachments: Record<string, File>) => void;
    saving?: boolean;
    productId: number;
    endpoint: string;
    csrfToken: string;
    country: string;
    currency: string;
    locale: import('@/composables/storeLanguage').StoreLocale;
    axes: QuoteAxis[];
    variants: QuoteVariant[];
    firstQuantity: number;
    packs: number;
    catalog: ConfiguratorData;
    selectedValues?: number[];
    cartQuantity?: number;
    productName: string;
    productCode: string;
    productImage?: string;
    productPhoto?: PhotoPresentation;
}>();
const emit = defineEmits<{ change: [quote: ProductQuote | null] }>();
const uid = useId();
const page = usePage();
const t = translator(
    () => props.locale,
    { ...messages, ...quoteMessages },
    () => page.props.phrases?.configurator,
    () => page.props.languageFallback,
).text;
const { priceParts } = useStoreMoney();
function optionPrice(net: number | string, gross: number | string) {
    return priceParts(net, gross)
        .map(({ amount, tax }, index) => (index ? ' (' + amount + ' ' + tax + ')' : amount + ' ' + tax))
        .join('');
}
const { initialMode, initialStep, mode, step, steps, stepIndex, stepNames, choose, goToStep, back, advance } =
    useConfiguratorSteps(
        () => props.catalog.minimum,
        () => ready.value,
    );
const quantities = ref<Record<number, number | string>>({});
const selections = ref<Record<number, { id: number; a3: boolean }>>({});
const chosenGroup = ref<number>();
const result = ref<QuotePrices>();
const failure = ref('');
const busy = ref(false);
const retry = ref(0);
const colorAxis = computed(() => props.axes.find((axis) => axis.kind === 'color'));
const colorOnly = computed(() => props.axes.length === 1 && !!colorAxis.value);
const groupAxis = computed(() => (props.axes.length > 1 ? (colorAxis.value ?? props.axes[0]) : undefined));
const groups = computed(() => {
    const axis = groupAxis.value;
    if (!axis) return [];
    const ids = new Set(props.variants.map((v) => v.value_ids[axis.position - 1]));
    return (axis.values ?? []).filter((v) => ids.has(v.id));
});
const desktop = window.matchMedia('(min-width: 64rem)');
const isDesktop = ref(desktop.matches);
function updateViewport() {
    isDesktop.value = desktop.matches;
}
desktop.addEventListener('change', updateViewport);
onBeforeUnmount(() => desktop.removeEventListener('change', updateViewport));

const tableAxis = computed(() => {
    if (!isDesktop.value || props.catalog.quantity_layout !== 'table' || props.axes.length !== 2) return;
    if (groupAxis.value?.kind !== 'color' || !groups.value.length) return;
    return props.axes.find((axis) => axis.kind !== 'color' && axis.values?.length);
});
const quantityHeading = computed(() => {
    if (colorOnly.value) return t('Enter quantities by colour.');
    if (tableAxis.value) return t('Enter quantities by colour and size.');
    if (groupAxis.value) {
        return t('Pick a colour and enter quantities next to the sizes you want.');
    }
    return t('Enter quantities by variant.');
});
const { position, show, hide } = useImagePreview(192);
const previewId = ref<number>();
const previewGroup = computed(() => colorAxis.value?.values?.find((color) => color.id === previewId.value));
const previewUrl = computed(() => previewGroup.value && colorAxis.value?.colorPhotos?.[previewGroup.value.id]);

function previewColor(event: PointerEvent | FocusEvent, id: number) {
    if (event instanceof PointerEvent && event.pointerType === 'touch') return;
    if (event.type === 'focus' && !(event.currentTarget as HTMLElement).matches(':focus-visible')) return;
    previewId.value = id;
    if (colorAxis.value?.colorPhotos?.[id]) show(event);
}

watch([step, tableAxis], hide);
const currentGroup = computed(() => groups.value.find((g) => g.id === chosenGroup.value) ?? groups.value[0]);
const labels = computed(() =>
    props.axes.map((a) => ({
        position: a.position,
        group: a.id === groupAxis.value?.id,
        values: new Map((a.values ?? []).map((v) => [v.id, v])),
    })),
);
function labelFor(v: QuoteVariant, all = false) {
    return (
        labels.value
            .filter((a) => all || !a.group)
            .map((a) => a.values.get(v.value_ids[a.position - 1] ?? 0)?.name)
            .filter(Boolean)
            .join(' / ') || v.sku
    );
}
const visible = computed(() =>
    props.variants
        .filter((v) => !groupAxis.value || v.value_ids[groupAxis.value.position - 1] === currentGroup.value?.id)
        .sort((a, b) => {
            for (const axis of labels.value) {
                const left = axis.values.get(a.value_ids[axis.position - 1] ?? 0),
                    right = axis.values.get(b.value_ids[axis.position - 1] ?? 0);
                const delta = compareValues(left, right, props.locale);
                if (delta) return delta;
            }
            return a.sku.localeCompare(b.sku);
        }),
);
const lines = computed(() =>
    props.variants
        .filter(
            (v) =>
                quantities.value[v.id] !== undefined && quantities.value[v.id] !== '' && quantities.value[v.id] !== 0,
        )
        .map((v) => ({ variant_id: v.id, quantity: Number(quantities.value[v.id]) })),
);
const pieces = computed(() => lines.value.reduce((sum, l) => sum + l.quantity, 0));
const quantityError = computed(() => {
    const { firstQuantity, packs } = props;
    const message = t('Check minimums, pack multiples and total quantity');
    if (pieces.value > 999999) return message + t(' - reduce the total quantity.');
    if (packs === 1)
        return (
            message +
            t(
                ` - inserire un numero intero di almeno ${firstQuantity}.`,
                ` - enter a whole number of at least ${firstQuantity}.`,
            )
        );
    if (firstQuantity === packs)
        return message + t(` - inserire ${packs} o multipli.`, ` - enter ${packs} or a multiple of ${packs}.`);
    return (
        message +
        t(
            ` - inserire almeno ${firstQuantity} pezzi in multipli di ${packs}.`,
            ` - enter at least ${firstQuantity} pieces in multiples of ${packs}.`,
        )
    );
});
const invalid = computed(
    () =>
        lines.value.some(
            (l) =>
                !Number.isSafeInteger(l.quantity) || l.quantity < props.firstQuantity || l.quantity % props.packs !== 0,
        ) || pieces.value > 999999,
);
const selectedRows = computed(() => props.variants.filter((v) => Number(quantities.value[v.id]) > 0));
watch(
    () => [props.endpoint, props.selectedValues, groupAxis.value] as const,
    ([, values, axis]) => {
        if (axis && values?.[axis.position - 1]) chosenGroup.value = values[axis.position - 1];
    },
    { immediate: true },
);
watch(
    () => props.endpoint,
    () => {
        files.value = {};
        quantities.value = {};
        selections.value = {};
        mode.value = initialMode();
        step.value = initialStep();
        chosenGroup.value = undefined;
    },
);
const payload = computed(() => JSON.stringify({ country: props.country, lines: lines.value, draft: props.draft }));
watch(
    [payload, () => props.endpoint, () => props.cartQuantity, retry],
    ([body], _, onCleanup) => {
        result.value = undefined;
        failure.value = '';
        busy.value = false;
        if (!lines.value.length || invalid.value) return;
        const controller = new AbortController();
        busy.value = true;
        const timer = setTimeout(async () => {
            try {
                const res = await fetch(props.endpoint, {
                    method: 'POST',
                    signal: controller.signal,
                    headers: {
                        ...version.headers,
                        Accept: 'application/json',
                        'Content-Type': 'application/json',
                        'X-CSRF-TOKEN': props.csrfToken,
                    },
                    body,
                });
                if (res.status === 409) version.expired();
                if (!res.ok) {
                    const data = res.status === 422 ? await res.json() : null;
                    throw new Error(data?.errors?.lines?.[0] ?? t('Unable to update the quote.'));
                }
                const data: QuotePrices = await res.json();
                if (!controller.signal.aborted) result.value = data;
            } catch (error) {
                if (!controller.signal.aborted)
                    failure.value = error instanceof Error ? error.message : t('Network error.');
            } finally {
                if (!controller.signal.aborted) busy.value = false;
            }
        }, 180);
        onCleanup(() => {
            clearTimeout(timer);
            controller.abort();
        });
    },
    { flush: 'sync' },
);
function setPrint(position: number, id: number) {
    if (id) selections.value[position] = { id, a3: false };
    else delete selections.value[position];
}
function availableOption(choice: { id: number; a3: boolean }) {
    const option = result.value?.options.find((o) => o.combination_id === choice.id);
    return choice.a3 && option?.a3_gross === null ? undefined : option;
}
function clearUnavailablePrints() {
    for (const [position, choice] of Object.entries(selections.value)) {
        if (!availableOption(choice)) delete selections.value[Number(position)];
    }
}
const selectedPrints = computed(() =>
    mode.value === 'print'
        ? Object.values(selections.value).map((choice) => {
              const option = availableOption(choice);
              if (!option) return null;
              return {
                  option,
                  format: option.a3_gross === null ? null : choice.a3 ? ('A3' as const) : ('A4' as const),
                  net: BigInt(choice.a3 ? option.a3_net! : option.net),
                  amount: BigInt(choice.a3 ? option.a3_gross! : option.gross),
              };
          })
        : [],
);
const positions = computed(() => {
    const grouped = new Map<number, { id: number; name: string; options: QuoteOption[] }>();
    for (const option of result.value?.options ?? []) {
        let group = grouped.get(option.position_id);
        if (!group) {
            group = { id: option.position_id, name: option.position, options: [] };
            grouped.set(group.id, group);
        }
        group.options.push(option);
    }
    return Array.from(grouped.values(), (position) => ({
        ...position,
        selected: selectedPrints.value.find((print) => print?.option.position_id === position.id),
    }));
});
const files = ref<Record<number, File | undefined>>({});
const uploadPositions = computed(() =>
    selectedPrints.value.flatMap((p) => (p?.option.allows_upload ? [p.option] : [])),
);
const attachments = computed(
    () =>
        Object.fromEntries(
            uploadPositions.value.flatMap((p) =>
                files.value[p.combination_id] ? [[p.combination_id, files.value[p.combination_id]!]] : [],
            ),
        ) as Record<string, File>,
);
const uploadError = computed(() =>
    Object.values(attachments.value).some((f) => f.size > 10 * 1024 * 1024) ||
    Object.values(attachments.value).reduce((n, f) => n + f.size, 0) > 25 * 1024 * 1024
        ? t('Reduce the file sizes.')
        : '',
);
const missingArtwork = computed(
    () =>
        !!uploadError.value ||
        (!!result.value?.artwork_required && uploadPositions.value.some((p) => !files.value[p.combination_id])),
);
const quote = computed<ProductQuote | null>(() => {
    const prices = result.value;
    if (
        !prices ||
        prices.quantity !== pieces.value ||
        (mode.value === 'print' && (!selectedPrints.value.length || selectedPrints.value.some((p) => !p)))
    )
        return null;
    const prints = selectedPrints.value.flatMap((p) => (p ? [p] : []));
    const extra = prints.reduce((s, p) => s + p.amount, 0n);
    return {
        lines: lines.value,
        prints: prints.map((p) => ({ combination_id: p.option.combination_id, format: p.format })),
        quantity: prices.quantity,
        currency: prices.currency,
        revision: prices.revision,
        goodsGross: prices.goods_gross,
        printGross: String(extra),
        totalNet: String(prints.reduce((s, p) => s + p.net, BigInt(prices.goods_net))),
        totalGross: String(BigInt(prices.goods_gross) + extra),
    };
});
watch(quote, (value) => emit('change', value), { immediate: true });
const avg = computed(() =>
    quote.value
        ? priceParts(
              averageGross(quote.value.totalNet, quote.value.quantity),
              averageGross(quote.value.totalGross, quote.value.quantity),
              quote.value.currency,
          )
        : null,
);
const printable = computed(
    () =>
        !!result.value &&
        result.value.quantity === pieces.value &&
        pieces.value >= (props.catalog.minimum ?? 1) &&
        positions.value.length > 0,
);
const ready = computed(() => {
    if (step.value === 'quantity') return mode.value === 'print' ? printable.value : quote.value !== null;
    return step.value === 'print' && quote.value !== null;
});
const groupPieces = (id: number) =>
    props.variants
        .filter((v) => groupAxis.value && v.value_ids[groupAxis.value.position - 1] === id)
        .reduce((sum, v) => sum + (Number(quantities.value[v.id]) || 0), 0);
const review = shallowRef<AssistedReview | null>(null);
const confirmedReview = computed(() => {
    const current = quote.value;
    const expected = review.value;
    if (
        !current ||
        !expected ||
        current.revision !== expected.revision ||
        current.currency !== expected.currency ||
        current.totalGross !== expected.gross ||
        current.prints.length !== expected.draft.prints.length
    )
        return null;
    return current;
});
const classic: ClassicQuote = {
    review(data) {
        review.value = data;
        if (data) {
            classic.apply(data.draft);
            retry.value++;
        }
    },
    read() {
        if (invalid.value || busy.value || failure.value || selectedPrints.value.some((p) => !p)) return null;
        const color = colorAxis.value;
        const first = selectedRows.value[0];
        return {
            amounts: Object.fromEntries(lines.value.map((l) => [l.variant_id, l.quantity])),
            color: color ? chosenGroup.value || first?.value_ids[color.position - 1] || 0 : 0,
            supply: mode.value === 'print' ? 'printed' : mode.value === 'neutral' ? 'plain' : '',
            prints: selectedPrints.value.flatMap((p) => (p ? [transferPrint(p.option, p.format === 'A3')] : [])),
            step: step.value,
        };
    },
    apply(draft) {
        const previous = step.value;
        mode.value =
            draft.supply === 'printed' && props.catalog.minimum !== null
                ? 'print'
                : draft.supply
                  ? 'neutral'
                  : initialMode();
        if (colorAxis.value) chosenGroup.value = draft.color || undefined;
        quantities.value = { ...draft.amounts };
        selections.value = classicSelections(draft.prints);
        const active = new Set(draft.prints.map((p) => p.id));
        for (const id of Object.keys(files.value)) {
            if (!active.has(Number(id))) delete files.value[Number(id)];
        }
        step.value = !mode.value
            ? initialStep()
            : mode.value === 'print' && draft.prints.length && pieces.value
              ? previous === 'review' && draft.step === 'review'
                  ? 'review'
                  : 'print'
              : 'quantity';
    },
};
onMounted(() => props.connectQuote?.(classic));
onBeforeUnmount(() => props.connectQuote?.(null));
function restart() {
    files.value = {};
    quantities.value = {};
    selections.value = {};
    mode.value = initialMode();
    void goToStep(initialStep());
}
</script>
<template>
    <Teleport v-if="review" :to="review.host">
        <div class="grid min-w-0 gap-3">
            <p v-if="busy" role="status">{{ t('Updating quote…') }}</p>
            <template v-else-if="confirmedReview">
                <h4 v-if="uploadPositions.length" class="font-semibold">{{ t('Attach artwork') }}</h4>
                <p v-if="uploadPositions.length" class="text-sm text-zinc-600">
                    {{ t('PDF, PNG or JPEG. Up to 10 MB per file and 25 MB in total.') }}
                </p>
                <FormFile
                    v-for="p in uploadPositions"
                    :key="p.combination_id"
                    v-model="files[p.combination_id]"
                    :label="p.position + ' · ' + p.technique"
                    :locale="locale"
                    :required="result?.artwork_required"
                    accept=".pdf,.png,.jpg,.jpeg"
                />
                <p v-if="uploadError" role="alert">{{ uploadError }}</p>
                <ConfiguredCartButton
                    :draft="draft"
                    :add-to-draft="addToDraft"
                    :saving="saving"
                    :endpoint="endpoint"
                    :csrf-token="csrfToken"
                    :product-id="productId"
                    :country="country"
                    v-if="confirmedReview"
                    :attachments="attachments"
                    :missing-artwork="missingArtwork"
                    :quote="confirmedReview"
                    @refresh="review.refresh"
                />
            </template>
            <div v-else role="alert" class="grid gap-2">
                <p>{{ failure || t('Unable to update the quote.') }}</p>
                <Button variant="secondary" @click="review.refresh">{{ t('Refresh quote') }}</Button>
            </div>
        </div>
    </Teleport>
    <section ref="configurator" class="grid min-w-0 scroll-mt-32 gap-6" :aria-labelledby="uid + '-title'">
        <header :class="{ 'sr-only': sharedHeading }" class="grid justify-items-center gap-2 text-center">
            <p class="text-xs font-semibold tracking-widest text-mare-600 uppercase">
                {{ t('Instant quote') }}
            </p>
            <h2
                :id="uid + '-title'"
                class="store-display text-2xl font-semibold tracking-tight text-zinc-950 sm:text-3xl"
            >
                {{ t('Build your quote') }}
            </h2>
        </header>

        <div class="grid min-w-0 gap-4 rounded-3xl border border-zinc-200 bg-zinc-50 p-3 sm:p-5">
            <div class="grid min-w-0 overflow-clip rounded-2xl border border-zinc-200 bg-white">
                <div
                    class="flex flex-wrap items-center justify-between gap-4 border-b border-zinc-200 bg-zinc-50/60 px-4 py-4 sm:px-6"
                >
                    <div class="flex min-w-0 items-center gap-3">
                        <span class="grid size-10 shrink-0 place-items-center rounded-xl bg-zinc-900 text-white">
                            <Icon name="list" />
                        </span>
                        <div class="min-w-0">
                            <h3 class="flex flex-wrap items-center gap-2 font-semibold text-zinc-950">
                                {{ t('Configure your quote') }}
                                <span
                                    v-if="step !== 'supply'"
                                    class="rounded-md bg-mare-600/10 px-2 py-0.5 text-[0.65rem] font-semibold tracking-wider text-mare-800 uppercase"
                                    >{{ mode === 'print' ? t('Personalised') : t('Plain') }}</span
                                >
                            </h3>
                            <p class="text-xs text-zinc-600">
                                {{ t('Price and total update as you enter quantities.') }}
                            </p>
                        </div>
                    </div>
                    <ol class="flex items-center gap-1 text-xs font-medium sm:gap-2" :aria-label="t('Steps')">
                        <li v-for="(s, i) in steps" :key="s" class="flex items-center gap-1 sm:gap-2">
                            <span v-if="i" aria-hidden="true" class="h-px w-4 bg-zinc-300 sm:w-6" />
                            <button
                                type="button"
                                class="flex items-center gap-1.5 rounded-full py-1 pr-2.5 pl-1 transition disabled:cursor-default"
                                :class="
                                    i === stepIndex
                                        ? 'bg-zinc-900 text-white'
                                        : i < stepIndex
                                          ? 'text-zinc-900 hover:bg-zinc-100'
                                          : 'text-zinc-400'
                                "
                                :disabled="i >= stepIndex"
                                :aria-current="i === stepIndex ? 'step' : undefined"
                                @click="goToStep(s)"
                            >
                                <span
                                    class="grid size-5 place-items-center rounded-full text-[0.65rem] font-semibold"
                                    :class="
                                        i === stepIndex
                                            ? 'bg-white text-zinc-900'
                                            : i < stepIndex
                                              ? 'bg-mare-600 text-white'
                                              : 'bg-zinc-200 text-zinc-500'
                                    "
                                >
                                    <Icon v-if="i < stepIndex" name="check" size="sm" />
                                    <template v-else>{{ i + 1 }}</template>
                                </span>
                                <span :class="{ 'max-sm:sr-only': i !== stepIndex }">{{ t(...stepNames[s]) }}</span>
                            </button>
                        </li>
                    </ol>
                </div>

                <fieldset
                    v-if="step === 'supply'"
                    ref="stepHeading"
                    tabindex="-1"
                    class="scroll-mt-32 grid gap-3 p-4 sm:p-6 sm:grid-cols-2"
                >
                    <legend class="sr-only">{{ t('Supply type') }}</legend>
                    <button
                        type="button"
                        @click="choose(kind)"
                        v-for="kind in ['neutral', 'print'] as const"
                        :key="kind"
                        :class="kind === 'neutral' ? 'bg-cielo-900' : 'bg-brand-800'"
                        class="group flex min-h-20 cursor-pointer items-center gap-4 rounded-2xl px-4 py-4 text-left text-white shadow-sm transition hover:brightness-110 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-zinc-900"
                    >
                        <span class="grid size-11 shrink-0 place-items-center rounded-xl bg-white/15">
                            <Icon :name="kind === 'neutral' ? 'box' : 'pencil'" />
                        </span>
                        <span class="grid min-w-0 flex-1 gap-0.5">
                            <strong class="text-base font-semibold tracking-wide uppercase">{{
                                kind === 'neutral' ? t('Plain supply') : t('Personalised supply')
                            }}</strong>
                            <span class="text-sm text-white/90">{{
                                kind === 'neutral' ? t('Items without customisation') : t('With your logo or artwork')
                            }}</span>
                        </span>
                        <span
                            class="grid size-8 shrink-0 place-items-center rounded-full bg-white/10 transition group-hover:bg-white/20"
                        >
                            <Icon
                                :name="mode === kind ? 'check' : 'chevron-down'"
                                :class="{ '-rotate-90': mode !== kind }"
                                size="md"
                            />
                        </span>
                    </button>
                </fieldset>
                <div v-else class="grid items-start gap-5 p-4 sm:p-6 lg:grid-cols-[minmax(0,1fr)_20rem]">
                    <div class="grid min-w-0 gap-5">
                        <template v-if="step === 'quantity'">
                            <div>
                                <h4
                                    ref="stepHeading"
                                    tabindex="-1"
                                    class="scroll-mt-32 text-sm font-semibold text-zinc-900"
                                >
                                    {{ quantityHeading }}
                                </h4>
                                <p v-if="tableAxis && catalog.stock_by_variant" class="mt-1 text-xs text-zinc-600">
                                    {{ t('Grey numbers show how many pieces are in stock.') }}
                                </p>
                                <p v-if="packs > 1 || firstQuantity > 1" class="mt-1 text-xs text-zinc-600">
                                    {{ t('Minimum per variant') }} {{ firstQuantity }} · {{ t('Packs of') }} {{ packs }}
                                </p>
                                <p
                                    v-if="mode === 'print' && (catalog.minimum ?? 0) > 1"
                                    class="mt-1 text-xs text-zinc-600"
                                >
                                    {{ t('Printing available from') }} {{ catalog.minimum }}
                                    {{ t('pieces in total.') }}
                                </p>
                            </div>
                            <QuantityTable
                                v-if="tableAxis && groupAxis"
                                v-model="quantities"
                                :colors="groups"
                                :color-axis="groupAxis"
                                :size-axis="tableAxis"
                                :variants="variants"
                                :stock="catalog.stock_by_variant"
                                :in-cart="catalog.in_cart_by_variant"
                                :first-quantity="firstQuantity"
                                :packs="packs"
                                :pieces="pieces"
                                :locale="locale"
                                @activate="chosenGroup = $event"
                                @preview="previewColor"
                                @hide="hide"
                            />
                            <template v-else>
                                <fieldset v-if="groupAxis && groups.length">
                                    <legend class="sr-only">{{ groupAxis.name }}</legend>
                                    <div class="flex flex-wrap gap-2">
                                        <button
                                            v-for="g in groups"
                                            :key="g.id"
                                            type="button"
                                            :title="groupAxis.colorPhotos?.[g.id] ? undefined : g.name"
                                            @pointerenter="previewColor($event, g.id)"
                                            @pointerleave="hide"
                                            @focus="previewColor($event, g.id)"
                                            @blur="hide"
                                            class="relative grid min-h-10 min-w-10 place-items-center rounded-lg border bg-white p-1 transition"
                                            :class="
                                                g.id === currentGroup?.id
                                                    ? 'border-mare-600 ring-2 ring-mare-600'
                                                    : 'border-zinc-200 hover:border-zinc-400'
                                            "
                                            :aria-pressed="g.id === currentGroup?.id"
                                            @click="chosenGroup = g.id"
                                        >
                                            <span
                                                v-if="g.swatch"
                                                class="block size-8 overflow-hidden rounded-md"
                                                aria-hidden="true"
                                            >
                                                <ColorSwatch
                                                    :swatch="g.swatch"
                                                    class="size-full! scale-150 rounded-none! ring-0!"
                                                />
                                            </span>
                                            <span v-if="g.swatch" class="sr-only">{{ g.name }}</span>
                                            <span v-else class="px-2 text-sm">{{ g.name }}</span>
                                            <span
                                                v-if="groupPieces(g.id)"
                                                class="absolute -top-2 -right-2 grid h-5 min-w-5 place-items-center rounded-full bg-emerald-600 px-1 text-[0.65rem] font-semibold text-white tabular-nums ring-2 ring-white"
                                                :aria-label="groupPieces(g.id) + ' ' + t('pieces')"
                                                >{{ groupPieces(g.id) }}</span
                                            >
                                        </button>
                                    </div>
                                </fieldset>
                                <div class="grid gap-3 rounded-xl border border-zinc-200 bg-zinc-50 p-3 sm:p-4">
                                    <p
                                        v-if="currentGroup"
                                        class="flex items-center gap-2 text-xs font-semibold tracking-wider text-zinc-900 uppercase"
                                    >
                                        <ColorSwatch
                                            v-if="currentGroup.swatch"
                                            :swatch="currentGroup.swatch"
                                            size="sm"
                                        />
                                        {{ currentGroup.name }}
                                    </p>
                                    <div
                                        class="grid gap-2.5"
                                        :class="
                                            colorOnly
                                                ? 'grid-cols-[repeat(auto-fit,minmax(min(100%,7.5rem),1fr))]'
                                                : 'grid-cols-[repeat(auto-fill,minmax(7.5rem,1fr))]'
                                        "
                                    >
                                        <label
                                            v-for="v in visible"
                                            :key="v.id"
                                            class="grid content-start gap-2 rounded-lg border bg-white p-2.5 text-center text-xs font-semibold text-zinc-900 transition"
                                            :class="
                                                Number(quantities[v.id]) > 0
                                                    ? 'border-emerald-500 bg-emerald-50'
                                                    : 'border-zinc-200'
                                            "
                                        >
                                            <span
                                                v-if="colorOnly"
                                                class="flex items-center justify-center gap-2 text-sm wrap-anywhere"
                                                :tabindex="colorAxis?.colorPhotos?.[v.value_ids[0]] ? 0 : undefined"
                                                @pointerenter="previewColor($event, v.value_ids[0])"
                                                @pointerleave="hide"
                                                @focus="previewColor($event, v.value_ids[0])"
                                                @blur="hide"
                                            >
                                                <ColorSwatch
                                                    :swatch="labels[0].values.get(v.value_ids[0])?.swatch"
                                                    class="size-6! rounded-md!"
                                                />
                                                {{ labelFor(v) }}
                                            </span>
                                            <span v-else>{{ labelFor(v) }}</span>
                                            <QuantityInput
                                                v-model="quantities[v.id]"
                                                :aria-label="t('Quantity') + ' ' + labelFor(v, true)"
                                                :stock="catalog.stock_by_variant?.[v.id]"
                                                :in-cart="catalog.in_cart_by_variant?.[v.id]"
                                                :available="v.available"
                                                :first-quantity="firstQuantity"
                                                :packs="packs"
                                                :locale="locale"
                                            />
                                        </label>
                                    </div>
                                </div>
                            </template>
                            <div
                                v-if="position && previewUrl && previewGroup"
                                role="tooltip"
                                :style="position"
                                class="pointer-events-none fixed z-[100] flex flex-col gap-1 rounded-xl border border-zinc-200 bg-white p-2 text-center shadow-xl"
                            >
                                <CatalogImage
                                    :url="previewUrl"
                                    slot-size="preview"
                                    alt=""
                                    class="min-h-0 w-full flex-1 object-contain"
                                />
                                <span class="text-sm font-medium wrap-anywhere text-zinc-900">{{
                                    previewGroup.name
                                }}</span>
                            </div>
                        </template>

                        <template v-else-if="step === 'print'">
                            <div>
                                <h4
                                    ref="stepHeading"
                                    tabindex="-1"
                                    class="scroll-mt-32 text-sm font-semibold text-zinc-900"
                                >
                                    {{ t('Choose where to print and which technique to use.') }}
                                </h4>
                                <p class="mt-1 text-xs text-zinc-600">
                                    {{ t('Prices for the whole order, setup included.') }}
                                </p>
                            </div>
                            <div v-if="positions.length" class="@container min-w-0">
                                <div class="grid grid-cols-1 gap-4 @2xl:grid-cols-2">
                                    <fieldset
                                        v-for="p in positions"
                                        :key="p.id"
                                        class="grid min-w-0 content-start gap-2 only:col-span-full rounded-xl border border-zinc-200 bg-zinc-50 p-3 sm:p-4"
                                    >
                                        <legend
                                            class="float-left mb-1 wrap-anywhere text-xs font-semibold tracking-wider text-zinc-900 uppercase"
                                        >
                                            {{ p.name }}
                                        </legend>
                                        <div class="clear-both flex min-w-0 items-center gap-3">
                                            <img
                                                v-if="positionImage(p.options[0]?.position_image)"
                                                loading="lazy"
                                                decoding="async"
                                                :src="positionImage(p.options[0]?.position_image)"
                                                alt=""
                                                class="size-16 shrink-0 rounded bg-white object-contain"
                                            />
                                            <div
                                                class="relative min-w-0 flex-1 rounded-lg border border-zinc-300 bg-white shadow-sm focus-within:ring-2 focus-within:ring-mare-600"
                                            >
                                                <div
                                                    aria-hidden="true"
                                                    class="flex min-h-10 items-center gap-2 px-3 py-2 text-sm text-zinc-900"
                                                >
                                                    <div class="min-w-0 flex-1 wrap-anywhere">
                                                        <template v-if="p.selected">
                                                            <span>{{ p.selected.option.technique }}</span>
                                                            <strong class="mt-1 block tabular-nums text-mare-800">
                                                                <PriceAmount
                                                                    :parts="
                                                                        priceParts(p.selected.net, p.selected.amount)
                                                                    "
                                                                />
                                                            </strong>
                                                        </template>
                                                        <template v-else>{{ t('No print') }}</template>
                                                    </div>
                                                    <Icon name="chevron-down" size="md" />
                                                </div>
                                                <select
                                                    class="absolute inset-0 size-full min-w-0 cursor-pointer opacity-0"
                                                    :aria-label="t('Print technique') + ' · ' + p.name"
                                                    :value="selections[p.id]?.id ?? 0"
                                                    @change="
                                                        setPrint(
                                                            p.id,
                                                            Number(($event.target as HTMLSelectElement).value),
                                                        )
                                                    "
                                                >
                                                    <option :value="0">{{ t('No print') }}</option>
                                                    <option
                                                        v-for="o in p.options"
                                                        :key="o.combination_id"
                                                        :value="o.combination_id"
                                                    >
                                                        {{ o.technique }} · {{ optionPrice(o.net, o.gross) }}
                                                    </option>
                                                </select>
                                            </div>
                                        </div>
                                        <div
                                            v-if="p.selected?.format"
                                            class="flex flex-wrap items-center gap-2 text-sm"
                                        >
                                            <span class="text-zinc-600">{{ t('Format') }}</span>
                                            <label
                                                v-for="a3 in [false, true]"
                                                :key="String(a3)"
                                                class="cursor-pointer rounded-full border border-zinc-200 bg-white px-3 py-1 has-checked:border-mare-600 has-checked:bg-mare-600 has-checked:text-white"
                                            >
                                                <input
                                                    v-model="selections[p.id]!.a3"
                                                    type="radio"
                                                    class="sr-only"
                                                    :name="uid + '-format-' + p.id"
                                                    :value="a3"
                                                />
                                                {{ a3 ? 'A3' : 'A4' }} ·
                                                <PriceAmount
                                                    :parts="
                                                        priceParts(
                                                            a3 ? p.selected.option.a3_net! : p.selected.option.net,
                                                            a3 ? p.selected.option.a3_gross! : p.selected.option.gross,
                                                        )
                                                    "
                                                />
                                            </label>
                                        </div>
                                    </fieldset>
                                </div>
                            </div>
                            <p v-if="result && !positions.length" class="text-sm text-zinc-600">
                                {{ t('No print options for this quantity.') }}
                            </p>
                            <Button
                                v-if="result && selectedPrints.some((p) => !p)"
                                variant="secondary"
                                class="justify-self-start"
                                @click="clearUnavailablePrints"
                                >{{ t('Clear unavailable print selections') }}</Button
                            >
                        </template>

                        <template v-else>
                            <h4
                                ref="stepHeading"
                                tabindex="-1"
                                class="scroll-mt-32 text-sm font-semibold text-zinc-900"
                            >
                                {{ uploadPositions.length ? t('Attach artwork') : t('Confirm your quote') }}
                            </h4>
                            <p v-if="uploadPositions.length" class="text-sm text-zinc-600">
                                {{ t('PDF, PNG or JPEG. Up to 10 MB per file and 25 MB in total.') }}
                            </p>
                            <FormFile
                                v-for="p in uploadPositions"
                                :key="p.combination_id"
                                v-model="files[p.combination_id]"
                                :label="p.position + ' · ' + p.technique"
                                :locale="locale"
                                :required="result?.artwork_required"
                                accept=".pdf,.png,.jpg,.jpeg"
                            />
                            <p v-if="uploadError" role="alert">{{ uploadError }}</p>
                            <ConfiguredCartButton
                                :draft="draft"
                                :add-to-draft="addToDraft"
                                :saving="saving"
                                :endpoint="endpoint"
                                :csrf-token="csrfToken"
                                :product-id="productId"
                                :country="country"
                                v-if="quote"
                                :attachments="attachments"
                                :missing-artwork="missingArtwork"
                                :quote="quote"
                                @refresh="retry++"
                            />
                        </template>
                    </div>

                    <aside
                        :id="uid + '-summary'"
                        class="grid min-w-0 scroll-mt-32 grid-cols-1 gap-4 rounded-2xl border border-zinc-200 bg-white p-4 shadow-sm lg:sticky lg:top-32"
                        aria-live="polite"
                    >
                        <div class="flex items-center gap-3 border-b border-zinc-100 pb-4">
                            <CatalogImage
                                v-if="productImage"
                                :url="productImage"
                                :photo="productPhoto"
                                slot-size="preview"
                                alt=""
                                class="size-14 shrink-0 rounded-lg border border-zinc-200 bg-white object-contain"
                                loading="lazy"
                            />
                            <div class="min-w-0 flex-1 wrap-anywhere">
                                <p class="text-[0.65rem] font-semibold tracking-wider text-zinc-500 uppercase">
                                    {{ t('Item') }} {{ productCode }}
                                </p>
                                <p class="text-sm font-semibold text-zinc-950">{{ productName }}</p>
                            </div>
                        </div>
                        <div v-if="selectedRows.length" class="overflow-hidden rounded-xl border border-zinc-200">
                            <table class="w-full text-left text-sm">
                                <thead class="bg-zinc-50 text-xs text-zinc-600">
                                    <tr>
                                        <th class="px-4 py-2 font-medium">{{ t('Variant') }}</th>
                                        <th class="px-4 py-2 text-right font-medium">
                                            {{ t('Pieces') }}
                                        </th>
                                    </tr>
                                </thead>
                                <tbody class="divide-y divide-zinc-100">
                                    <tr v-for="v in selectedRows" :key="v.id">
                                        <td class="px-4 py-2">{{ labelFor(v, true) }}</td>
                                        <td class="px-4 py-2 text-right tabular-nums">{{ quantities[v.id] }}</td>
                                    </tr>
                                </tbody>
                            </table>
                        </div>
                        <dl class="grid grid-cols-1 gap-2 text-sm">
                            <div class="flex justify-between gap-2">
                                <dt class="min-w-0 wrap-anywhere text-zinc-600">
                                    {{ t('Unit price') }}
                                </dt>
                                <dd class="tabular-nums"><PriceAmount :parts="avg" /></dd>
                            </div>
                            <div class="flex justify-between gap-2">
                                <dt class="min-w-0 wrap-anywhere text-zinc-600">
                                    {{ t('Total quantity') }}
                                </dt>
                                <dd class="tabular-nums">{{ pieces || '—' }}</dd>
                            </div>
                            <div v-if="result" class="flex justify-between gap-2">
                                <dt class="min-w-0 wrap-anywhere text-zinc-600">{{ t('Items') }}</dt>
                                <dd class="tabular-nums">
                                    <PriceAmount
                                        :parts="priceParts(result.goods_net, result.goods_gross, result.currency)"
                                    />
                                </dd>
                            </div>
                            <template v-for="p in selectedPrints" :key="p?.option.combination_id"
                                ><div v-if="p" class="flex justify-between gap-3">
                                    <dt class="min-w-0 wrap-anywhere text-zinc-600">
                                        {{ p.option.position }} · {{ p.option.technique }} {{ p.format }}
                                        <small v-if="BigInt(p.option.setup_gross) > 0n" class="block text-zinc-500">{{
                                            t('Setup included')
                                        }}</small
                                        ><small v-if="p.option.guaranteed" class="block text-zinc-500">{{
                                            t('Minimum charge applied')
                                        }}</small>
                                    </dt>
                                    <dd class="tabular-nums">
                                        <PriceAmount :parts="priceParts(p.net, p.amount)" />
                                    </dd></div
                            ></template>
                        </dl>
                        <div
                            class="flex flex-wrap items-center justify-between gap-2 rounded-xl bg-zinc-900 px-4 py-3 text-white"
                        >
                            <span class="text-xs font-semibold tracking-wider uppercase">{{ t('Total') }}</span
                            ><strong class="text-xl tabular-nums"
                                ><PriceAmount
                                    :parts="
                                        quote ? priceParts(quote.totalNet, quote.totalGross, quote.currency) : null
                                    "
                            /></strong>
                        </div>
                        <p v-if="!lines.length" class="text-xs text-zinc-600">
                            {{ t('Enter quantities to see your total.') }}
                        </p>
                        <p v-if="invalid" role="alert" class="text-xs text-red-700">
                            {{ quantityError }}
                        </p>
                        <p
                            v-if="
                                step === 'quantity' &&
                                mode === 'print' &&
                                lines.length &&
                                !invalid &&
                                pieces < (catalog.minimum ?? 1)
                            "
                            class="text-xs text-zinc-600"
                        >
                            {{ t('Printing needs at least') }}
                            {{ catalog.minimum }}
                            {{ t('pieces.') }}
                        </p>
                        <div
                            v-if="
                                step === 'quantity' &&
                                mode === 'print' &&
                                result &&
                                !positions.length &&
                                pieces >= (catalog.minimum ?? 1)
                            "
                            class="grid gap-2 text-sm"
                        >
                            <p>
                                {{ t('No print options for this quantity.') }}
                            </p>
                            <Button size="sm" variant="secondary" @click="choose('neutral')">{{
                                t('Continue with plain supply')
                            }}</Button>
                        </div>
                        <p
                            v-if="step === 'print' && result && !quote && positions.length"
                            class="text-xs text-zinc-600"
                        >
                            {{ t('Select printing for at least one position.') }}
                        </p>
                        <p v-if="busy" class="text-xs text-zinc-600">
                            {{ t('Updating quote…') }}
                        </p>
                        <div v-if="failure" class="grid gap-2">
                            <p role="alert" class="text-xs text-red-700">{{ failure }}</p>
                            <Button size="sm" variant="secondary" @click="retry++">{{ t('Try again') }}</Button>
                        </div>
                        <ConfiguredCartButton
                            :draft="draft"
                            :add-to-draft="addToDraft"
                            :saving="saving"
                            :endpoint="endpoint"
                            :csrf-token="csrfToken"
                            :product-id="productId"
                            :country="country"
                            v-if="mode === 'neutral' && quote"
                            :attachments="attachments"
                            :missing-artwork="missingArtwork"
                            :quote="quote"
                            @refresh="retry++"
                        />
                        <Button v-else-if="mode === 'neutral'" icon="cart" disabled class="w-full">{{
                            addToDraft ? t('Add and save draft') : t('Add to cart')
                        }}</Button>
                        <Button v-else-if="step !== 'review'" :disabled="!ready" class="w-full" @click="advance">
                            {{ t('Next') }} →
                        </Button>
                        <div class="grid grid-cols-2 gap-2">
                            <Button size="sm" variant="secondary" :disabled="stepIndex === 0" @click="back">
                                ← {{ t('Back') }}
                            </Button>
                            <Button size="sm" variant="secondary" :disabled="!lines.length" @click="restart">
                                {{ t('Start over') }}
                            </Button>
                        </div>
                    </aside>
                </div>
            </div>
        </div>

        <section v-if="catalog.examples.length" class="grid gap-4" :aria-labelledby="uid + '-examples'">
            <header class="grid justify-items-center gap-1 text-center">
                <p class="text-xs font-semibold tracking-widest text-mare-600 uppercase">
                    {{ t('Volume pricing') }}
                </p>
                <h3 :id="uid + '-examples'" class="store-display text-2xl font-semibold tracking-tight text-zinc-950">
                    {{ t('Some price examples') }}
                </h3>
                <p class="text-sm text-zinc-600">
                    {{ catalog.sample_sku }} ·
                    {{ t('Price per piece, by quantity.') }}
                </p>
            </header>
            <div
                v-for="row in [
                    { key: 'neutral', label: t('Plain supply') },
                    ...(catalog.minimum !== null ? [{ key: 'printed', label: t('Print included') }] : []),
                ]"
                :key="row.key"
                class="grid grid-cols-2 gap-2 sm:grid-cols-[10rem_repeat(auto-fit,minmax(6rem,1fr))]"
            >
                <div
                    class="col-span-2 flex items-center gap-2 rounded-xl px-4 py-3 text-xs font-semibold tracking-wider uppercase sm:col-span-1"
                    :class="row.key === 'neutral' ? 'bg-zinc-900 text-white' : 'bg-mare-600 text-white'"
                >
                    <Icon :name="row.key === 'neutral' ? 'box' : 'pencil'" size="md" />{{ row.label }}
                </div>
                <div
                    v-for="ex in catalog.examples"
                    :key="ex.quantity"
                    class="grid justify-items-center gap-0.5 rounded-xl border border-zinc-200 bg-white px-2 py-3 text-center"
                    :title="row.key === 'printed' && ex.position ? ex.position + ' · ' + ex.technique : undefined"
                >
                    <span class="text-xs text-zinc-500">{{ ex.quantity }} {{ t('pcs') }}</span>
                    <strong class="text-base text-zinc-950 tabular-nums"
                        ><PriceAmount
                            :parts="
                                row.key === 'neutral'
                                    ? priceParts(ex.neutral_net, ex.neutral)
                                    : ex.printed === null
                                      ? null
                                      : priceParts(ex.printed_net!, ex.printed)
                            "
                    /></strong>
                </div>
            </div>
        </section>

        <a
            v-if="lines.length"
            :href="'#' + uid + '-summary'"
            class="sticky bottom-2 z-10 flex items-center justify-between gap-3 rounded-xl bg-zinc-900 px-4 py-3 text-sm text-white shadow-lg lg:hidden"
        >
            <span>{{ pieces }} {{ t('pieces · Summary') }}</span
            ><strong
                ><PriceAmount :parts="quote ? priceParts(quote.totalNet, quote.totalGross, quote.currency) : null"
            /></strong>
        </a>
    </section>
</template>
