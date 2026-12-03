<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';
import Icon from '../../../components/Icon.vue';
import type { Page } from '../../../types/catalog';
import { thumbnail } from './photos';
defineProps<{ products: Page<{ slug: string; name: string; image: string }> }>();
</script>
<template>
    <Head title="Prodotti" />
    <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">Prodotti</h1>
    <ul v-if="products.data.length" class="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-4">
        <li v-for="product in products.data" :key="product.slug">
            <Link
                :href="'/products/' + product.slug"
                class="group grid h-full overflow-hidden rounded-xl border border-zinc-200 bg-white hover:border-brand-600"
            >
                <div class="grid aspect-[4/3] place-items-center bg-sabbia-100">
                    <img
                        v-if="product.image"
                        :src="thumbnail(product.image)"
                        alt=""
                        class="h-full w-full object-contain"
                        loading="lazy"
                    />
                    <Icon v-else name="image" class="text-sabbia-700" />
                </div>
                <span class="px-4 py-3 font-semibold text-zinc-900 group-hover:underline">{{ product.name }}</span>
            </Link>
        </li>
    </ul>
    <p v-else>Nessun prodotto disponibile.</p>
    <nav v-if="products.last_page > 1" aria-label="Pagine del catalogo" class="flex items-center gap-4">
        <Link v-if="products.prev_page_url" :href="products.prev_page_url">Precedente</Link> Pagina
        {{ products.current_page }} di {{ products.last_page }}
        <Link v-if="products.next_page_url" :href="products.next_page_url">Successiva</Link>
    </nav>
</template>
