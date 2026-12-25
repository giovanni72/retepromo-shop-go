<script setup lang="ts">
import { Head, useForm } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import Button from '../../../components/Button.vue';
import ButtonLink from '../../../components/ButtonLink.vue';
import PageHeader from '../../../components/PageHeader.vue';
import Card from '../../../components/Card.vue';
import type { MenuItem, TaxonomyChoice } from '../../../types/catalog';
const tr = useInterfaceLanguage({});
const props = defineProps<{
    menu: { items: MenuItem[]; revision: number };
    categories: TaxonomyChoice[];
    managed: boolean;
    templateItems: MenuItem[] | null;
}>();
const form = useForm({ items: props.menu.items, revision: props.menu.revision });
const title = tr('Menu vetrina', 'Storefront menu');
const active = ref(0);
const row = computed(() => form.items[active.value]);
const names = computed(() => new Map(props.categories.map((c) => [c.slug, c.name])));
const search = ref('');
const matches = computed(() =>
    props.categories.filter((c) => c.name.toLowerCase().includes(search.value.trim().toLowerCase())),
);
function select(index: number) {
    active.value = index;
    search.value = '';
}
function add() {
    form.items.push({ kind: 'categories', label: '', english: '', slugs: [], href: '', hidden: false });
    select(form.items.length - 1);
}
function move(to: number) {
    const item = form.items.splice(active.value, 1)[0];
    form.items.splice(to, 0, item);
    select(to);
}
function load(items: MenuItem[]) {
    form.items = items.map((i) => ({ ...i, slugs: [...(i.slugs ?? [])] }));
    select(0);
}
function save() {
    form.put('/admin/catalog/menu', {
        preserveScroll: true,
        onSuccess: () => {
            form.revision = props.menu.revision;
            form.defaults();
        },
    });
}
</script>
<template>
    <Head :title="title" />
    <PageHeader
        :title="title"
        :description="
            tr(
                'Le modifiche riguardano solo la navigazione. Salva per pubblicare la bozza.',
                'Changes affect navigation only. Save to publish the draft.',
            )
        "
    >
        <template #actions
            ><ButtonLink href="/admin/catalog/categories" variant="secondary">{{
                tr('Categorie', 'Categories')
            }}</ButtonLink></template
        >
    </PageHeader>
    <form class="grid gap-4" @submit.prevent="save">
        <Card :title="tr('Anteprima della barra', 'Navigation preview')">
            <div class="flex flex-wrap gap-2">
                <span v-if="!form.items.length">{{
                    tr('Menu automatico dalle categorie', 'Automatic menu from categories')
                }}</span>
                <template v-for="(item, i) in form.items" :key="i">
                    <button
                        v-if="!item.hidden"
                        type="button"
                        class="rounded-md bg-zinc-100 px-3 py-2 text-sm font-semibold"
                        @click="select(i)"
                    >
                        {{ item.label || '…' }}
                    </button>
                </template>
            </div>
            <template #footer>
                <Button v-if="managed && templateItems?.length" variant="secondary" @click="load(templateItems)">{{
                    tr('Copia menu dal centrale', 'Copy central menu')
                }}</Button>
                <span v-else-if="managed" class="text-sm">{{
                    tr('Menu centrale non disponibile', 'Central menu unavailable')
                }}</span>
                <Button variant="text" @click="load(menu.items)">{{
                    tr('Annulla modifiche', 'Discard changes')
                }}</Button>
                <Button variant="text" @click="load([])">{{
                    tr('Menu automatico dalle categorie', 'Automatic menu from categories')
                }}</Button>
            </template>
        </Card>
        <fieldset class="grid items-start gap-4 lg:grid-cols-[minmax(16rem,1fr)_2fr]" :disabled="form.processing">
            <Card :title="tr('Voci del menu', 'Menu entries')">
                <button
                    v-for="(item, i) in form.items"
                    :key="i"
                    type="button"
                    class="flex items-center gap-3 rounded-lg px-3 py-2 text-left text-sm font-semibold hover:bg-zinc-100"
                    :class="i === active ? 'bg-mare-50 text-mare-800 ring-1 ring-mare-500' : ''"
                    :aria-pressed="i === active"
                    @click="select(i)"
                >
                    <span class="text-zinc-500">{{ i + 1 }}</span>{{ item.label || '…'
                    }}<span v-if="item.hidden" class="ml-auto text-xs">{{ tr('Nascosta', 'Hidden entry') }}</span>
                </button>
                <Button variant="secondary" :disabled="form.items.length >= 40" @click="add"
                    >+ {{ tr('Aggiungi voce', 'Add menu entry') }}</Button
                >
            </Card>
            <Card v-if="row" :title="row.label || title">
                <template #actions
                    ><div class="flex gap-2">
                        <Button
                            variant="secondary"
                            :disabled="!active"
                            :aria-label="tr('Sposta su', 'Move up')"
                            @click="move(active - 1)"
                            >↑</Button
                        ><Button
                            variant="secondary"
                            :disabled="active === form.items.length - 1"
                            :aria-label="tr('Sposta giù', 'Move down')"
                            @click="move(active + 1)"
                            >↓</Button
                        >
                    </div></template
                >
                <div class="grid gap-3 sm:grid-cols-2">
                    <label
                        >{{ tr('Italiano', 'Italian')
                        }}<input class="form-field" v-model="row.label" required maxlength="60"
                    /></label>
                    <label>English<input class="form-field" v-model="row.english" maxlength="60" /></label>
                </div>
                <label
                    >{{ tr('Destinazione', 'Menu destination') }}
                    <select class="form-field" v-model="row.kind">
                        <option value="categories">{{ tr('Categorie', 'Categories') }}</option>
                        <option value="brands">{{ tr('Marchi', 'Brands') }}</option>
                        <option value="link">{{ tr('Link interno', 'Internal link') }}</option>
                    </select></label
                >
                <input
                    v-if="row.kind === 'link'"
                    class="form-field"
                    v-model="row.href"
                    placeholder="/promotions"
                    :aria-label="tr('Link interno', 'Internal link')"
                    required
                    maxlength="300"
                />
                <template v-if="row.kind === 'categories'">
                    <div class="flex flex-wrap gap-2">
                        <button
                            v-for="slug in row.slugs"
                            :key="slug"
                            type="button"
                            class="rounded-md px-2 py-1 text-sm"
                            :class="names.has(slug) ? 'bg-zinc-100' : 'bg-amber-100'"
                            @click="row.slugs = row.slugs.filter((s) => s !== slug)"
                        >
                            {{ names.get(slug) ?? slug }} ×
                        </button>
                    </div>
                    <input
                        class="form-field"
                        v-model="search"
                        type="search"
                        :placeholder="tr('Cerca categoria', 'Search categories')"
                        :aria-label="tr('Cerca categoria', 'Search categories')"
                        @keydown.enter.prevent
                    />
                    <div :key="active" class="grid max-h-64 overflow-auto rounded-lg border border-zinc-200 p-2">
                        <label
                            v-for="c in matches"
                            :key="c.slug"
                            class="flex items-center gap-2 py-1.5 text-sm"
                            :style="{ paddingLeft: (search ? 0 : c.depth * 16) + 'px' }"
                            ><input type="checkbox" v-model="row.slugs" :value="c.slug" />{{ c.name }}</label
                        >
                    </div>
                </template>
                <template #footer>
                    <label class="flex items-center gap-2"
                        ><input type="checkbox" v-model="row.hidden" />{{ tr('Nascosta', 'Hidden entry') }}</label
                    >
                    <Button
                        class="ml-auto"
                        variant="danger-text"
                        @click="
                            form.items.splice(active, 1);
                            select(Math.max(0, active - 1));
                        "
                        >{{ tr('Rimuovi voce', 'Remove menu entry') }}</Button
                    >
                </template>
            </Card>
        </fieldset>
        <p
            v-if="form.items.some((i) => i.kind === 'categories' && i.slugs.some((s) => !names.has(s)))"
            class="rounded-lg bg-amber-50 p-3 text-sm"
        >
            {{
                tr(
                    'Le categorie mancanti o inattive sono evidenziate e non appariranno in vetrina.',
                    'Missing or inactive categories are highlighted and will not appear in the store.',
                )
            }}
        </p>
        <div
            class="sticky bottom-0 flex flex-wrap items-center justify-end gap-3 border-t border-zinc-200 bg-white p-3"
        >
            <p v-if="form.hasErrors" role="alert">{{ Object.values(form.errors)[0] }}</p>
            <span v-else-if="form.recentlySuccessful && !form.isDirty" role="status">{{
                tr('Menu salvato', 'Menu saved')
            }}</span>
            <Button type="submit" :disabled="form.processing || !form.isDirty">{{
                tr('Salva menu', 'Save menu')
            }}</Button>
        </div>
    </form>
</template>
