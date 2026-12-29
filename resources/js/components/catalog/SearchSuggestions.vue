<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';
import { Link } from '@inertiajs/vue3';
import { ref, watch } from 'vue';
import type { CatalogCard } from '../../types/catalog';
import { jsonRequest } from '../../types/requests';
import { useStoreLanguage } from '../../composables/storeLanguage';
import { useStoreMoney } from '../../composables/storeMoney';
import { bestTier } from './bestTier';
import PriceAmount from '../PriceAmount.vue';
import CatalogImage from './CatalogImage.vue';
import Icon from '../Icon.vue';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{ query: string }>();
const emit = defineEmits<{ choose: []; resolved: [term: string, found: boolean] }>();
const { path, text } = useStoreLanguage();
const { priceParts } = useStoreMoney();
const cards = ref<CatalogCard[]>([]);
watch(
    () => props.query,
    (value, _, cleanup) => {
        cards.value = [];
        const term = value.trim();
        if (Array.from(term).length < 3) return;
        const controller = new AbortController();
        const timer = window.setTimeout(async () => {
            try {
                const results = await jsonRequest<CatalogCard[]>(
                    path('/search-suggestions') + '?q=' + encodeURIComponent(term),
                    'get',
                    undefined,
                    controller.signal,
                );
                if (!controller.signal.aborted) {
                    cards.value = results;
                    emit('resolved', term, results.length > 0);
                }
            } catch {
                /* The full search form stays available. */
            }
        }, 280);
        cleanup(() => {
            window.clearTimeout(timer);
            controller.abort();
        });
    },
    { immediate: true },
);
function price(card: CatalogCard) {
    const offer = bestTier(card) ?? card;
    return priceParts(offer.net_cents, offer.price_cents);
}
</script>
<template>
    <nav
        v-if="cards.length"
        :aria-label="text('Prodotti suggeriti', 'Suggested products')"
        class="mx-auto max-h-[50dvh] max-w-storefront overflow-y-auto px-4 pb-2 sm:px-6"
    >
        <Link
            v-for="card in cards"
            :key="card.slug"
            :href="path('/products/' + card.slug)"
            class="flex items-center gap-3 border-t border-zinc-100 py-2 hover:bg-zinc-50 focus-visible:bg-zinc-100"
            @click="$emit('choose')"
        >
            <CatalogImage
                v-if="card.image"
                :url="card.image"
                :photo="card.photo"
                slot-size="preview"
                alt=""
                class="size-12 shrink-0 object-contain"
            />
            <Icon v-else name="image" class="size-12 shrink-0 text-zinc-400" />
            <span class="min-w-0 flex-1 text-sm"
                ><strong class="block truncate">{{ card.name }}</strong
                ><span class="text-zinc-600">{{ card.model }}</span></span
            >
            <span class="text-right text-sm"
                ><span v-if="card.configured || bestTier(card)" class="block text-xs text-zinc-600">{{
                    tr('from')
                }}</span
                ><PriceAmount :parts="price(card)" />
                <span v-if="bestTier(card)" class="block text-xs text-zinc-600"
                    >{{ bestTier(card)!.quantity }} {{ tr('pcs') }}</span
                >
            </span>
        </Link>
    </nav>
</template>
