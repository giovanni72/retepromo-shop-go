<script setup lang="ts">
import PrintBreakdown from '../../../components/cart/PrintBreakdown.vue';
import { Head, Link, useForm, usePage } from '@inertiajs/vue3';
import { computed, onMounted, ref, watch } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import { useStoreMoney } from '../../../composables/storeMoney';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import PendingGuestCart from '../../../components/cart/PendingGuestCart.vue';
import { useStoreLanguage } from '../../../composables/storeLanguage';
import {
    cartProductPath,
    type CartLine,
    type CartQuote,
    type PendingGuestCart as GuestCart,
} from '../../../types/cart';

const { path, text, locale } = useStoreLanguage();

const { money } = useStoreMoney();

const props = defineProps<{
    quote: CartQuote;
    revision: number;
    mergePending: boolean;
    pendingGuest: GuestCart | null;
    csrfToken: string;
}>();
const page = usePage();
const enhanced = ref(false);
onMounted(() => (enhanced.value = true));
const changedPrices = computed(() => new Set(props.quote.changed_price_ids));
const form = useForm({ quantity: null as number | null, revision: props.revision, country: props.quote.country });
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
                old.get(line.id) === line.quantity
                    ? (draftQuantities.quantities[line.id] ?? line.quantity)
                    : line.quantity,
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
function save(line: CartLine, remove = false) {
    form.revision = props.revision;
    form.country = props.quote.country;
    form.quantity = draftQuantities.quantities[line.id] ?? null;
    const url = path('/cart/items/' + line.id);
    const options = {
        preserveScroll: true,
        onSuccess: () => {
            draftQuantities.quantities = Object.fromEntries(props.quote.lines.map((item) => [item.id, item.quantity]));
        },
    };
    if (remove) form.delete(url, options);
    else form.put(url, options);
}
</script>

<template>
    <Head :title="text('Carrello', 'Cart')" />
    <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">{{ text('Carrello', 'Cart') }}</h1>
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
            <li v-for="line in quote.lines" :key="line.id">
                <Card>
                    <div class="flex flex-wrap items-start justify-between gap-3">
                        <div>
                            <Link
                                v-if="line.slug"
                                :href="path(cartProductPath(line, quote.country))"
                                class="font-semibold text-brand-800 hover:underline"
                                >{{ locale === 'en' ? line.name_en || line.name : line.name }}</Link
                            >
                            <span v-else class="font-semibold">{{
                                locale === 'en' ? line.name_en || line.name : line.name
                            }}</span>
                            <p class="text-sm text-zinc-600">{{ line.code }}</p>
                            <PrintBreakdown :prints="line.prints" />
                            <p v-if="line.totals" class="text-sm text-zinc-600">
                                {{ text('Prezzo unitario', 'Unit price') }} {{ money(line.unit_cents) }}
                                {{
                                    line.price_mode === 'exclusive'
                                        ? text('IVA esclusa', 'excluding VAT')
                                        : text('IVA inclusa', 'including VAT')
                                }}
                            </p>
                        </div>
                        <p v-if="line.totals" class="font-semibold tabular-nums">{{ money(line.totals.gross) }}</p>
                    </div>
                    <p v-if="line.issue" class="text-sm text-red-700">{{ line.issue }}</p>
                    <p
                        v-if="changedPrices.has(line.id)"
                        class="rounded-md bg-cielo-200/40 px-3 py-2 text-sm text-cielo-900"
                    >
                        {{
                            text(
                                'Il prezzo o l’IVA sono cambiati. Salva la quantità per accettare gli importi aggiornati.',
                                'The price or VAT has changed. Save the quantity to accept the updated amounts.',
                            )
                        }}
                    </p>
                    <div class="flex flex-wrap items-end gap-2">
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
                            <ModelInput
                                :id="'quantity-' + line.id"
                                v-model="draftQuantities.quantities[line.id]"
                                name="quantity"
                                :label="text('Quantità', 'Quantity')"
                                type="number"
                                :min="line.first_quantity"
                                :step="line.packs"
                                max="999999"
                                class="w-28"
                                required
                            />
                            <Button variant="sabbia" type="submit" :disabled="form.processing">{{
                                changedPrices.has(line.id)
                                    ? text('Salva quantità', 'Save quantity')
                                    : text('Aggiorna', 'Update')
                            }}</Button>
                        </form>
                        <form method="post" :action="path('/cart/items/' + line.id)" @submit.prevent="save(line, true)">
                            <input type="hidden" name="_method" value="DELETE" />
                            <input type="hidden" name="_token" :value="csrfToken" />
                            <input type="hidden" name="revision" :value="revision" />
                            <input type="hidden" name="country" :value="quote.country" />
                            <Button variant="sabbia" type="submit" :disabled="form.processing">{{
                                text('Rimuovi', 'Remove')
                            }}</Button>
                        </form>
                    </div>
                </Card>
            </li>
        </ul>
        <Card :title="text('Subtotale articoli', 'Item subtotal')">
            <p v-if="quote.group_name" class="text-sm">
                {{ quote.group_name }} · {{ text('Sconto quantità', 'Volume discount') }}
                {{ money(quote.group_discount) }}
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
                        <Button variant="sabbia" type="submit" :disabled="couponForm.processing">{{
                            text('Rimuovi coupon', 'Remove coupon')
                        }}</Button>
                    </form>
                </div>
                <p v-if="quote.coupon_error" role="alert" class="text-sm text-red-700">{{ quote.coupon_error }}</p>
                <p v-if="quote.coupon" class="text-sm">
                    {{ quote.coupon.code }} · {{ text('Sconto', 'Discount') }} {{ money(quote.coupon.discount) }}
                </p>
            </div>

            <dl class="grid gap-2 text-sm tabular-nums">
                <div class="flex justify-between gap-3">
                    <dt>{{ text('Imponibile', 'Subtotal before tax') }}</dt>
                    <dd>{{ money(quote.totals.net) }}</dd>
                </div>
                <div class="flex justify-between gap-3">
                    <dt>{{ text('IVA', 'VAT') }}</dt>
                    <dd>{{ money(quote.totals.tax) }}</dd>
                </div>
                <div class="flex justify-between gap-3 border-t border-zinc-200 pt-2 font-semibold">
                    <dt>{{ text('Totale', 'Total') }}</dt>
                    <dd>{{ money(quote.totals.gross) }}</dd>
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
