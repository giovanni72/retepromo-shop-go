<script setup lang="ts">
import { Link } from '@inertiajs/vue3';
import { computed, onMounted, ref, useTemplateRef } from 'vue';

import Icon from '../Icon.vue';
import { useStoreLanguage } from '../../composables/storeLanguage';
import type { TaxonomyChoice } from '../../types/catalog';

const props = defineProps<{
    items: TaxonomyChoice[];
    selected: string;
    emptyLabel: string;
    href: (slug: string) => string;
    /** Adds a box that narrows the list; pass its label. */
    searchLabel?: string;
    /** Each choice opens its own page instead of filtering this one. */
    navigate?: boolean;
}>();
const emit = defineEmits<{ select: [slug: string] }>();
const { text } = useStoreLanguage();

const enhanced = ref(false);
const term = ref('');
const fold = (value: string) => value.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
const choices = computed(() => {
    const needle = fold(term.value.trim());
    const known = !props.selected || props.items.some((item) => item.slug === props.selected);
    return [
        { slug: '', name: props.emptyLabel, depth: 0 },
        ...(known
            ? []
            : [{ slug: props.selected, name: text('Selezione non disponibile', 'Unavailable selection'), depth: 0 }]),
        ...props.items,
    ].filter((item) => !needle || fold(item.name).includes(needle));
});

const list = useTemplateRef<HTMLElement>('list');
function revealSelected() {
    const current = list.value?.querySelector<HTMLElement>('[aria-current]');
    if (list.value && current) list.value.scrollTop = current.offsetTop - list.value.clientHeight / 2;
}
onMounted(() => {
    enhanced.value = true;
    // A closed section has no height to scroll: wait until it opens.
    list.value?.closest('details')?.addEventListener('toggle', revealSelected);
});

function choose(event: MouseEvent, slug: string) {
    if (props.navigate || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    emit('select', slug);
}
</script>

<template>
    <input
        v-if="searchLabel && enhanced"
        v-model="term"
        type="search"
        class="form-field"
        :aria-label="searchLabel"
        :placeholder="searchLabel"
        @keydown.enter.prevent
    />
    <ul ref="list" class="relative -mx-2 grid max-h-72 gap-0.5 overflow-y-auto [scrollbar-width:thin] p-0.5">
        <li v-for="item in choices" :key="item.slug">
            <component
                :is="navigate ? Link : 'a'"
                :href="href(item.slug)"
                :aria-current="item.slug === selected ? 'true' : undefined"
                class="flex min-h-9 items-center justify-between gap-2 rounded-lg px-2 py-1.5 text-sm wrap-anywhere text-zinc-700 hover:bg-zinc-100 hover:text-zinc-900 focus-visible:outline-2 focus-visible:outline-brand-600 aria-[current=true]:bg-brand-50 aria-[current=true]:font-semibold aria-[current=true]:text-brand-800"
                :style="{ paddingInlineStart: 0.5 + item.depth * 0.875 + 'rem' }"
                @click="choose($event, item.slug)"
            >
                {{ item.name }}
                <Icon v-if="item.slug === selected" name="check" size="sm" />
            </component>
        </li>
    </ul>
    <p v-if="!choices.length" class="text-sm text-zinc-600" role="status">
        {{ text('Nessun risultato.', 'No results.') }}
    </p>
</template>
