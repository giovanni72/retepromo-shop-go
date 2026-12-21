<script setup lang="ts">
import { computed } from 'vue';
import ProductThumbnail from '../ProductThumbnail.vue';
import { groupCartLines, variantDescription, type CartPrint } from '../../types/cart';
import { minorMoney } from '../../types/catalog';
import type { OrderSnapshot } from '../../types/orders';
import { useStoreLanguage } from '../../composables/storeLanguage';

const props = withDefaults(defineProps<{ snapshot: OrderSnapshot; lineIds?: number[] | null; amounts?: boolean }>(), {
    amounts: true,
});
const { text, locale } = useStoreLanguage();
const money = (value: string | number) =>
    minorMoney(value, props.snapshot.currency, locale.value === 'en' ? 'en-GB' : 'it-IT');
const productName = (line: OrderSnapshot['lines'][number]) => text(line.name, line.name_en || line.name);

const groups = computed(() =>
    groupCartLines(props.snapshot.lines).map((group) => ({
        ...group,
        // Customers see one row per variant only when there is something to tell apart.
        listed: props.amounts || group.members.some(({ line }) => line.variant_values?.length),
        prints: mergePrints(group.members.flatMap(({ line }) => line.prints ?? [])),
    })),
);

// Each variant carries its own share of a print run; the admin reads the run as one amount.
function mergePrints(prints: CartPrint[]) {
    const runs = new Map<number, { print: CartPrint; gross: bigint }>();
    for (const print of prints) {
        const run = runs.get(print.combination_id) ?? { print, gross: 0n };
        run.gross += BigInt(print.gross);
        runs.set(print.combination_id, run);
    }
    return [...runs.values()].map(({ print, gross }) => ({ ...print, gross: String(gross) }));
}
</script>

<template>
    <ul class="grid gap-6 print:gap-3">
        <li v-for="group in groups" :key="group.members[0]!.index" class="grid gap-3">
            <div class="flex items-start gap-3">
                <ProductThumbnail :src="group.image || group.first.image || ''" :name="productName(group.first)" />
                <div class="min-w-0 grow">
                    <p class="font-semibold wrap-anywhere text-zinc-900">{{ productName(group.first) }}</p>
                    <p class="text-sm text-zinc-600">
                        {{ group.code }} · {{ group.quantity }} {{ text('pz', 'pcs') }}
                        <template v-if="group.unit !== null">
                            · {{ money(group.unit) }}
                            {{
                                group.first.configuration_id
                                    ? text('in media al pezzo', 'average per piece')
                                    : text('al pezzo', 'per piece')
                            }}
                            <span v-if="!amounts" class="price-tax">{{ text('IVA inclusa', 'including VAT') }}</span>
                        </template>
                    </p>
                </div>
                <strong v-if="group.gross !== null" class="shrink-0 tabular-nums">{{ money(group.gross) }}</strong>
            </div>
            <div
                v-if="group.listed || group.prints.length"
                class="overflow-hidden rounded-lg border border-zinc-200 text-sm print:break-inside-avoid"
                :class="{ 'with-amounts': amounts }"
            >
                <div
                    v-if="group.listed"
                    class="order-line hidden rounded-t-lg bg-zinc-50 py-2 text-xs font-medium text-zinc-600 sm:grid"
                    aria-hidden="true"
                >
                    <span>{{ text('Variante', 'Variant') }}</span>
                    <span v-if="amounts" class="text-right">{{ text('Prezzo base', 'Base price') }}</span>
                    <span class="text-right">{{ text('Quantità', 'Quantity') }}</span>
                    <span v-if="amounts" class="text-right">{{ text('Totale', 'Total') }}</span>
                </div>
                <ul v-if="group.listed" class="divide-y divide-zinc-100 sm:border-t sm:border-zinc-200">
                    <li
                        v-for="{ line, index } in group.members"
                        :id="lineIds?.[index] ? 'order-line-' + lineIds[index] : undefined"
                        :key="index"
                        class="order-line grid scroll-mt-24 py-2.5 target:bg-brand-500/10"
                    >
                        <div class="min-w-0 wrap-anywhere" :class="{ 'max-sm:col-span-3': amounts }">
                            <p class="font-medium text-zinc-900">
                                {{ variantDescription(line, locale) || text('Articolo singolo', 'Single item') }}
                            </p>
                            <p class="text-xs text-zinc-600">
                                {{ line.code }}
                                <template v-if="lineIds?.[index]">
                                    · {{ text('Riga', 'Line') }} #{{ lineIds[index] }}</template
                                >
                                <template v-if="amounts && line.rate_name">
                                    · {{ line.rate_name }} {{ money(line.totals.tax) }}
                                </template>
                            </p>
                            <p v-if="line.issue" class="text-red-700">{{ line.issue }}</p>
                        </div>
                        <span v-if="amounts" class="text-zinc-600 tabular-nums sm:text-right">
                            <span class="sr-only">{{ text('Prezzo base', 'Base price') }}&nbsp;</span
                            >{{ money(line.unit_cents) }}
                        </span>
                        <span class="text-center font-medium tabular-nums sm:text-right">
                            <span class="sr-only">{{ text('Quantità', 'Quantity') }}&nbsp;</span>{{ line.quantity }}
                            {{ text('pz', 'pcs') }}
                        </span>
                        <span v-if="amounts" class="text-right font-medium tabular-nums">
                            <span class="sr-only">{{ text('Totale', 'Total') }}&nbsp;</span
                            >{{ money(line.totals.gross) }}
                        </span>
                    </li>
                </ul>
                <div
                    v-if="group.prints.length"
                    class="grid gap-1.5 bg-zinc-50 px-3 py-2.5"
                    :class="{ 'border-t border-zinc-200': group.listed }"
                >
                    <p class="text-xs font-medium text-zinc-600">
                        {{
                            text(
                                'Lavorazioni su tutti i pezzi, incluse nel totale',
                                'Printing on all pieces, included in the total',
                            )
                        }}
                    </p>
                    <div
                        v-for="print in group.prints"
                        :key="print.combination_id"
                        class="flex justify-between gap-3 wrap-anywhere"
                    >
                        <p>
                            <span class="font-medium">{{ print.position }}</span> · {{ print.technique }}
                            {{ print.format }}
                            <span v-if="print.filename" class="block text-xs text-zinc-600">{{ print.filename }}</span>
                        </p>
                        <span v-if="amounts" class="shrink-0 tabular-nums">{{ money(print.gross) }}</span>
                    </div>
                </div>
            </div>
        </li>
    </ul>
</template>

<style scoped>
.order-line {
    column-gap: 0.75rem;
    row-gap: 0.25rem;
    padding-inline: 0.75rem;
    align-items: center;
    grid-template-columns: minmax(0, 1fr) auto;
}

.with-amounts .order-line {
    grid-template-columns: 1fr auto 1fr;
}

@media (width >= 40rem) {
    .with-amounts .order-line {
        grid-template-columns: minmax(0, 1fr) 6rem 5rem 6rem;
    }
}
</style>
