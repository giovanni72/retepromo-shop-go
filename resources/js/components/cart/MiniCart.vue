<script setup lang="ts">
import CartRemoveButton from './CartRemoveButton.vue';
import ConfigurationDetails from './ConfigurationDetails.vue';
import { Link, router, useHttp, usePage } from '@inertiajs/vue3';
import { computed, nextTick, ref, shallowRef, useId, useTemplateRef, watch } from 'vue';

import Button from '../Button.vue';
import CatalogImage from '../catalog/CatalogImage.vue';
import Icon from '../Icon.vue';
import { useStoreLanguage } from '../../composables/storeLanguage';
import PriceAmount from '../../components/PriceAmount.vue';
import { useStoreMoney } from '../../composables/storeMoney';
import { groupCartLines, cartProductPath, type CartLine, type CartQuote } from '../../types/cart';

type Summary = {
    quote: CartQuote;
    quantity: number;
    revision: number;
    canCheckout: boolean;
    mergePending: boolean;
};

const page = usePage<{
    tariff?: { country: string };
    quote?: { country?: string; cart?: { country: string } };
}>();
const { path, text, locale } = useStoreLanguage();
const { money, priceParts } = useStoreMoney();
const summary = shallowRef<Summary>();
const dialog = useTemplateRef<HTMLDialogElement>('dialog');
const trigger = useTemplateRef<HTMLAnchorElement>('trigger');
const dialogId = useId();
const opened = ref(false);
const error = ref('');
const removing = ref<number>();
const reader = useHttp<Record<string, never>, Summary>({});
const removal = useHttp<{ country: string; revision: number }, Summary>({
    country: '',
    revision: 0,
});
const lineCount = computed(() => page.props.cartLineCount ?? 0);
function lineDescription(count: number) {
    return count === 1
        ? text('1 riga nel carrello', '1 cart line')
        : text(`${count} righe nel carrello`, `${count} cart lines`);
}
const groups = computed(() => groupCartLines(summary.value?.quote.lines ?? []));
const changedPrices = computed(() => new Set(summary.value?.quote.changed_price_ids));
const country = computed(
    () => page.props.quote?.cart?.country || page.props.quote?.country || page.props.tariff?.country || '',
);
const cartHref = computed(() => {
    const quotedCountry = opened.value ? summary.value?.quote.country : undefined;
    return destination('/cart', quotedCountry || country.value);
});
let changed = false;

function destination(route: string, value: string) {
    return path(route + (value ? '?country=' + encodeURIComponent(value) : ''));
}

function receive(value: Summary) {
    summary.value = value;
    const cartLineCount = groups.value.length;
    if (value.quantity === page.props.cartQuantity && cartLineCount === lineCount.value) return;
    router.replace({
        props: (current) => ({ ...current, cartQuantity: value.quantity, cartLineCount }),
        preserveState: true,
        preserveScroll: true,
        preserveFlash: true,
    });
}

function name(line: CartLine) {
    return locale.value === 'en' ? line.name_en || line.name : line.name;
}

async function load() {
    if (reader.processing) return;
    error.value = '';
    const query = new URLSearchParams({ view: 'minicart', country: country.value });
    try {
        receive(await reader.get(path('/cart?' + query)));
    } catch {
        error.value = text('Impossibile caricare il carrello.', 'Unable to load the cart.');
    }
}

function open(event: MouseEvent) {
    if (
        event.button !== 0 ||
        event.altKey ||
        event.ctrlKey ||
        event.metaKey ||
        event.shiftKey ||
        !dialog.value?.showModal
    )
        return;
    event.preventDefault();
    if (opened.value) return;
    dialog.value.showModal();
    opened.value = true;
    if (removing.value === undefined) {
        summary.value = undefined;
        void load();
    }
}

function refreshPage() {
    if (!changed || opened.value || removing.value !== undefined) return;
    changed = false;
    if (page.component === 'Shop/Cart/Checkout') {
        router.replaceProp('reviewToken', undefined);
        router.reload();
    } else if (page.component === 'Shop/Cart/Index') {
        router.reload({ only: ['quote', 'revision', 'mergePending', 'pendingGuest', 'cartQuantity', 'cartLineCount'] });
    } else if (page.component === 'Shop/Products/Show') {
        router.reload({ only: ['quantityLimits', 'configurator', 'cartQuantity', 'cartLineCount'] });
    }
}

function close() {
    dialog.value?.close();
}

function leave() {
    changed = false;
    close();
}

function closed() {
    opened.value = false;
    trigger.value?.focus({ preventScroll: true });
    refreshPage();
}

