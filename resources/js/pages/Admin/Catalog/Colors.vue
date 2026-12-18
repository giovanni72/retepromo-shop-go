<script setup lang="ts">
import Alert from '../../../components/Alert.vue';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head, router, useForm } from '@inertiajs/vue3';
import PageHeader from '../../../components/PageHeader.vue';
import { computed, nextTick, ref, watch } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import ColorSwatch from '../../../components/catalog/ColorSwatch.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import ImageField from '../../../components/media/ImageField.vue';
import { previewUrl } from '../../../types/media';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import type { Page, Swatch } from '../../../types/catalog';

type Color = Swatch & { id: number; media: string; active: boolean; imported: boolean; edited: boolean };
type Value = { id: number; name: string; name_en: string; in_use: boolean; color: Color | null; general: Color | null };
type Filter = { brand: number; q: string; missing: boolean };

const props = defineProps<{ values: Page<Value>; brands: { id: number; name: string }[]; filter: Filter }>();
const can = useAdminPermissions();
const base = '/admin/catalog/colors';
const search = ref(props.filter.q);
const editing = ref<Value>();
const form = useForm({ code: '', hex_codes: ['#000000'], image: '', active: true });
const removal = useForm({});

const palettes = computed(() => [
    { value: '0', label: 'Colori generali' },
    ...props.brands.map((brand) => ({ value: String(brand.id), label: brand.name })),
]);
const paletteName = computed(
    () => palettes.value.find(({ value }) => value === String(props.filter.brand))?.label ?? '',
);

watch(
    () => props.filter.q,
    (value) => (search.value = value),
);

function query(changes: Partial<Filter & { page: number }> = {}) {
    const next = { ...props.filter, page: props.values.current_page, ...changes };
    const params = new URLSearchParams();
    if (next.brand) params.set('brand', String(next.brand));
    if (next.q) params.set('q', next.q);
    if (next.missing) params.set('missing', '1');
    if (next.page > 1) params.set('page', String(next.page));
    return params.size ? '?' + params.toString() : '';
}

function visit(changes: Partial<Filter>) {
    editing.value = undefined;
    router.get(base + query({ ...changes, page: 1 }), {}, { preserveScroll: true });
}

function edit(value: Value) {
    editing.value = value;
    form.clearErrors();
    const color = value.color;
    form.code = color?.code ?? '';
    form.hex_codes = [...(color?.hex_codes ?? value.general?.hex_codes ?? ['#000000'])];
    form.image = color?.media ?? '';
    form.active = color?.active ?? true;
    void nextTick(() => document.getElementById('color-hex-0')?.focus());
}

function save() {
    if (!editing.value) return;
    form.put(`${base}/${editing.value.id}` + query(), {
        preserveScroll: true,
        onSuccess: () => (editing.value = undefined),
    });
}

function remove(value: Value) {
    const question = value.color?.imported
        ? `Disattivare il colore di «${value.name}» in ${paletteName.value}? L’importazione non lo riattiverà.`
        : `Rimuovere il colore di «${value.name}» da ${paletteName.value}?`;
    if (!window.confirm(question)) return;
    removal.delete(`${base}/${value.id}` + query(), {
        preserveScroll: true,
        onSuccess: () => {
            if (editing.value?.id === value.id) editing.value = undefined;
        },
    });
}
</script>

