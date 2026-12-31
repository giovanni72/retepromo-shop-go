<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';
import { Link } from '@inertiajs/vue3';
import { ref, watch } from 'vue';
import type { CardColor, CatalogCard } from '../../types/catalog';
import { jsonRequest } from '../../types/requests';
import { useStoreLanguage } from '../../composables/storeLanguage';
import { useStoreMoney } from '../../composables/storeMoney';
import { bestTier } from './bestTier';
import PriceAmount from '../PriceAmount.vue';
import CatalogImage from './CatalogImage.vue';
import ColorSwatch from './ColorSwatch.vue';
import { searchHighlights } from './headerSearch';
import Icon from '../Icon.vue';

const tr = useInterfaceLanguage(messagesIT);
type SuggestedProduct = Pick<
    CatalogCard,
    'name' | 'model' | 'slug' | 'image' | 'configured' | 'net_cents' | 'price_cents' | 'tiers'
> & {
    photo: CatalogCard['photo'] | null;
    colors?: Pick<CardColor, 'value_id' | 'name' | 'swatch'>[];
    color_count?: number;
};
type Panel = {
    products: SuggestedProduct[];
    categories: { name: string; slug: string; total: number; query: string }[];
    phrases: string[];
    total: number;
    correction: string;
};
const props = defineProps<{ query: string; recent: string[] }>();
const emit = defineEmits<{ choose: []; clear: []; run: [term: string]; resolved: [term: string, found: boolean] }>();
const { path, choice } = useStoreLanguage();
const { priceParts } = useStoreMoney();
const panel = ref<Panel>();
const busy = ref(false);
watch(
    () => props.query,
    (value, _, cleanup) => {
        panel.value = undefined;
        busy.value = false;
        const term = value.trim();
        if (Array.from(term).length < 3) return;
        const controller = new AbortController();
        const timer = window.setTimeout(async () => {
            try {
                busy.value = true;
                const results = await jsonRequest<Panel>(
                    path('/search-suggestions') + '?panel=true&q=' + encodeURIComponent(term),
                    'get',
                    undefined,
                    controller.signal,
                );
                if (!controller.signal.aborted) {
                    panel.value = results;
                    emit('resolved', term, results.products.length > 0);
                }
            } catch {
                /* The full search form stays available. */
            } finally {
                if (!controller.signal.aborted) busy.value = false;
            }
        }, 280);
        cleanup(() => {
            window.clearTimeout(timer);
            controller.abort();
        });
    },
    { immediate: true },
);
function price(card: SuggestedProduct) {
    const offer = bestTier(card) ?? card;
    return priceParts(offer.net_cents, offer.price_cents);
}
</script>
<template>
    <div class="mx-auto max-w-storefront px-4 sm:px-6" aria-live="polite" :aria-busy="busy">
        <div v-if="busy" class="h-0.5 animate-pulse bg-brand-200"></div>
        <section v-else-if="!query.trim() && recent.length" class="pb-4">
            <div class="mb-2 flex items-center justify-between gap-2 text-sm">
                <h3 class="font-semibold text-zinc-900">{{ tr('Recent searches') }}</h3>
                <button type="button" class="px-2 py-1 text-brand-800 hover:underline" @click="emit('clear')">
                    {{ tr('Clear') }}
                </button>
            </div>
            <div class="flex max-h-[28dvh] flex-wrap gap-2 overflow-auto">
                <button
                    v-for="term in recent"
                    :key="term"
                    data-search-choice
                    type="button"
                    class="flex min-h-10 max-w-full items-center gap-2 rounded-full bg-zinc-100 px-4 text-sm hover:bg-brand-50 focus-visible:outline-brand-600"
                    @click="emit('run', term)"
                >
                    <Icon name="history" size="sm" /><span class="truncate">{{ term }}</span>
                </button>
            </div>
        </section>
        <nav
            v-else-if="panel"
            :aria-label="tr('Suggested products')"
            class="flex max-h-[min(60dvh,32rem)] flex-col border-t border-zinc-200"
        >
            <div
                class="grid min-h-0 gap-4 overflow-y-auto overscroll-contain py-3 md:grid-cols-[minmax(0,1fr)_minmax(0,2fr)] md:gap-8"
            >
                <aside class="min-w-0 space-y-3 md:border-e md:border-zinc-200 md:pe-5">
                    <button
                        v-if="panel.correction"
                        type="button"
                        data-search-choice
                        class="block text-start text-sm text-brand-800 hover:underline"
                        @click="emit('run', panel.correction)"
                    >
                        {{ tr('Did you mean') }} <strong class="wrap-anywhere">{{ panel.correction }}</strong>?
                    </button>
                    <div v-if="panel.phrases.length">
                        <h3 class="mb-1 text-xs font-semibold tracking-wide text-zinc-500 uppercase">
                            {{ tr('Search suggestions') }}
                        </h3>
                        <div class="flex gap-2 overflow-x-auto py-1 md:grid md:gap-0">
                            <button
                                v-for="phrase in panel.phrases"
                                :key="phrase"
                                data-search-choice
                                type="button"
                                class="flex min-h-10 max-w-full shrink-0 items-center gap-2 rounded-lg bg-zinc-50 px-3 text-start text-sm hover:bg-brand-50 focus-visible:bg-brand-50 md:bg-transparent"
                                @click="emit('run', phrase)"
                            >
                                <Icon name="search" size="sm" class="shrink-0 text-brand-700" /><span
                                    class="truncate"
                                    >{{ phrase }}</span
                                >
                            </button>
                        </div>
                    </div>
                    <div v-if="panel.categories.length">
                        <h3 class="mb-1 text-xs font-semibold tracking-wide text-zinc-500 uppercase">
                            {{ tr('Categories') }}
                        </h3>
                        <div class="flex gap-2 overflow-x-auto py-1 md:grid md:gap-0">
                            <Link
                                v-for="item in panel.categories"
                                :key="item.slug"
                                data-search-choice
                                :href="path('/catalog/' + encodeURIComponent(item.slug)) + item.query"
                                class="flex min-h-10 max-w-full shrink-0 items-center justify-between gap-3 rounded-lg bg-brand-50 px-3 text-sm text-brand-800 hover:bg-brand-200 focus-visible:bg-brand-200 md:bg-transparent"
                                @click="emit('choose')"
                            >
                                <span class="truncate">{{ item.name }}</span
                                ><span class="text-xs tabular-nums text-brand-800">{{ item.total }}</span>
                            </Link>
                        </div>
                    </div>
                </aside>
                <section v-if="panel.products.length" class="min-w-0">
                    <h3 class="mb-1 text-xs font-semibold tracking-wide text-zinc-500 uppercase">
                        {{ tr('Suggested products') }}
                    </h3>
                    <Link
                        v-for="card in panel.products"
                        :key="card.slug"
                        data-search-choice
                        :href="path('/products/' + card.slug)"
                        class="flex min-h-16 items-center gap-2 sm:gap-3 rounded-lg px-1 py-2 hover:bg-zinc-50 focus-visible:bg-brand-50 sm:px-3"
                        @click="emit('choose')"
                    >
                        <span
                            class="grid size-9 sm:size-12 shrink-0 place-items-center overflow-hidden rounded-lg bg-zinc-50 ring-1 ring-zinc-200/60 ring-inset"
                        >
                            <CatalogImage
                                v-if="card.image"
                                :url="card.image"
                                :photo="card.photo ?? undefined"
                                slot-size="preview"
                                alt=""
                                class="size-9 sm:size-12 object-contain"
                            />
                            <Icon v-else name="image" class="size-6 text-zinc-400" />
                        </span>
                        <span class="min-w-0 flex-1 text-sm">
                            <strong class="line-clamp-2 text-zinc-900 wrap-anywhere sm:line-clamp-1">
                                <template v-for="(part, i) in searchHighlights(card.name, query)" :key="i"
                                    ><mark v-if="i % 2" class="bg-brand-200 text-brand-800">{{ part }}</mark
                                    ><template v-else>{{ part }}</template></template
                                >
                            </strong>
                            <span class="flex flex-wrap items-center gap-x-3 gap-y-1">
                                <span class="truncate text-xs text-zinc-500">{{ card.model }}</span>
                                <span v-if="card.colors?.length" class="flex items-center gap-1">
                                    <span
                                        v-for="color in card.colors.slice(0, 5)"
                                        :key="color.value_id"
                                        :title="color.name"
                                        class="flex"
                                        ><ColorSwatch size="sm" :swatch="color.swatch"
                                    /></span>
                                    <span v-if="card.color_count && card.color_count > 5" class="text-xs text-zinc-500"
                                        >+{{ card.color_count - 5 }}</span
                                    >
                                </span>
                            </span>
                        </span>
                        <span class="max-w-20 text-end text-sm font-semibold text-zinc-900 sm:max-w-none">
                            <span
                                v-if="card.configured || bestTier(card)"
                                class="block text-xs font-normal text-zinc-600"
                                >{{ tr('from') }}</span
                            >
                            <PriceAmount :parts="price(card)" />
                            <span v-if="bestTier(card)" class="block text-xs font-normal text-zinc-600"
                                >{{ bestTier(card)!.quantity }} {{ tr('pcs') }}</span
                            >
                        </span>
                    </Link>
                </section>
                <section v-else class="grid content-center justify-items-start gap-1 pb-3 text-sm" role="status">
                    <strong>{{ tr('No products match your search.') }}</strong>
                    <p>{{ tr('Try another term or browse the catalogue.') }}</p>
                    <Link
                        data-search-choice
                        class="py-2 font-semibold text-brand-800 hover:underline"
                        :href="path('/products')"
                        @click="emit('choose')"
                        >{{ tr('See all products') }}</Link
                    >
                </section>
            </div>
            <button
                v-if="panel.total"
                data-search-choice
                type="button"
                class="flex w-full shrink-0 items-center justify-between gap-3 border-t border-zinc-200 py-3 text-sm font-semibold text-brand-800 hover:underline focus-visible:bg-brand-50"
                @click="emit('run', query)"
            >
                <span>{{ tr('See all results') }}</span>
                <span class="flex items-center gap-2"
                    >{{ choice(':count products', panel.total) }} <Icon name="arrow-right" size="sm"
                /></span>
            </button>
        </nav>
    </div>
</template>
