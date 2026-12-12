<script setup lang="ts">
import PrintBreakdown from '../cart/PrintBreakdown.vue';
import { computed } from 'vue';
import ConfigurationDetails from '../cart/ConfigurationDetails.vue';
import { groupCartLines } from '../../types/cart';
import Card from '../Card.vue';
import BankCoordinates from './BankCoordinates.vue';
import { minorMoney } from '../../types/catalog';
import type { OrderSnapshot } from '../../types/orders';
import { useStoreLanguage } from '../../composables/storeLanguage';

const props = defineProps<{
    snapshot: OrderSnapshot;
    trackingCode?: string;
    trackingCarrier?: string;
    trackingUrl?: string;
    orderID?: number;
    orderReference?: string;
    lineIds?: number[] | null;
    selectedLineId?: number;
}>();
const groups = computed(() => groupCartLines(props.snapshot.lines));
const { text, locale } = useStoreLanguage();
const money = (value: string | number) =>
    minorMoney(value, props.snapshot.currency, locale.value === 'en' ? 'en-GB' : 'it-IT');
</script>
<template>
    <div class="commercial-summary grid gap-4 lg:grid-cols-[minmax(0,1.8fr)_minmax(16rem,1fr)]">
        <Card :title="text('Articoli', 'Items')" class="print:shadow-none">
            <ul class="divide-y divide-zinc-100">
                <li
                    v-for="group in groups"
                    :key="group.members[0]!.index"
                    class="grid gap-2 py-3 print:break-inside-avoid"
                >
                    <div class="flex flex-wrap justify-between gap-3">
                        <div>
                            <p class="font-semibold">
                                {{ text(group.first.name, group.first.name_en || group.first.name) }}
                            </p>
                            <p class="text-sm">
                                {{ group.code }} · {{ group.quantity }} {{ text('pz', 'pcs') }}
                                <span v-if="group.unit !== null">
                                    ·
                                    {{
                                        group.first.configuration_id
                                            ? text(
                                                  'Prezzo medio unitario IVA inclusa',
                                                  'Average unit price including VAT',
                                              )
                                            : text('Prezzo unitario IVA inclusa', 'Unit price including VAT')
                                    }}
                                    {{ money(group.unit) }}</span
                                >
                            </p>
                        </div>
                        <strong v-if="group.gross !== null">{{ money(group.gross) }}</strong>
                    </div>
                    <ConfigurationDetails
                        :members="group.members"
                        expanded
                        :line-ids="lineIds"
                        :selected-line-id="selectedLineId"
                        v-slot="{ line, index }"
                    >
                        <div
                            v-if="!line.configuration_id"
                            :id="lineIds?.[index] ? 'order-line-' + lineIds[index] : undefined"
                            :data-selected="
                                selectedLineId !== undefined && selectedLineId === lineIds?.[index] ? '' : undefined
                            "
                            class="scroll-mt-24 text-sm text-zinc-600 target:bg-brand-50 data-selected:bg-brand-50"
                        >
                            <span v-if="lineIds?.[index]">{{ text('Riga', 'Line') }} #{{ lineIds[index] }} · </span>
                            <span v-if="line.rate_name"
                                >{{ line.rate_name }} · {{ text('IVA', 'VAT') }} {{ money(line.totals.tax) }}</span
                            >
                        </div>
                        <details v-else-if="lineIds" class="text-xs text-zinc-600">
                            <summary class="cursor-pointer">
                                {{ text('Importi variante', 'Variant amounts') }}
                            </summary>
                            {{ text('Prezzo base unitario', 'Base unit price') }} {{ money(line.unit_cents) }} ·
                            <span v-if="line.rate_name">{{ line.rate_name }} · </span>{{ text('IVA', 'VAT') }}
                            {{ money(line.totals.tax) }}
                            <PrintBreakdown :prints="line.prints" :order-currency="snapshot.currency" />
                        </details>
                    </ConfigurationDetails>
                </li>
            </ul>
            <div class="grid gap-4 border-t border-zinc-200 pt-4 sm:grid-cols-2">
                <section>
                    <h2 class="font-semibold">
                        {{ text(snapshot.shipping.name, snapshot.shipping.name_en || snapshot.shipping.name) }}
                    </h2>
                    <p>{{ snapshot.address.shipping_street }} {{ snapshot.address.shipping_number }}</p>
                    <p>
                        {{ snapshot.address.shipping_postal }} {{ snapshot.address.shipping_city }} ·
                        {{ snapshot.address.shipping_country }}
                    </p>
                    <p v-if="trackingCarrier" class="text-sm">{{ trackingCarrier }}</p>
                    <p v-if="trackingCode" class="text-sm">
                        <a
                            v-if="trackingUrl"
                            :href="trackingUrl"
                            rel="noreferrer"
                            class="font-medium text-brand-800 underline"
                        >
                            {{ text('Segui la spedizione', 'Track shipment') }} · {{ trackingCode }}
                        </a>
                        <span v-else>{{ text('Tracciamento', 'Tracking') }} {{ trackingCode }}</span>
                    </p>
                    <p class="whitespace-pre-line text-sm">
                        {{
                            text(
                                snapshot.shipping.instructions,
                                snapshot.shipping.instructions_en || snapshot.shipping.instructions,
                            )
                        }}
                    </p>
                </section>
                <section>
                    <h2 class="font-semibold">
                        {{ text(snapshot.payment.name, snapshot.payment.name_en || snapshot.payment.name) }}
                    </h2>
                    <BankCoordinates
                        v-if="snapshot.payment.bank"
                        :bank="snapshot.payment.bank"
                        :order-id="orderID"
                        :order-reference="orderReference"
                        class="my-2"
                    />
                    <p class="whitespace-pre-line text-sm">
                        {{
                            text(
                                snapshot.payment.instructions,
                                snapshot.payment.instructions_en || snapshot.payment.instructions,
                            )
                        }}
                    </p>
                </section>
            </div>
            <section v-if="snapshot.billing" class="border-t border-zinc-200 pt-4 text-sm">
                <h2 class="font-semibold">{{ text('Fatturazione', 'Billing') }}</h2>
                <p>
                    {{
                        snapshot.billing.billing_company ||
                        [snapshot.billing.billing_first_name, snapshot.billing.billing_last_name].join(' ').trim()
                    }}
                </p>
                <p>{{ snapshot.billing.billing_street }} {{ snapshot.billing.billing_number }}</p>
                <p>
                    {{ snapshot.billing.billing_postal }} {{ snapshot.billing.billing_city }} ·
                    {{ snapshot.billing.billing_country }}
                </p>
                <p v-if="snapshot.billing.vat_id">Partita {{ text('IVA', 'VAT') }} {{ snapshot.billing.vat_id }}</p>
                <p v-if="snapshot.billing.tax_id">
                    {{ text('Codice fiscale', 'Tax identification number') }} {{ snapshot.billing.tax_id }}
                </p>
            </section>
        </Card>
        <Card :title="text('Totale ordine', 'Order total')" class="print:break-inside-avoid print:shadow-none">
            <dl class="grid gap-2 text-sm tabular-nums">
                <div v-if="snapshot.coupon" class="flex justify-between gap-3">
                    <dt>Coupon {{ snapshot.coupon.code }}</dt>
                    <dd>−{{ money(snapshot.coupon.discount) }}</dd>
                </div>
                <div class="flex justify-between gap-3">
                    <dt>{{ text('Consegna IVA inclusa', 'Shipping including VAT') }}</dt>
                    <dd>{{ money(snapshot.shipping.fee.gross) }}</dd>
                </div>
                <div class="flex justify-between gap-3">
                    <dt>{{ text('Commissione IVA inclusa', 'Fee including VAT') }}</dt>
                    <dd>{{ money(snapshot.payment.fee.gross) }}</dd>
                </div>
                <div class="flex justify-between gap-3">
                    <dt>{{ text('Imponibile', 'Subtotal before tax') }}</dt>
                    <dd>{{ money(snapshot.totals.net) }}</dd>
                </div>
                <div class="flex justify-between gap-3">
                    <dt>{{ text('IVA', 'VAT') }}</dt>
                    <dd>{{ money(snapshot.totals.tax) }}</dd>
                </div>
                <div class="flex justify-between gap-3 border-t border-zinc-200 pt-2 font-semibold">
                    <dt>{{ text('Totale', 'Total') }}</dt>
                    <dd>{{ money(snapshot.totals.gross) }}</dd>
                </div>
            </dl>
        </Card>
    </div>
</template>