<template>
    <Head title="Colori" />
    <PageHeader
        title="Colori"
        back-href="/admin/catalog/options"
        back-label="Opzioni prodotto"
        description="Pallini colore mostrati in vetrina, generali o specifici per marchio."
    />
    <Card title="Tavolozza" icon="image">
        <form role="search" class="flex flex-wrap items-end gap-3" @submit.prevent="visit({ q: search.trim() })">
            <FormSelect
                id="color-palette"
                label="Colori di"
                :options="palettes"
                :model-value="String(filter.brand)"
                @update:model-value="visit({ brand: Number($event) })"
            />
            <ModelInput v-model="search" id="color-search" label="Cerca un colore" type="search" maxlength="80" />
            <Button type="submit">Cerca</Button>
            <label class="flex items-center gap-2 py-2 text-sm">
                <FormCheckbox
                    :checked="filter.missing"
                    @change="visit({ missing: ($event.target as HTMLInputElement).checked })"
                />
                Solo colori usati senza pallino
            </label>
        </form>
        <p class="text-sm text-zinc-600">
            Un prodotto mostra il colore del suo marchio e, se manca, il colore generale.
            <template v-if="filter.brand"
                >Qui trovi i colori usati dai prodotti del marchio o già definiti per lui.</template
            >
        </p>
    </Card>
    <div class="grid items-start gap-4 lg:grid-cols-[minmax(0,2fr)_minmax(17rem,1fr)]">
        <Card :title="paletteName" icon="layers">
            <p v-if="!values.data.length" class="text-sm text-zinc-600">Nessun colore corrisponde ai filtri.</p>
            <ul v-else class="divide-y divide-zinc-100">
                <li
                    v-for="value in values.data"
                    :key="value.id"
                    class="flex flex-wrap items-center justify-between gap-3 py-3"
                    :class="{ 'bg-zinc-50': editing?.id === value.id }"
                >
                    <div class="flex min-w-0 flex-1 items-center gap-3">
                        <ColorSwatch v-if="value.color ?? value.general" :swatch="value.color ?? value.general" />
                        <span
                            v-else
                            class="grid size-8 shrink-0 place-items-center rounded-full border border-dashed border-zinc-300 text-xs text-zinc-500"
                            aria-hidden="true"
                            >?</span
                        >
                        <div class="min-w-0">
                            <p class="break-words font-semibold">{{ value.name }}</p>
                            <p class="text-sm text-zinc-600">
                                <template v-if="value.color">
                                    {{ value.color.hex_codes?.join(' · ')
                                    }}{{
                                        value.color.media
                                            ? (value.color.hex_codes?.length ? ' · ' : '') + 'immagine'
                                            : ''
                                    }}
                                    <template v-if="value.color.code"> · codice {{ value.color.code }}</template>
                                    <template v-if="!value.color.active"> · disattivato</template>
                                    <template v-if="value.color.imported && value.color.edited">
                                        · modificato qui, l’importazione non lo cambia</template
                                    >
                                </template>
                                <template v-else-if="value.general">Usa il colore generale</template>
                                <template v-else>Nessun colore</template>
                                <template v-if="!value.in_use"> · non usato</template>
                            </p>
                        </div>
                    </div>
                    <div v-if="can('products.write')" class="flex items-center gap-2">
                        <Button
                            type="button"
                            size="sm"
                            variant="secondary"
                            :aria-label="'Modifica il colore di ' + value.name"
                            @click="edit(value)"
                        >
                            {{ value.color ? 'Modifica' : 'Imposta' }}
                        </Button>
                        <Button
                            v-if="value.color && (value.color.active || !value.color.imported)"
                            type="button"
                            size="sm"
                            variant="secondary"
                            :disabled="removal.processing"
                            :aria-label="'Rimuovi il colore di ' + value.name"
                            @click="remove(value)"
                        >
                            Rimuovi
                        </Button>
                    </div>
                </li>
            </ul>
            <CatalogPager :page="values" label="Pagine dei colori" />
        </Card>
        <Card v-if="can('products.write') && editing" :title="editing.name" icon="pencil">
            <form class="grid gap-3" @submit.prevent="save">
                <p class="text-sm text-zinc-600">{{ paletteName }}</p>
                <div class="flex items-center gap-3">
                    <ColorSwatch
                        :swatch="{
                            code: form.code,
                            hex_codes: form.hex_codes,
                            image: form.image ? previewUrl(form.image) : '',
                        }"
                    />
                    <span class="text-sm text-zinc-600">Anteprima</span>
                </div>
                <div v-for="(_, index) in form.hex_codes" :key="index" class="flex items-end gap-2">
                    <input
                        v-model="form.hex_codes[index]"
                        type="color"
                        class="h-10 w-12 cursor-pointer rounded-lg border border-zinc-300 bg-white p-1"
                        :aria-label="`Scegli il colore ${index + 1}`"
                    />
                    <ModelInput
                        v-model="form.hex_codes[index]"
                        :id="`color-hex-${index}`"
                        :label="index ? `Colore ${index + 1}` : 'Colore'"
                        maxlength="7"
                        pattern="#[0-9a-fA-F]{6}"
                        required
                    />
                    <Button
                        v-if="form.hex_codes.length > 1 || form.image"
                        type="button"
                        size="sm"
                        variant="secondary"
                        :aria-label="`Togli il colore ${index + 1}`"
                        @click="form.hex_codes.splice(index, 1)"
                    >
                        Togli
                    </Button>
                </div>
                <ImageField
                    v-if="can('media.read')"
                    v-model="form.image"
                    label="Immagine (stampe, mimetico, texture)"
                    :error="form.errors.image"
                />
                <Alert v-if="form.errors.hex_codes" tone="error">
                    {{ form.errors.hex_codes }}
                </Alert>
                <Button
                    v-if="form.hex_codes.length < 3"
                    type="button"
                    size="sm"
                    variant="secondary"
                    class="justify-self-start"
                    @click="form.hex_codes.push(form.hex_codes.at(-1) ?? '#000000')"
                >
                    Aggiungi un colore (bicolore o mélange)
                </Button>
                <ModelInput
                    v-model="form.code"
                    id="color-code"
                    label="Codice del fornitore"
                    maxlength="40"
                    :error="form.errors.code"
                />
                <label class="flex items-center gap-2 text-sm">
                    <FormCheckbox v-model="form.active" />
                    Attivo nel negozio
                </label>
                <div class="flex flex-wrap gap-2">
                    <Button type="submit" :disabled="form.processing">Salva colore</Button>
                    <Button type="button" variant="secondary" @click="editing = undefined">Annulla</Button>
                </div>
            </form>
        </Card>
    </div>
</template>
