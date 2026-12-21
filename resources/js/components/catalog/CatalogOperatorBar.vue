<script setup lang="ts">
import { usePage } from '@inertiajs/vue3';
import { computed } from 'vue';
import Icon from '../Icon.vue';
import { useStoreLanguage } from '../../composables/storeLanguage';

defineProps<{ operator: { name: string; panel: string; canEdit: boolean } }>();
const { text } = useStoreLanguage();
const page = usePage<{
    product?: { id: number; model: string; image?: string; description?: string };
    gallery?: string[];
    variants?: { image?: string }[];
}>();
const product = computed(() => (page.component === 'Shop/Products/Show' ? page.props.product : undefined));
const photos = computed(
    () =>
        new Set(
            [
                product.value?.image,
                ...(page.props.gallery ?? []),
                ...(page.props.variants ?? []).map((v) => v.image),
            ].filter(Boolean),
        ).size,
);
</script>

<template>
    <nav :aria-label="text('Catalogo centrale', 'Central catalogue')" class="bg-slate-950 text-white print:hidden">
        <div class="mx-auto flex max-w-storefront flex-wrap items-center gap-x-4 gap-y-2 px-4 py-2 text-sm sm:px-6">
            <div class="flex items-center gap-2 font-semibold">
                <Icon name="box" class="text-teal-300" />
                {{ text('Catalogo centrale', 'Central catalogue') }}
                <span
                    class="hidden max-w-48 truncate border-l border-white/25 pl-3 font-normal text-slate-300 md:inline"
                    >{{ operator.name }}</span
                >
            </div>
            <a
                :href="operator.panel"
                class="ml-auto flex items-center gap-1.5 hover:underline"
                target="_blank"
                rel="noopener noreferrer"
            >
                <Icon name="dashboard" />{{ text('Pannello', 'Dashboard') }}
            </a>
            <a
                :href="operator.panel + '/catalog/products'"
                target="_blank"
                rel="noopener noreferrer"
                class="hover:underline"
                >{{ text('Gestisci prodotti', 'Manage products') }}</a
            >
            <template v-if="product">
                <details :key="product.id" class="relative">
                    <summary class="cursor-pointer hover:underline">{{ text('Verifica dati', 'Check data') }}</summary>
                    <dl
                        class="absolute right-0 top-full z-50 mt-2 grid w-64 max-w-[85vw] grid-cols-[1fr_auto] gap-3 rounded-xl border border-slate-200 bg-white p-4 text-slate-900 shadow-xl max-sm:fixed max-sm:inset-x-4 max-sm:top-28 max-sm:mx-auto"
                    >
                        <dt>{{ text('Codice', 'Code') }}</dt>
                        <dd class="max-w-32 font-semibold wrap-anywhere">{{ product.model || '—' }}</dd>
                        <dt>{{ text('Immagini', 'Images') }}</dt>
                        <dd :class="!photos && 'text-amber-800'">{{ photos }}</dd>
                        <dt>{{ text('Varianti', 'Variants') }}</dt>
                        <dd>{{ page.props.variants?.length ?? 0 }}</dd>
                        <dt>{{ text('Descrizione', 'Description') }}</dt>
                        <dd>
                            {{ product.description?.trim() ? text('Presente', 'Present') : text('Assente', 'Missing') }}
                        </dd>
                    </dl>
                </details>
                <a
                    :href="operator.panel + '/catalog/products/' + product.id"
                    target="_blank"
                    rel="noopener noreferrer"
                    class="flex items-center gap-2 rounded-lg bg-teal-200 px-3 py-1.5 font-semibold text-slate-950 hover:bg-teal-100"
                >
                    <Icon :name="operator.canEdit ? 'pencil' : 'external'" />
                    {{
                        operator.canEdit
                            ? text('Modifica prodotto', 'Edit product')
                            : text('Apri scheda', 'View record')
                    }}
                </a>
            </template>
        </div>
    </nav>
</template>
