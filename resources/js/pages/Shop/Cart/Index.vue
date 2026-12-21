<script setup lang="ts">
import DocumentDownload from '../../../components/DocumentDownload.vue';
import CartRemoveButton from '../../../components/cart/CartRemoveButton.vue';
import ConfigurationDetails from '../../../components/cart/ConfigurationDetails.vue';
import CatalogImage from '../../../components/catalog/CatalogImage.vue';
import { Head, Link, useForm, usePage } from '@inertiajs/vue3';
import { computed, onMounted, ref, watch } from 'vue';

import Alert from '../../../components/Alert.vue';
import Button from '../../../components/Button.vue';
import ButtonLink from '../../../components/ButtonLink.vue';
import CheckoutSteps from '../../../components/cart/CheckoutSteps.vue';
import EmptyState from '../../../components/EmptyState.vue';
import Icon from '../../../components/Icon.vue';
import Card from '../../../components/Card.vue';
import PriceAmount from '../../../components/PriceAmount.vue';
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

const { money, priceParts, currency } = useStoreMoney();

const props = defineProps<{
    quote: CartQuote;
    documentVersion: string;
    revision: number;
    mergePending: boolean;
    pendingGuest: GuestCart | null;
    csrfToken: string;
}>();
const groups = computed(() => groupCartLines(props.quote.lines));
const page = usePage();
const enhanced = ref(false);
onMounted(() => (enhanced.value = true));
const pieces = computed(() => groups.value.reduce((sum, group) => sum + group.quantity, 0));
const ready = computed(
    () => !props.mergePending && !props.quote.coupon_error && props.quote.lines.every((line) => !line.issue),
);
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
    <CheckoutSteps v-if="quote.lines.length" current="cart" />
    <header class="flex flex-wrap items-end justify-between gap-3">
        <div class="grid gap-1">
            <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">{{ text('Carrello', 'Cart') }}</h1>
            <p v-if="quote.lines.length" class="text-sm text-zinc-600">
                {{ pieces }} {{ pieces === 1 ? text('pezzo', 'piece') : text('pezzi', 'pieces') }}
            </p>
        </div>
        <Link
            v-if="quote.lines.length"
            :href="path('/products')"
            class="flex w-fit items-center gap-1.5 text-sm font-medium text-brand-800 hover:underline"
        >
            <Icon name="arrow-left" size="sm" />
            {{ text('Continua nel catalogo', 'Continue shopping') }}
        </Link>
    </header>
    <PendingGuestCart v-if="pendingGuest" :cart="pendingGuest" :country="quote.country" :csrf-token="csrfToken" />
    <EmptyState
        v-if="!quote.lines.length"
        icon="cart"
        :title="text('Il tuo carrello è vuoto.', 'Your cart is empty.')"
        :description="
            text('Scegli un prodotto dal catalogo per iniziare.', 'Choose a product from the catalog to get started.')
        "
    >
        <ButtonLink :href="path('/products')">{{ text('Vai al catalogo', 'Browse the catalog') }}</ButtonLink>
    </EmptyState>
    <Alert v-if="itemError" tone="error">{{ itemError }}</Alert>
    <div v-if="quote.lines.length" class="grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_22rem]">
        <ul class="grid min-w-0 gap-4">
            <li v-for="group in groups" :key="group.first.id">
                <Card>
                    <div class="flex items-start gap-4">
                        <CatalogImage
                            v-if="group.image || group.first.image"
                            :url="group.image || group.first.image!"
                            slot-size="preview"
                            alt=""
                            class="size-20 shrink-0 rounded-lg border border-zinc-200 object-contain"
                        />
                        <span
                            v-else
                            class="grid size-20 shrink-0 place-items-center rounded-lg border border-zinc-200 bg-zinc-50 text-zinc-400"
                        >
                            <Icon name="image" />
                        </span>
                        <div class="grid min-w-0 grow gap-1 wrap-anywhere">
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
                            <div class="mt-1 flex flex-wrap items-baseline justify-between gap-x-4 tabular-nums">
                                <p class="text-sm">
                                    <span class="font-semibold text-zinc-900"
                                        >{{ group.quantity }} {{ text('pz', 'pcs') }}</span
                                    >
                                    <template v-if="group.unit !== null">
                                        × <PriceAmount :parts="priceParts(group.unitNet!, group.unit)" />
                                        <span v-if="group.first.configuration_id" class="text-zinc-600">{{
                                            text('in media', 'on average')
                                        }}</span>
                                    </template>
                                </p>
                                <p class="text-lg font-semibold text-zinc-900">
                                    <PriceAmount
                                        :parts="group.gross !== null ? priceParts(group.net!, group.gross) : null"
                                    />
                                </p>
                            </div>
                        </div>
                        <form
                            class="-mt-2 -mr-2 shrink-0"
                            method="post"
                            :action="
                                path('/cart/items/' + group.first.id) +
                                (group.first.configuration_id ? '?configuration=true' : '')
                            "
                            @submit.prevent="save(group.first, true, Boolean(group.first.configuration_id))"
                        >
                            <input type="hidden" name="_method" value="DELETE" />
                            <input type="hidden" name="_token" :value="csrfToken" />
                            <input type="hidden" name="revision" :value="revision" />
                            <input type="hidden" name="country" :value="quote.country" />
                            <CartRemoveButton
                                type="submit"
                                :disabled="form.processing"
                                :label="
                                    (group.first.configuration_id
                                        ? text('Rimuovi configurazione', 'Remove configuration')
                                        : text('Rimuovi', 'Remove')) +
                                    ' · ' +
                                    group.code
                                "
                            />
                        </form>
                    </div>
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
                        :expanded="
                            group.members.length <= 4 ||
                            Boolean(group.issue) ||
                            group.members.some(({ line }) => changedPrices.has(line.id))
                        "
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
                                        variant="secondary"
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
                                v-if="line.configuration_id && group.members.length > 1"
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
                                    :label="text('Rimuovi variante', 'Remove variant') + ' · ' + line.code"
                                />
                            </form>
                        </div>
                    </ConfigurationDetails>
                </Card>
            </li>
        </ul>
        <aside class="lg:sticky lg:top-32">
            <Card :title="text('Riepilogo', 'Summary')" icon="cart">
                <p v-if="quote.group_discount !== '0'" class="text-sm">
                    {{ text('Sconto quantità', 'Volume discount') }} {{ money(quote.group_discount) }}
                </p>
                <div class="grid gap-2">
                    <div class="flex items-start gap-2">
                        <form
                            id="apply-cart-coupon"
                            class="min-w-0 grow"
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
                        <Button
                            variant="secondary"
                            type="submit"
                            class="mt-6.5"
                            form="apply-cart-coupon"
                            :disabled="couponForm.processing || (enhanced && !couponForm.code)"
                            >{{ text('Applica', 'Apply') }}</Button
                        >
                        <form
                            v-if="quote.coupon_code"
                            class="mt-6.5"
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
                    <p v-if="quote.coupon_error" role="alert" class="text-sm text-red-700">{{ quote.coupon_error }}</p>
                </div>

                <Alert v-if="groups.some((group) => group.issue)" tone="warning">
                    {{
                        text(
                            'Il totale esclude gli articoli con errori, comprese tutte le varianti della stessa configurazione.',
                            'The total excludes items with errors, including all variants in the same configuration.',
                        )
                    }}
                </Alert>
                <dl class="grid gap-2 border-t border-zinc-200 pt-4 text-sm tabular-nums">
                    <div v-if="quote.coupon" class="flex justify-between gap-3 text-mare-800">
                        <dt>Coupon {{ quote.coupon.code }}</dt>
                        <dd>−{{ money(quote.coupon.discount) }}</dd>
                    </div>
                    <div class="flex justify-between gap-3">
                        <dt>{{ text('Imponibile', 'Subtotal before tax') }}</dt>
                        <dd>{{ money(quote.totals.net) }}</dd>
                    </div>
                    <div class="flex justify-between gap-3">
                        <dt>{{ text('IVA', 'VAT') }}</dt>
                        <dd>{{ money(quote.totals.tax) }}</dd>
                    </div>
                    <div
                        class="flex flex-wrap items-baseline justify-between gap-2 border-t border-zinc-200 pt-3 text-base font-semibold text-zinc-900"
                    >
                        <dt>{{ text('Totale', 'Total') }}</dt>
                        <dd class="wrap-anywhere text-xl">{{ money(quote.totals.gross) }}</dd>
                    </div>
                </dl>
                <ButtonLink
                    v-if="ready"
                    :href="path('/checkout?country=' + quote.country)"
                    class="min-h-12 w-full text-base"
                >
                    {{ text('Procedi all’acquisto', 'Proceed to checkout') }}
                </ButtonLink>
                <p v-else class="rounded-lg bg-zinc-50 px-3 py-2 text-sm">
                    {{
                        mergePending
                            ? text('Unisci i carrelli per proseguire.', 'Merge the carts to continue.')
                            : quote.coupon_error
                              ? text(
                                    'Rimuovi o cambia il coupon per proseguire.',
                                    'Remove or change the coupon to continue.',
                                )
                              : text(
                                    'Correggi gli articoli segnalati per proseguire.',
                                    'Fix the highlighted items to continue.',
                                )
                    }}
                </p>
                <DocumentDownload
                    v-if="ready && quote.lines.length"
                    :endpoint="path('/cart/document')"
                    :token="csrfToken"
                    :payload="{ version: documentVersion, country: quote.country, currency }"
                    filename="cart.pdf"
                    :disabled="
                        form.processing ||
                        couponForm.processing ||
                        quote.lines.some((l) => draftQuantities.quantities[l.id] !== l.quantity)
                    "
                >
                    {{ text('Scarica carrello PDF', 'Download cart PDF') }}
                </DocumentDownload>
                <p v-if="ready" class="text-center text-xs text-zinc-600">
                    {{ text('Consegna calcolata nel prossimo passaggio.', 'Shipping is calculated in the next step.') }}
                </p>
            </Card>
        </aside>
    </div>
</template>
