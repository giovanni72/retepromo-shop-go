<script setup lang="ts">
import CartRemoveButton from '../../../components/cart/CartRemoveButton.vue';
import ConfigurationDetails from '../../../components/cart/ConfigurationDetails.vue';
import CatalogImage from '../../../components/catalog/CatalogImage.vue';
import { Head, Link, useForm, usePage } from '@inertiajs/vue3';
import { computed, onMounted, ref, watch } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import { useStoreMoney } from '../../../composables/storeMoney';
import PurchaseQuantity from '../../../components/catalog/PurchaseQuantity.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import PendingGuestCart from '../../../components/cart/PendingGuestCart.vue';
import { useStoreLanguage } from '../../../composables/storeLanguage';
import {
    cartProductPath,
    groupCartLines,
    type CartLine,
    type CartQuote,
    type PendingGuestCart as GuestCart,
} from '../../../types/cart';

const { path, text, locale } = useStoreLanguage();

const { money, priceText } = useStoreMoney();

const props = defineProps<{
    quote: CartQuote;
    revision: number;
    mergePending: boolean;
    pendingGuest: GuestCart | null;
    csrfToken: string;
}>();
const groups = computed(() => groupCartLines(props.quote.lines));
const page = usePage();
const enhanced = ref(false);
onMounted(() => (enhanced.value = true));
const changedPrices = computed(() => new Set(props.quote.changed_price_ids));
const form = useForm({
    quantity: null as number | null,
    revision: props.revision,
    country: props.quote.country,
});
const itemError = computed(
    () =>
        form.errors.quantity ||
        form.errors.revision ||
        form.errors.country ||
        page.props.errors?.quantity ||
        page.props.errors?.revision ||
        page.props.errors?.country,
);
const draftQuantities = useForm<{ quantities: Record<number, number | null> }>({
    quantities: Object.fromEntries(props.quote.lines.map((line) => [line.id, line.quantity])),
});
watch(
    () => props.quote.lines,
    (lines, previous) => {
        const old = new Map(previous.map((line) => [line.id, line.quantity]));
        draftQuantities.quantities = Object.fromEntries(
            lines.map((line) => [
                line.id,
                old.get(line.id) === line.quantity ? draftQuantities.quantities[line.id] : line.quantity,
            ]),
        );
    },
);
const couponForm = useForm({
    code: props.quote.coupon_code ?? '',
    country: props.quote.country,
    revision: props.revision,
});
function applyCoupon(remove = false) {
    couponForm.country = props.quote.country;
    couponForm.revision = props.revision;
    if (remove) couponForm.code = '';
    couponForm.put(path('/cart/coupon'), {
        preserveScroll: true,
        onSuccess: () => {
            couponForm.code = props.quote.coupon_code ?? '';
        },
    });
}
function save(line: CartLine, remove = false, group = false) {
    form.revision = props.revision;
    form.country = props.quote.country;
    form.quantity = draftQuantities.quantities[line.id] ?? null;
    const url = path('/cart/items/' + line.id + (group ? '?configuration=true' : ''));
    if (remove) form.delete(url, { preserveScroll: true });
    else form.put(url, { preserveScroll: true });
}
</script>