function keepFocus(event: KeyboardEvent) {
    const controls = dialog.value?.querySelectorAll<HTMLElement>('a[href], button:not(:disabled)');
    if (!controls?.length) return;
    const first = controls[0];
    const last = controls[controls.length - 1];
    if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last?.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first?.focus();
    }
}

watch(
    () => page.url,
    () => {
        reader.cancel();
        close();
    },
);

async function remove(line: CartLine, index: number) {
    if (!summary.value || removing.value !== undefined) return;
    removing.value = line.id;
    error.value = '';
    removal.country = summary.value.quote.country;
    removal.revision = summary.value.revision;
    try {
        receive(await removal.delete(path('/cart/items/' + line.id + '?view=minicart&configuration=true')));
    } catch {
        const message =
            removal.errors.revision || text('Impossibile rimuovere l’articolo.', 'Unable to remove the item.');
        await load();
        error.value = message;
    } finally {
        changed = true;
        removing.value = undefined;
        await nextTick();
        if (opened.value) {
            const buttons = dialog.value?.querySelectorAll<HTMLButtonElement>('[data-remove-line]');
            const target = buttons?.[Math.min(index, buttons.length - 1)];
            (target ?? dialog.value?.querySelector<HTMLButtonElement>('[autofocus]'))?.focus();
        }
        refreshPage();
    }
}
</script>

