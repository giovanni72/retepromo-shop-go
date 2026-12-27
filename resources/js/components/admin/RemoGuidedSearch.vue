<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import { guidedFilters, guidedParams } from '../../types/adminRemo';
import type { Choice } from '../../types/catalog';
import Icon from '../Icon.vue';

const props = defineProps<{
    source: string;
    references: { categories: Choice[]; brands: Choice[]; printCodes?: Choice[] };
    total?: number;
    busy: boolean;
}>();
const emit = defineEmits<{ preview: [query: string]; search: [query: string, label: string]; back: [] }>();
const tr = useInterfaceLanguage({});
const form = ref(guidedFilters(props.source));
const query = computed(() => guidedParams(props.source, form.value));
const advanced = ref(
    Boolean(form.value.price || form.value.stock || form.value.model || form.value.modified_date || form.value.type),
);
const operators = [
    ['', '='],
    ['gte', '≥'],
    ['lte', '≤'],
    ['gt', '>'],
    ['lt', '<'],
];
watch(query, (q) => emit('preview', q), { immediate: true });
function submit() {
    if (props.busy || props.total === undefined) return;
    const f = form.value;
    const name = (list: Choice[] | undefined, value: string) => list?.find((c) => c.id === Number(value))?.name;
    const label = [
        tr('Cerca prodotti', 'Search products'),
        f.q,
        f.model,
        name(props.references.brands, f.brand_id),
        name(props.references.categories, f.category_id),
        name(props.references.printCodes, f.print_code_id),
        f.category_id === '-1' && tr('Senza categoria', 'Uncategorised'),
        f.print_code_id === '-1' && tr('Senza codice stampa', 'Missing print code'),
        f.status === 'draft' && tr('Solo bozze', 'Drafts only'),
        f.depleted && tr('Esauriti', 'Out of stock'),
        f.missing_image && tr('Senza immagine', 'Missing image'),
    ]
        .filter(Boolean)
        .join(' · ');
    emit('search', query.value, Array.from(label.replace(/\s+/g, ' ')).slice(0, 280).join(''));
}
</script>
<template>
    <form class="guided grid grid-cols-2 gap-2.5 px-1 pb-1 text-xs" :inert="busy" @submit.prevent="submit">
        <div class="col-span-2 flex items-center justify-between gap-2">
            <button
                class="inline-flex items-center gap-2 font-semibold text-mare-800"
                type="button"
                @click="emit('back')"
            >
                <Icon name="arrow-left" size="sm" />{{ tr('Cerca prodotti', 'Search products') }}
            </button>
            <span class="text-zinc-600 tabular-nums" aria-live="polite">{{
                total === undefined ? '…' : tr('Risultati · :n', 'Results · :n', { n: total })
            }}</span>
        </div>
        <label class="col-span-2"
            >{{ tr('Nome, codice o SKU', 'Name, model or SKU')
            }}<input type="search" v-model="form.q" maxlength="120" autocomplete="off"
        /></label>
        <label
            >{{ tr('Marchio', 'Brand')
            }}<select v-model="form.brand_id">
                <option value="">{{ tr('Tutte', 'All') }}</option>
                <option v-for="b in references.brands" :key="b.id" :value="String(b.id)">{{ b.name }}</option>
            </select></label
        >
        <label
            >{{ tr('Stato', 'Status')
            }}<select v-model="form.status">
                <option value="">{{ tr('Tutti', 'All items') }}</option>
                <option value="draft">{{ tr('Solo bozze', 'Drafts only') }}</option>
                <option value="published">{{ tr('Pubblicati', 'Published products') }}</option>
            </select></label
        >
        <label :class="!references.printCodes && 'col-span-2'"
            >{{ tr('Categoria', 'Category')
            }}<select v-model="form.category_id">
                <option value="">{{ tr('Tutte', 'All') }}</option>
                <option value="-1">{{ tr('Senza categoria', 'Uncategorised') }}</option>
                <option v-for="c in references.categories" :key="c.id" :value="String(c.id)">
                    {{ c.path || c.name }}
                </option>
            </select></label
        >
        <label v-if="references.printCodes"
            >{{ tr('Codice stampa', 'Print code')
            }}<select v-model="form.print_code_id">
                <option value="">{{ tr('Tutti', 'All items') }}</option>
                <option value="-1">{{ tr('Senza codice stampa', 'Missing print code') }}</option>
                <option v-for="c in references.printCodes" :key="c.id" :value="String(c.id)">{{ c.name }}</option>
            </select></label
        >
        <div class="col-span-2 flex flex-wrap gap-3">
            <label
                ><input type="checkbox" v-model="form.include_description" />
                {{ tr('Includi descrizione', 'Include description') }}</label
            >
            <label
                ><input type="checkbox" v-model="form.missing_image" />
                {{ tr('Senza immagine', 'Missing image') }}</label
            >
            <label><input type="checkbox" v-model="form.depleted" /> {{ tr('Esauriti', 'Out of stock') }}</label>
        </div>
        <button
            type="button"
            class="col-span-2 flex items-center gap-1 font-semibold text-mare-800"
            :aria-expanded="advanced"
            @click="advanced = !advanced"
        >
            {{ tr('Altri filtri', 'More filters')
            }}<Icon name="chevron-down" size="sm" :class="advanced && 'rotate-180'" />
        </button>
        <template v-if="advanced">
            <label
                >{{ tr('Tipologia', 'Product type')
                }}<select v-model="form.type">
                    <option value="">{{ tr('Tutti', 'All items') }}</option>
                    <option value="simple">{{ tr('Semplice', 'Simple') }}</option>
                    <option value="variable">{{ tr('Con varianti', 'With variants') }}</option>
                </select></label
            >
            <label>{{ tr('Modello', 'Model') }}<input v-model="form.model" maxlength="120" /></label>
            <div v-for="k in ['price', 'stock'] as const" :key="k">
                <span>{{ k === 'price' ? tr('Prezzo', 'Price') : tr('Scorte', 'Stock') }}</span>
                <div class="flex gap-1">
                    <select
                        class="max-w-16"
                        :aria-label="
                            k === 'price'
                                ? tr('Confronto prezzo', 'Price comparison')
                                : tr('Confronto scorte', 'Stock comparison')
                        "
                        v-model="form[`${k}_op`]"
                    >
                        <option v-for="[value, op] in operators" :key="value" :value="value">{{ op }}</option></select
                    ><input
                        v-model="form[k]"
                        maxlength="19"
                        :inputmode="k === 'stock' ? 'numeric' : 'decimal'"
                        :aria-label="k === 'price' ? tr('Prezzo', 'Price') : tr('Scorte', 'Stock')"
                    />
                </div>
            </div>
            <label class="col-span-2"
                >{{ tr('Data modifica', 'Modification date') }}<input type="date" v-model="form.modified_date"
            /></label>
        </template>
        <div class="col-span-2 flex flex-wrap items-center justify-between gap-2 border-t border-zinc-100 pt-2">
            <button type="button" class="p-1 text-mare-800" @click="form = guidedFilters('')">
                {{ tr('Azzera filtri', 'Reset filters') }}
            </button>
            <button
                type="submit"
                class="inline-flex items-center gap-2 rounded-xl bg-mare-800 px-3 py-2 font-semibold text-white hover:bg-mare-600 disabled:opacity-50"
                :disabled="busy || total === undefined"
            >
                <Icon name="search" size="sm" />{{ tr('Mostra risultati', 'Show results') }}
            </button>
        </div>
    </form>
</template>
<style scoped>
.guided :is(input:not([type='checkbox']), select) {
    width: 100%;
    min-width: 0;
    display: block;
    margin-top: 4px;
    padding: 7px 8px;
    border: 1px solid var(--color-zinc-200);
    border-radius: 9px;
    background: white;
    font-size: 13px;
}
.guided input[type='checkbox'] {
    accent-color: var(--color-mare-800);
    vertical-align: middle;
}
.guided label {
    min-width: 0;
}
@media (pointer: coarse) {
    .guided :is(input:not([type='checkbox']), select) {
        font-size: 16px;
    }
}
</style>
