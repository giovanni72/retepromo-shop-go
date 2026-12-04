<script setup lang="ts">
import { Head, Link, setLayoutProps, useForm } from '@inertiajs/vue3';
import { computed, ref } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormField from '../../../components/FormField.vue';
import FormSelect from '../../../components/FormSelect.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import MediaPicker from '../../../components/media/MediaPicker.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { choiceOptions, type CatalogReferences } from '../../../types/catalog';
import { previewUrl } from '../../../types/media';

type Kind = 'categories' | 'brands';
type Entry = {
    id: number;
    name: string;
    slug: string;
    description: string;
    parent_id: number | null;
    sort_order: number;
    logo_key: string | null;
    active: boolean;
    english: { name: string; description: string } | null;
};
const props = defineProps<{ references: CatalogReferences; entries: Record<Kind, Entry[]> }>();
setLayoutProps({ title: 'Categorie, marchi e IVA' });
const can = useAdminPermissions();
const kind = ref<Kind>(can('categories.write') ? 'categories' : 'brands');
const selected = ref<number>();
const logoPicker = ref(false);
const choices = [
    { value: 'categories', label: 'Categoria' },
    { value: 'brands', label: 'Marchio' },
] as const;
const kinds = computed(() => choices.filter(({ value }) => can(value + '.read')));
const writable = computed(() => choices.filter(({ value }) => can(value + '.write')));
const categoryNames = computed(() => new Map(props.entries.categories.map(({ id, name }) => [id, name])));
const form = useForm({
    name: '',
    slug: '',
    description: '',
    parent_id: null as number | null,
    sort_order: 0 as number | null,
    logo_key: '',
    active: true,
    english: { name: '', description: '' },
});

const removal = useForm<{ reference?: string }>({});
function edit(type: Kind, entry?: Entry) {
    kind.value = type;
    selected.value = entry?.id;
    form.clearErrors();
    removal.clearErrors();
    if (!entry) {
        form.reset();
        return;
    }
    Object.assign(form, {
        name: entry.name,
        slug: entry.slug,
        description: entry.description,
        parent_id: entry.parent_id,
        sort_order: entry.sort_order,
        logo_key: entry.logo_key ?? '',
        active: entry.active,
        english: entry.english ? { ...entry.english } : { name: '', description: '' },
    });
}
function save() {
    const path = `/admin/catalog/references/${kind.value}`;
    const options = { preserveScroll: true, onSuccess: () => edit(kind.value) };
    if (selected.value) form.put(path + '/' + selected.value, options);
    else form.post(path, options);
}
function remove(type: Kind, entry: Entry) {
    if (!window.confirm(`Eliminare «${entry.name}»?`)) return;
    removal.delete(`/admin/catalog/references/${type}/${entry.id}`, {
        preserveScroll: true,
        onSuccess: () => {
            if (type === kind.value && entry.id === selected.value) edit(type);
        },
    });
}
function parents() {
    const excluded = new Set<number>(selected.value ? [selected.value] : []);
    for (let i = 0; i < props.entries.categories.length; i++) {
        const count = excluded.size;
        for (const entry of props.entries.categories) {
            if (entry.parent_id && excluded.has(entry.parent_id)) excluded.add(entry.id);
        }
        if (excluded.size === count) break;
    }
    return choiceOptions(
        props.references.categories.filter((entry) => !excluded.has(entry.id)),
        'Nessuna',
    );
}
</script>