<template>
    <a
        ref="trigger"
        :href="cartHref"
        :aria-label="text('Carrello', 'Shopping cart')"
        :aria-description="lineCount ? lineDescription(lineCount) : undefined"
        aria-haspopup="dialog"
        :aria-controls="dialogId"
        :aria-expanded="opened"
        class="inline-flex min-h-11 min-w-11 shrink-0 items-center justify-center gap-0.5 rounded-xl px-1.5 text-zinc-900 transition-colors hover:bg-brand-50 hover:text-brand-800 focus-visible:outline-2 focus-visible:outline-brand-800 sm:ml-1"
        @click="open"
    >
        <Icon name="shopping-cart" class="size-6! stroke-[1.8]" />
        <span
            v-if="lineCount"
            aria-hidden="true"
            class="grid min-h-5.5 min-w-5.5 -translate-y-1 place-items-center rounded-full bg-brand-800 px-1.5 text-xs leading-none font-bold text-white tabular-nums"
            >{{ lineCount }}</span
        >
    </a>
    <dialog
        :id="dialogId"
        ref="dialog"
        :aria-labelledby="dialogId + '-title'"
        class="fixed inset-x-0 top-auto bottom-0 m-0 max-h-[92dvh] w-full max-w-none overflow-hidden rounded-t-2xl bg-white text-zinc-800 shadow-2xl backdrop:bg-zinc-950/45 sm:inset-y-0 sm:right-0 sm:left-auto sm:max-h-none sm:max-w-md sm:rounded-none"
        @close="closed"
        @click.self="close"
        @keydown.tab="keepFocus"
    >
        <div class="flex max-h-[92dvh] flex-col sm:h-dvh sm:max-h-none">
            <header class="flex items-center justify-between gap-4 border-b border-zinc-200 p-4 sm:px-6">
                <h2 :id="dialogId + '-title'" class="store-display text-xl font-semibold text-zinc-900">
                    {{ text('Il tuo carrello', 'Your cart') }}
                </h2>
                <Button
                    variant="sabbia"
                    icon="close"
                    autofocus
                    :aria-label="text('Chiudi carrello', 'Close cart')"
                    @click="close"
                />
            </header>
            <div
                class="grow overflow-y-auto overscroll-contain px-4 py-4 sm:px-6"
                :aria-busy="reader.processing || removal.processing"
            >
                <p v-if="summary" class="sr-only" role="status">
                    {{ lineDescription(groups.length) }}
                </p>
                <p v-if="error" role="alert" class="rounded-lg bg-red-50 p-3 text-sm text-red-800">
                    {{ error }}
                </p>
                <Button v-if="error && !summary" variant="sabbia" class="mt-3" @click="load">
                    {{ text('Riprova', 'Retry') }}
                </Button>
                <p v-else-if="!summary" role="status" class="text-sm text-zinc-600">
                    {{ text('Caricamento…', 'Loading…') }}
                </p>
                <template v-if="summary">
                    <p v-if="summary.mergePending" class="mb-3 text-sm text-red-800" role="status">
                        {{
                            text(
                                'Completa l’unione dei carrelli prima di proseguire.',
                                'Finish merging the carts before continuing.',
                            )
                        }}
                    </p>
                    <p v-if="summary.quote.coupon_error" class="mb-3 text-sm text-red-800">
                        {{ summary.quote.coupon_error }}
                    </p>
                    <p v-if="!summary.quote.lines.length" class="py-3 text-sm text-zinc-600">
                        {{ text('Il tuo carrello è vuoto.', 'Your cart is empty.') }}
                    </p>
                    <ul v-else class="divide-y divide-zinc-200">
                        <li
                            v-for="({ first: line, ...group }, index) in groups"
                            :key="line.id"
                            class="grid grid-cols-[3.5rem_minmax(0,1fr)_auto] items-start gap-3 py-3 first:pt-1"
                        >
                            <span
                                class="grid size-14 place-items-center overflow-hidden rounded-md border border-zinc-200 bg-zinc-50 text-zinc-400"
                            >
                                <CatalogImage
                                    v-if="group.image || line.image"
                                    :url="group.image || line.image!"
                                    slot-size="preview"
                                    alt=""
                                    class="size-full object-contain"
                                />
                                <Icon v-else name="image" />
                            </span>
                            <div class="grid min-w-0 gap-1">
                                <Link
                                    v-if="line.slug"
                                    :href="path(cartProductPath(line, summary.quote.country))"
                                    class="break-words font-semibold leading-tight text-brand-800 hover:underline"
                                    @start="leave"
                                    >{{ name(line) }}</Link
                                >
                                <p v-else class="break-words font-semibold leading-tight">{{ name(line) }}</p>
                                <p class="break-words text-xs text-zinc-600">
                                    {{ group.code }} · {{ text('Qtà', 'Qty') }} {{ group.quantity }}
                                </p>
                                <p v-if="group.unit !== null" class="text-xs">
                                    <PriceAmount :parts="priceParts(group.unitNet!, group.unit)" /> /
                                    {{ text('pz', 'pc') }}
                                </p>
                                <ConfigurationDetails :members="group.members" />
                                <p v-if="group.issue" class="text-xs text-red-800">{{ group.issue }}</p>
                                <p
                                    v-if="group.members.some(({ line: member }) => changedPrices.has(member.id))"
                                    class="text-xs font-medium text-cielo-900"
                                >
                                    {{ text('Prezzo o IVA aggiornati', 'Price or VAT updated') }}
                                </p>
                            </div>
                            <div class="grid justify-items-end gap-1 text-right">
                                <p
                                    v-if="group.gross !== null"
                                    class="whitespace-nowrap text-sm font-semibold tabular-nums"
                                >
                                    <PriceAmount :parts="priceParts(group.net!, group.gross)" />
                                </p>
                                <CartRemoveButton
                                    type="button"
                                    data-remove-line
                                    :busy="removing === line.id"
                                    :disabled="removing !== undefined"
                                    :label="
                                        text(
                                            `Rimuovi ${name(line)} · ${group.code}`,
                                            `Remove ${name(line)} · ${group.code}`,
                                        )
                                    "
                                    @click="remove(line, index)"
                                />
                            </div>
                        </li>
                    </ul>
                </template>
            </div>
            <footer class="grid shrink-0 gap-4 border-t border-zinc-200 bg-white px-4 py-4 sm:px-6">
                <dl v-if="summary?.quote.lines.length" class="grid gap-1 text-sm tabular-nums">
                    <div class="flex justify-between gap-3 text-zinc-600">
                        <dt>{{ text('IVA inclusa', 'VAT included') }}</dt>
                        <dd>{{ money(summary.quote.totals.tax) }}</dd>
                    </div>
                    <div class="flex justify-between gap-3 font-semibold text-zinc-900">
                        <dt>{{ text('Subtotale articoli', 'Item subtotal') }}</dt>
                        <dd>{{ money(summary.quote.totals.gross) }}</dd>
                    </div>
                </dl>
                <div class="flex flex-wrap gap-2">
                    <Link
                        :href="cartHref"
                        class="inline-flex min-h-11 flex-1 items-center justify-center rounded-lg border border-zinc-300 px-3 text-center text-sm font-semibold text-zinc-800 hover:bg-zinc-100"
                        @start="leave"
                    >
                        {{ text('Apri carrello', 'View cart') }}
                    </Link>
                    <Link
                        v-if="summary?.canCheckout && removing === undefined"
                        :href="destination('/checkout', summary.quote.country)"
                        class="inline-flex min-h-11 flex-1 items-center justify-center rounded-lg bg-mare-600 px-3 text-center text-sm font-semibold text-white hover:bg-mare-800"
                        @start="leave"
                        >{{ text('Vai al checkout', 'Continue to checkout') }}</Link
                    >
                </div>
            </footer>
        </div>
    </dialog>
</template>
