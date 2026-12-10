<script setup lang="ts">
import PrintBreakdown from '../cart/PrintBreakdown.vue';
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
const { text, locale } = useStoreLanguage();
const money = (value: string | number) =>
    minorMoney(value, props.snapshot.currency, locale.value === 'en' ? 'en-GB' : 'it-IT');
</script>
<template>
    <div class="commercial-summary grid gap-4 lg:grid-cols-[minmax(0,1.8fr)_minmax(16rem,1fr)]">
        <Card :title="text('Articoli', 'Items')" class="print:shadow-none">
            <ul class="divide-y divide-zinc-100">
                <li
                    v-for="(line, index) in snapshot.lines"
                    :key="lineIds?.[index] ?? index"
                    :id="lineIds?.[index] ? 'order-line-' + lineIds[index] : undefined"
                    :data-selected="
                        selectedLineId !== undefined && selectedLineId === lineIds?.[index] ? '' : undefined
                    "
                    class="flex scroll-mt-24 flex-wrap justify-between gap-3 py-3 target:rounded-md target:bg-brand-50 target:px-3 data-selected:rounded-md data-selected:bg-brand-50 data-selected:px-3 print:break-inside-avoid"
                >
                    <div>
                        <p class="font-semibold">{{ text(line.name, line.name_en || line.name) }}</p>
                        <p class="text-sm">{{ line.code }} · {{ text('Quantità', 'Quantity') }} {{ line.quantity }}</p>
                        <PrintBreakdown :prints="line.prints" :order-currency="snapshot.currency" />
                        <p v-if="lineIds?.[index]" class="text-sm text-zinc-600">
                            {{ text('Riga', 'Line') }} #{{ lineIds[index] }} ·
                            {{ text('Prezzo unitario', 'Unit price') }} {{ money(line.unit_cents) }}
                        </p>
                        <p v-if="line.rate_name" class="text-sm text-zinc-600">
                            {{ line.rate_name }} · {{ text('IVA', 'VAT') }} {{ money(line.totals.tax) }}
                        </p>
                    </div>
                    <p class="font-semibold">{{ money(line.totals.gross) }}</p>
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