<template>
    <Head title="Categorie, marchi e IVA" />
    <div class="flex flex-wrap gap-4 text-sm font-semibold text-brand-800">
        <Link v-if="can('products.read')" href="/admin/catalog/products" class="hover:underline"
            >Torna ai prodotti</Link
        >
        <Link v-if="writable.length" href="/admin/catalog/references/import/koala" class="hover:underline"
            >Importa da Koala</Link
        >
    </div>
    <div class="grid max-w-6xl gap-5 lg:grid-cols-[minmax(0,2fr)_minmax(17rem,1fr)]">
        <div class="grid gap-4 sm:grid-cols-2">
            <Card
                v-for="group in kinds"
                :key="group.value"
                :title="group.value === 'categories' ? 'Categorie' : 'Marchi'"
            >
                <p v-if="!entries[group.value as Kind].length" class="text-sm text-zinc-600">Nessuna voce.</p>
                <ul v-else class="divide-y divide-zinc-100 text-sm">
                    <li
                        v-for="entry in entries[group.value as Kind]"
                        :key="entry.id"
                        class="flex flex-wrap justify-between gap-2 py-2"
                    >
                        <div class="flex items-center gap-2">
                            <img
                                v-if="entry.logo_key && (!entry.logo_key.startsWith('media:') || can('media.read'))"
                                :src="previewUrl(entry.logo_key)"
                                alt=""
                                class="size-8 object-contain"
                                loading="lazy"
                            />
                            <span
                                >{{ entry.name
                                }}<span v-if="!entry.active" class="text-zinc-500"> · Disattivata</span></span
                            >
                        </div>
                        <p
                            v-if="group.value === 'categories' && entry.parent_id"
                            class="order-last w-full text-xs text-zinc-600"
                        >
                            Sottocategoria di {{ categoryNames.get(entry.parent_id) }}
                        </p>
                        <div v-if="can(group.value + '.write')" class="flex gap-2">
                            <Button size="sm" variant="sabbia" @click="edit(group.value as Kind, entry)"
                                >Modifica</Button
                            >
                            <Button
                                size="sm"
                                variant="sabbia"
                                :disabled="removal.processing"
                                @click="remove(group.value as Kind, entry)"
                                >Elimina</Button
                            >
                        </div>
                    </li>
                </ul>
            </Card>
            <p v-if="removal.errors.reference" class="text-sm text-red-700 sm:col-span-2" role="alert">
                {{ removal.errors.reference }}
            </p>
            <Card v-if="can('taxes.read')" title="Classi fiscali" class="sm:col-span-2">
                <template #actions>
                    <Link href="/admin/catalog/taxes" class="text-sm font-semibold text-brand-800 hover:underline"
                        >Gestisci fiscalità</Link
                    >
                </template>
                <ul class="divide-y divide-zinc-100 text-sm">
                    <li v-for="choice in references.taxClasses" :key="choice.id" class="py-2">{{ choice.name }}</li>
                </ul>
            </Card>
        </div>
        <Card v-if="writable.length" :title="selected ? 'Modifica voce' : 'Nuova voce'" class="self-start">
            <form class="flex flex-col gap-4" @submit.prevent="save">
                <FormSelect
                    id="kind"
                    label="Tipo"
                    :model-value="kind"
                    :options="[...writable]"
                    :disabled="Boolean(selected)"
                    @update:model-value="edit($event === 'brands' ? 'brands' : 'categories')"
                />
                <ModelInput
                    v-model="form.name"
                    id="name"
                    label="Nome"
                    maxlength="120"
                    :error="form.errors.name"
                    required
                />
                <ModelInput
                    v-model="form.slug"
                    id="slug"
                    label="Slug"
                    hint="Se vuoto viene generato dal nome."
                    maxlength="160"
                    :error="form.errors.slug"
                />
                <FormField
                    id="description"
                    label="Descrizione"
                    :error="form.errors.description"
                    v-slot="{ describedBy }"
                >
                    <textarea
                        id="description"
                        v-model="form.description"
                        rows="3"
                        maxlength="4000"
                        :aria-describedby="describedBy"
                        class="form-field"
                    />
                </FormField>
                <FormSelect
                    v-if="kind === 'categories'"
                    id="parent_id"
                    label="Categoria superiore"
                    :model-value="String(form.parent_id ?? '')"
                    :options="parents()"
                    :error="form.errors.parent_id"
                    @update:model-value="form.parent_id = Number($event ?? 0) || null"
                />
                <div v-else class="grid gap-2">
                    <ModelInput
                        v-if="!form.logo_key.startsWith('media:')"
                        v-model="form.logo_key"
                        id="logo_key"
                        label="Indirizzo del logo"
                        maxlength="2048"
                        :error="form.errors.logo_key"
                    />
                    <div v-else class="flex items-center gap-2 text-sm">
                        <img
                            v-if="can('media.read')"
                            :src="previewUrl(form.logo_key)"
                            alt=""
                            class="size-10 object-contain"
                        />
                        <span>Logo dalla libreria</span>
                    </div>
                    <p
                        v-if="form.logo_key.startsWith('media:') && form.errors.logo_key"
                        role="alert"
                        class="text-sm text-red-700"
                    >
                        {{ form.errors.logo_key }}
                    </p>
                    <div class="flex flex-wrap gap-2">
                        <Button v-if="can('media.read')" size="sm" variant="sabbia" @click="logoPicker = true"
                            >Scegli dalla libreria</Button
                        >
                        <Button v-if="form.logo_key" size="sm" variant="sabbia" @click="form.logo_key = ''"
                            >Rimuovi logo</Button
                        >
                    </div>
                    <MediaPicker
                        v-if="logoPicker"
                        :limit="1"
                        @close="logoPicker = false"
                        @select="
                            form.logo_key = $event[0] ?? '';
                            logoPicker = false;
                        "
                    />
                </div>
                <details
                    :open="!!form.english.name || !!form.errors['english.name'] || !!form.errors['english.description']"
                    class="rounded-lg border border-zinc-200 p-3"
                >
                    <summary class="cursor-pointer text-sm font-semibold">Versione inglese</summary>
                    <div class="mt-3 grid gap-3">
                        <ModelInput
                            id="reference-name-en"
                            v-model="form.english.name"
                            label="Nome inglese"
                            maxlength="120"
                            :error="form.errors['english.name']"
                        />
                        <FormField
                            id="reference-description-en"
                            label="Descrizione inglese"
                            :error="form.errors['english.description']"
                            v-slot="{ describedBy }"
                        >
                            <textarea
                                id="reference-description-en"
                                v-model="form.english.description"
                                maxlength="4000"
                                :aria-describedby="describedBy"
                                class="form-field"
                                rows="3"
                            />
                        </FormField>
                    </div>
                </details>
                <ModelInput
                    v-model="form.sort_order"
                    id="sort_order"
                    label="Ordinamento"
                    min="0"
                    max="999999"
                    type="number"
                    :error="form.errors.sort_order"
                    required
                />
                <label class="flex items-center gap-2 text-sm"
                    ><input v-model="form.active" type="checkbox" class="accent-brand-800" /> Attiva</label
                >
                <div class="flex flex-wrap gap-2">
                    <Button type="submit" :disabled="form.processing">Salva voce</Button>
                    <Button v-if="selected" variant="sabbia" @click="edit(kind)">Annulla</Button>
                </div>
            </form>
        </Card>
    </div>
</template>
