<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import Icon from '../../../components/Icon.vue';
import FormSelect from '../../../components/FormSelect.vue';
import { money, type CatalogOption } from '../../../types/catalog';
import { thumbnail } from './photos';

type Offer = { price_cents: number; available: boolean; image: string };
type Variant = Offer & { sku: string; value_ids: number[] };
const props = defineProps<{
    product: Offer & {
        name: string;
        model: string;
        description: string;
        seo_title: string;
        seo_description: string;
    };
    gallery: string[];
    variants: Variant[];
    axes: CatalogOption[];
}>();
const selected = ref<string[]>([]);
const manualPhoto = ref('');
const variant = computed(() =>
    props.axes.length && props.axes.every((_, i) => selected.value[i])
        ? props.variants.find((v) => selected.value.every((value) => v.value_ids.includes(Number(value))))
        : undefined,
);
const basePhoto = computed(() => props.product.image || props.gallery[0] || '');
const photos = computed(() => [
    ...new Set([variant.value?.image || '', props.product.image, ...props.gallery].filter(Boolean)),
]);
const photo = computed(() => manualPhoto.value || variant.value?.image || basePhoto.value);
const price = computed(
    () =>
        variant.value?.price_cents ??
        (!props.axes.length
            ? props.product.price_cents
            : props.variants.length
              ? props.variants.reduce((min, v) => Math.min(min, v.price_cents), Infinity)
              : undefined),
);
const availability = computed(() => {
    if (props.axes.length && !variant.value)
        return props.variants.length ? 'Seleziona una variante' : 'Non disponibile';
    return (variant.value?.available ?? props.product.available) ? 'Disponibile' : 'Esaurito';
});
function choices(index: number) {
    const axis = props.axes[index]!;
    const candidates = props.variants.filter((v) =>
        selected.value.slice(0, index).every((value) => !value || v.value_ids.includes(Number(value))),
    );
    return [
        { value: '', label: 'Scegli ' + axis.name.toLowerCase() },
        ...(axis.values ?? [])
            .filter((opt) => candidates.some((v) => v.value_ids.includes(opt.id)))
            .map((opt) => ({ value: String(opt.id), label: opt.name })),
    ];
}
function choose(index: number, value: string) {
    selected.value = selected.value.slice(0, index);
    selected.value[index] = value;
    manualPhoto.value = '';
}
</script>
<template>
    <Head :title="product.seo_title || product.name"
        ><meta v-if="product.seo_description" name="description" :content="product.seo_description"
    /></Head>
    <Link href="/products" class="w-fit text-sm font-medium text-brand-800 hover:underline">← Tutti i prodotti</Link>
    <div class="grid items-start gap-8 md:grid-cols-[minmax(0,1.15fr)_minmax(0,1fr)] lg:gap-14">
        <section class="grid min-w-0 gap-3" aria-label="Galleria del prodotto">
            <div
                class="grid aspect-[4/3] place-items-center overflow-hidden rounded-2xl border border-sabbia-400/50 bg-white"
            >
                <img v-if="photo" :src="photo" :alt="product.name" class="size-full object-contain" />
                <div v-else class="grid justify-items-center gap-2 text-sm text-zinc-500">
                    <Icon name="image" />Immagine non disponibile
                </div>
            </div>
            <nav v-if="photos.length" class="flex flex-wrap gap-2" aria-label="Immagini prodotto">
                <button
                    v-for="(url, i) in photos"
                    :key="url"
                    type="button"
                    class="size-16 overflow-hidden rounded-lg border bg-white sm:size-20"
                    :class="
                        url === photo
                            ? 'border-brand-700 ring-2 ring-brand-700'
                            : 'border-zinc-200 hover:border-brand-500'
                    "
                    :aria-label="'Mostra foto ' + (i + 1) + ' di ' + photos.length"
                    :aria-pressed="url === photo"
                    @click="manualPhoto = url"
                >
                    <img :src="thumbnail(url)" alt="" class="size-full object-contain" loading="lazy" />
                </button>
            </nav>
        </section>
        <section class="grid min-w-0 gap-6">
            <header class="grid gap-2">
                <p class="text-sm text-zinc-600">Modello {{ product.model }}</p>
                <h1 class="text-3xl font-semibold tracking-tight text-zinc-900 sm:text-4xl">{{ product.name }}</h1>
            </header>
            <div
                class="flex flex-wrap items-baseline justify-between gap-3 border-y border-zinc-200 py-4"
                aria-live="polite"
            >
                <p v-if="price !== undefined" class="text-2xl font-semibold text-zinc-900">
                    <span v-if="axes.length && !variant" class="text-sm font-normal">Da </span>{{ money(price) }}
                </p>
                <p class="text-sm">{{ availability }}</p>
            </div>
            <div v-if="axes.length && variants.length" class="grid gap-4">
                <FormSelect
                    v-for="(axis, index) in axes"
                    :id="'option-' + axis.id"
                    :key="axis.id"
                    :label="axis.name"
                    :options="choices(index)"
                    :model-value="selected[index] || ''"
                    :disabled="index > 0 && !selected[index - 1]"
                    @update:model-value="choose(index, $event || '')"
                />
                <p v-if="variant" class="text-sm" aria-live="polite">SKU {{ variant.sku }}</p>
            </div>
            <div v-if="product.description" class="grid gap-2">
                <h2 class="font-semibold text-zinc-900">Descrizione</h2>
                <p class="whitespace-pre-line">{{ product.description }}</p>
            </div>
        </section>
    </div>
</template>