<template>
    <Head :title="text('Carrello', 'Cart')" />
    <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">
        {{ text('Carrello', 'Cart') }}
    </h1>
    <Link :href="path('/products')" class="w-fit text-sm font-medium text-brand-800 hover:underline">{{
        text('← Continua nel catalogo', '← Continue shopping')
    }}</Link>
    <PendingGuestCart v-if="pendingGuest" :cart="pendingGuest" :country="quote.country" :csrf-token="csrfToken" />
    <p v-if="!quote.lines.length">{{ text('Il tuo carrello è vuoto.', 'Your cart is empty.') }}</p>
    <p v-if="itemError" role="alert" class="rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-800">
        {{ itemError }}
    </p>
    <div v-if="quote.lines.length" class="grid items-start gap-4 lg:grid-cols-[minmax(0,2fr)_minmax(15rem,1fr)]">
        <ul class="grid gap-3">
            <li v-for="group in groups" :key="group.first.id">
                <Card>
                    <div class="flex flex-wrap items-start gap-3">
                        <CatalogImage
                            v-if="group.image || group.first.image"
                            :url="group.image || group.first.image!"
                            slot-size="preview"
                            alt=""
                            class="size-16 rounded-lg border border-zinc-200 object-contain"
                        />
                        <div class="min-w-0 flex-1 basis-40 wrap-anywhere">
                            <Link
                                v-if="group.first.slug"
                                :href="path(cartProductPath(group.first, quote.country))"
                                class="font-semibold text-brand-800 hover:underline"
                                >{{ text(group.first.name, group.first.name_en || group.first.name) }}</Link
                            >
                            <span v-else class="font-semibold">{{ group.first.name }}</span>
                            <p class="text-sm text-zinc-600">
                                {{ group.code }}
                                <span v-if="group.first.configuration_id"
                                    >·
                                    {{
                                        group.personalized
                                            ? text('Personalizzato', 'Personalised')
                                            : text('Neutro', 'Unprinted')
                                    }}</span
                                >
                            </p>
                        </div>
                    </div>
                    <dl
                        class="grid grid-cols-2 items-stretch overflow-hidden rounded-lg border border-zinc-200 bg-zinc-50 text-sm font-medium text-zinc-600 tabular-nums sm:grid-cols-3"
                    >
                        <div class="flex flex-col justify-between gap-1 px-3 py-3 sm:px-4">
                            <dt>{{ text('Quantità totale', 'Total quantity') }}</dt>
                            <dd class="text-xl font-bold text-zinc-950">
                                {{ group.quantity }} {{ text('pz', 'pcs') }}
                            </dd>
                        </div>
                        <div class="flex flex-col justify-between gap-1 border-l border-zinc-200 px-3 py-3 sm:px-4">
                            <dt>
                                {{
                                    group.first.configuration_id
                                        ? text('Prezzo medio unitario', 'Average unit price')
                                        : text('Prezzo unitario', 'Unit price')
                                }}
                            </dt>
                            <dd class="wrap-anywhere text-lg font-bold text-zinc-950">
                                {{ group.unit !== null ? priceText(group.unitNet!, group.unit) : '—' }}
                            </dd>
                        </div>
                        <div
                            class="col-span-2 flex items-center justify-between gap-2 bg-brand-50 px-3 py-3 text-brand-800 sm:col-span-1 sm:flex-col sm:items-end sm:gap-1 sm:px-4 sm:text-right"
                        >
                            <dt class="font-semibold">{{ text('Totale', 'Total') }}</dt>
                            <dd class="wrap-anywhere text-right text-xl font-bold tracking-tight">
                                {{ group.gross !== null ? priceText(group.net!, group.gross) : '—' }}
                            </dd>
                        </div>
                    </dl>
                    <p v-if="group.personalized && group.gross !== null" class="text-xs text-zinc-600">
                        {{
                            text(
                                'Personalizzazione e impianti inclusi nel prezzo.',
                                'Printing and setup included in the price.',
                            )
                        }}
                    </p>
                    <ConfigurationDetails
                        :members="group.members"
                        :expanded="Boolean(group.issue) || group.members.some(({ line }) => changedPrices.has(line.id))"
                        v-slot="{ line }"
                    >
                        <p v-if="!line.configuration_id && line.issue" class="text-sm text-red-700">
                            {{ line.issue }}
                        </p>
                        <p
                            v-if="!line.configuration_locked && changedPrices.has(line.id)"
                            class="rounded-md bg-cielo-200/40 px-3 py-2 text-sm text-cielo-900"
                        >
                            {{
                                text(
                                    'Il prezzo o l’IVA sono cambiati. Salva la quantità per accettare gli importi aggiornati.',
                                    'The price or VAT has changed. Save the quantity to accept the updated amounts.',
                                )
                            }}
                        </p>
                        <div v-if="!line.configuration_locked" class="flex flex-wrap items-end gap-2">
                            <form
                                v-if="line.slug"
                                class="flex flex-wrap items-end gap-2"
                                method="post"
                                :action="path('/cart/items/' + line.id)"
                                @submit.prevent="save(line)"
                            >
                                <input type="hidden" name="_method" value="PUT" />
                                <input type="hidden" name="_token" :value="csrfToken" />
                                <input type="hidden" name="revision" :value="revision" />
                                <input type="hidden" name="country" :value="quote.country" />
                                <PurchaseQuantity
                                    :key="line.id"
                                    :id="'quantity-' + line.id"
                                    v-model="draftQuantities.quantities[line.id]"
                                    cart
                                    :minimum-quantity="line.minimum_quantity"
                                    :first-quantity="line.first_quantity"
                                    :packs="line.packs"
                                    :maximum="line.maximum_quantity"
                                >
                                    <Button
                                        variant="sabbia"
                                        type="submit"
                                        :disabled="form.processing || line.maximum_quantity === 0"
                                        >{{
                                            changedPrices.has(line.id)
                                                ? text('Salva quantità', 'Save quantity')
                                                : text('Aggiorna', 'Update')
                                        }}</Button
                                    >
                                </PurchaseQuantity>
                            </form>
                            <form
                                v-if="!line.configuration_id || group.members.length > 1"
                                method="post"
                                :action="path('/cart/items/' + line.id)"
                                @submit.prevent="save(line, true)"
                            >
                                <input type="hidden" name="_method" value="DELETE" />
                                <input type="hidden" name="_token" :value="csrfToken" />
                                <input type="hidden" name="revision" :value="revision" />
                                <input type="hidden" name="country" :value="quote.country" />
                                <CartRemoveButton
                                    type="submit"
                                    :disabled="form.processing"
                                    :label="
                                        (line.configuration_id
                                            ? text('Rimuovi variante', 'Remove variant')
                                            : text('Rimuovi', 'Remove')) +
                                        ' · ' +
                                        line.code
                                    "
                                />
                            </form>
                        </div>
                    </ConfigurationDetails>
                    <form
                        v-if="group.first.configuration_id"
                        class="self-end"
                        method="post"
                        :action="path('/cart/items/' + group.first.id + '?configuration=true')"
                        @submit.prevent="save(group.first, true, true)"
                    >
                        <input type="hidden" name="_method" value="DELETE" />
                        <input type="hidden" name="_token" :value="csrfToken" />
                        <input type="hidden" name="revision" :value="revision" />
                        <input type="hidden" name="country" :value="quote.country" />
                        <CartRemoveButton
                            type="submit"
                            :disabled="form.processing"
                            :label="text('Rimuovi configurazione', 'Remove configuration') + ' · ' + group.code"
                        />
                    </form>
                </Card>
            </li>
        </ul>
        <Card :title="text('Subtotale articoli', 'Item subtotal')">
            <p v-if="quote.group_name" class="text-sm">
                {{ quote.group_name }} ·
                <template v-if="quote.group_markup !== '0'">
                    {{ text('Ricarico quantità', 'Volume markup') }} +{{
                        priceText(quote.group_markup_net, quote.group_markup)
                    }}
                </template>
                <template v-else>
                    {{ text('Sconto quantità', 'Volume discount') }} {{ money(quote.group_discount) }}
                </template>
            </p>
            <div class="grid gap-2">
                <form
                    id="apply-cart-coupon"
                    method="post"
                    :action="path('/cart/coupon')"
                    @submit.prevent="applyCoupon()"
                >
                    <input type="hidden" name="_method" value="PUT" />
                    <input type="hidden" name="_token" :value="csrfToken" />
                    <input type="hidden" name="revision" :value="revision" />
                    <input type="hidden" name="country" :value="quote.country" />
                    <ModelInput
                        id="coupon-cart"
                        v-model="couponForm.code"
                        name="code"
                        :label="text('Codice coupon', 'Coupon code')"
                        maxlength="40"
                        :error="couponForm.errors.code || page.props.errors?.code"
                        required
                    />
                </form>
                <div class="flex flex-wrap gap-2">
                    <Button
                        variant="sabbia"
                        type="submit"
                        form="apply-cart-coupon"
                        :disabled="couponForm.processing || (enhanced && !couponForm.code)"
                        >{{ text('Applica', 'Apply') }}</Button
                    >
                    <form
                        v-if="quote.coupon_code"
                        method="post"
                        :action="path('/cart/coupon')"
                        @submit.prevent="applyCoupon(true)"
                    >
                        <input type="hidden" name="_method" value="PUT" />
                        <input type="hidden" name="_token" :value="csrfToken" />
                        <input type="hidden" name="revision" :value="revision" />
                        <input type="hidden" name="country" :value="quote.country" />
                        <CartRemoveButton
                            type="submit"
                            :disabled="couponForm.processing"
                            :label="text('Rimuovi coupon', 'Remove coupon')"
                        />
                    </form>
                </div>
                <p v-if="quote.coupon_error" role="alert" class="text-sm text-red-700">
                    {{ quote.coupon_error }}
                </p>
                <p v-if="quote.coupon" class="text-sm">
                    {{ quote.coupon.code }} · {{ text('Sconto', 'Discount') }}
                    {{ money(quote.coupon.discount) }}
                </p>
            </div>

            <p v-if="groups.some((group) => group.issue)" class="text-sm text-red-700">
                {{
                    text(
                        'Il totale esclude gli articoli con errori, comprese tutte le varianti della stessa configurazione.',
                        'The total excludes items with errors, including all variants in the same configuration.',
                    )
                }}
            </p>
            <dl class="grid gap-2 text-sm tabular-nums">
                <div class="flex justify-between gap-3">
                    <dt>{{ text('Imponibile', 'Subtotal before tax') }}</dt>
                    <dd>{{ money(quote.totals.net) }}</dd>
                </div>
                <div class="flex justify-between gap-3">
                    <dt>{{ text('IVA', 'VAT') }}</dt>
                    <dd>{{ money(quote.totals.tax) }}</dd>
                </div>
                <div
                    class="flex flex-wrap items-baseline justify-between gap-2 border-t border-zinc-200 pt-3 text-lg font-bold text-brand-800"
                >
                    <dt>{{ text('Totale', 'Total') }}</dt>
                    <dd class="wrap-anywhere text-xl tracking-tight">{{ money(quote.totals.gross) }}</dd>
                </div>
            </dl>
            <Link
                v-if="!mergePending && !quote.coupon_error && quote.lines.every((line) => !line.issue)"
                :href="path('/checkout?country=' + quote.country)"
                class="w-fit rounded-lg bg-mare-600 px-4 py-2 font-semibold text-white hover:bg-mare-800"
                >{{ text('Vai alla consegna e al pagamento', 'Continue to checkout') }}</Link
            >
        </Card>
    </div>
</template>
