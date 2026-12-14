<script setup lang="ts">
import { ref, reactive, watch, computed } from 'vue';
import { Link, router } from '@inertiajs/vue3';
import Tabs from '../components/Tabs.vue';
import { sections } from '../components/catalog/productSections';
import Card from '../components/Card.vue';
import Button from '../components/Button.vue';
import ModelInput from '../components/catalog/ModelInput.vue';
import { imageURL, type Catalog, type Product } from './types';
const props = defineProps<{ catalog: Catalog; item?: Product; back: string }>();
const c = props.catalog;
const d = props.item?.Detail;
const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v));
const p = reactive(
    clone(
        d?.Product ?? {
            id: 0,
            model: '',
            price: '0',
            kind: 'simple',
            stock: 0,
            minimum: 1,
            packs: 1,
            italian: { name: '', description: '' },
            english: { name: '', description: '' },
            image: '',
            gallery: [],
            variants: [],
        },
    ),
);
const form = reactive({
    LockPrices: d?.LockPrices || false,
    Product: p,
    Category: props.item?.Category || '',
    Brand: clone(d?.Brand ?? c.Brands[0] ?? { id: 1, name: 'Generico' }),
    List: props.item?.List || '',
    VariantLists: clone<Record<string, string>>(d?.VariantLists || {}),
    Editorial: clone(
        d?.Editorial ?? { Slug: '', SEOTitle: '', SEODescription: '', Categories: '', Related: '', Attributes: '' },
    ),
});
const create = ref(!d);
const tab = ref(location.hash === '#variants' ? 'variants' : location.hash === '#shops' ? 'shops' : 'general');
const tabs = [
    ...sections.filter((s) => s.id !== 'delete'),
    { id: 'sync', label: 'Sincronizzazione' },
    { id: 'shops', label: 'Distribuzione' },
];
const busy = ref(false),
    review = ref(false),
    error = ref('');
const initial = clone(form);
const changes = computed(() =>
    Object.keys(form).filter(
        (k) => JSON.stringify(form[k as keyof typeof form]) !== JSON.stringify(initial[k as keyof typeof form]),
    ),
);
watch(
    [form, create],
    () => {
        review.value = false;
    },
    { deep: true },
);
function duplicate() {
    create.value = true;
    p.model += '-COPIA';
    p.italian.name += ' (copia)';
    form.Editorial.Slug = '';
    tab.value = 'general';
}
function addVariant() {
    const variants = (p.variants ??= []);
    variants.push({
        id: Math.max(4000000000000, ...variants.map((v) => v.id)) + 1,
        sku: '',
        price: p.price,
        stock: 0,
        active: true,
        image: '',
        size: '',
        color: '',
    });
}
async function publish() {
    if (busy.value || !review.value) return;
    busy.value = true;
    error.value = '';
    try {
        const payload = clone(form);
        payload.Product.price = p.price.replace(',', '.');
        payload.List = form.List.replace(',', '.');
        for (const v of payload.Product.variants || []) {
            v.price = v.price.replace(',', '.');
            payload.VariantLists[v.id] = (payload.VariantLists[v.id] || '').replace(',', '.');
        }
        const res = await fetch('/catalog', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json', 'X-Platform-Confirm': 'publish' },
            body: JSON.stringify({
                Supplier: c.Filters.supplier,
                Revision: c.Revision,
                ProductID: props.item?.ID || 0,
                Create: create.value,
                Form: payload,
            }),
        });
        if (!res.ok) throw Error();
        router.visit(props.back);
    } catch {
        error.value = 'Pubblicazione non riuscita. Controlla modello, nomi, importi, codici variante e revisione.';
    } finally {
        busy.value = false;
    }
}
</script>
<template>
    <div class="flex flex-wrap items-center justify-between gap-3">
        <Link :href="back">← Prodotti</Link
        ><Button v-if="!create" variant="secondary" @click="duplicate">Duplica prodotto</Button>
    </div>
    <Card :title="create ? 'Nuovo prodotto' : p.italian.name">
        <p class="mb-4 text-zinc-500">
            {{ c.Filters.supplier }} · {{ create || d?.Manual ? 'Prodotto centrale' : 'Fornitore · ID ' + p.id }} ·
            Revisione {{ c.Revision }}
        </p>
        <Tabs v-model="tab" label="Sezioni prodotto" :items="tabs">
            <template #panel-general
                ><div class="grid gap-4">
                    <ModelInput id="name" label="Nome" v-model="p.italian.name" maxlength="120" />
                    <ModelInput id="model" label="Codice modello" v-model="p.model" maxlength="64" />
                    <label
                        >Descrizione<textarea
                            v-model="p.italian.description"
                            class="form-field"
                            rows="8"
                            maxlength="16000"
                        />
                    </label>
                    <ModelInput id="slug" label="Slug" v-model="form.Editorial.Slug" />
                    <ModelInput id="seo" label="Titolo SEO" v-model="form.Editorial.SEOTitle" />
                    <ModelInput id="description" label="Descrizione SEO" v-model="form.Editorial.SEODescription" /></div
            ></template>
            <template #panel-commerce
                ><div class="grid gap-4 sm:grid-cols-2">
                    <ModelInput id="cost" label="Costo netto" v-model="p.price" />
                    <ModelInput id="list" label="Listino" v-model="form.List" />
                    <label>Giacenza<input class="form-field" v-model.number="p.stock" type="number" min="0" /></label>
                    <label
                        >Quantità minima<input class="form-field" v-model.number="p.minimum" type="number" min="0"
                    /></label>
                    <label
                        >Multiplo di acquisto<input class="form-field" v-model.number="p.packs" type="number" min="0"
                    /></label></div
            ></template>
            <template #panel-organization
                ><div class="grid gap-4">
                    <label v-if="form.Brand.id"
                        >Marchio<select class="form-field" v-model="form.Brand">
                            <option v-for="b in c.Brands" :key="b.id" :value="b.id === d?.Brand.id ? d.Brand : b">
                                {{ b.name }}
                            </option>
                        </select></label
                    >
                    <label v-else>Nuovo marchio<input v-model="form.Brand.name" class="form-field" /></label>
                    <Button
                        variant="secondary"
                        @click="form.Brand = form.Brand.id ? { id: 0, name: '' } : clone(c.Brands[0])"
                        >{{ form.Brand.id ? 'Aggiungi marchio' : 'Scegli marchio esistente' }}</Button
                    >
                    <label
                        >Categoria<input class="form-field" v-model="form.Category" list="categories" /><datalist
                            id="categories"
                        >
                            <option v-for="name in c.Categories" :key="name">{{ name }}</option>
                        </datalist></label
                    >
                    <ModelInput
                        id="categories-extra"
                        label="Categorie aggiuntive, separate da virgola"
                        v-model="form.Editorial.Categories"
                    /></div
            ></template>
            <template #panel-image
                ><div class="flex flex-wrap gap-3">
                    <img
                        v-for="name in [p.image, ...(p.gallery || [])].filter(Boolean)"
                        :key="name"
                        :src="imageURL(c.Revision, p.id, d?.Assets[name]?.Digest || '')"
                        class="size-32 object-contain"
                        :alt="p.italian.name"
                    /></div
            ></template>
            <template #panel-variants>
                <datalist id="colors"><option v-for="v in c.Vocabulary?.color" :key="v">{{ v }}</option></datalist>
                <datalist id="sizes"><option v-for="v in c.Vocabulary?.size" :key="v">{{ v }}</option></datalist>
                <div v-for="(v, i) in p.variants" :key="v.id" class="mb-4 grid gap-3 border-b pb-3 sm:grid-cols-4">
                    <label>SKU<input v-model="v.sku" class="form-field" /></label>
                    <label>Colore<input list="colors" v-model="v.color" class="form-field" /></label>
                    <label>Taglia<input list="sizes" v-model="v.size" class="form-field" /></label>
                    <label>Giacenza<input v-model.number="v.stock" type="number" min="0" class="form-field" /></label>
                    <label>Costo<input v-model="v.price" class="form-field" /></label>
                    <label>Listino<input v-model="form.VariantLists[v.id]" class="form-field" /></label>
                    <label><input type="checkbox" v-model="v.active" /> Attiva</label>
                    <Button variant="danger-text" @click="p.variants?.splice(i, 1)">Rimuovi</Button>
                </div>
                <Button variant="secondary" @click="addVariant">Aggiungi variante</Button></template
            >
            <template #panel-attributes>
                <div class="flex flex-wrap gap-2">
                    <Button
                        variant="secondary"
                        v-for="v in c.Vocabulary?.attribute"
                        :key="v"
                        :disabled="form.Editorial.Attributes.split('\n').includes(v)"
                        @click="form.Editorial.Attributes = [form.Editorial.Attributes, v].filter(Boolean).join('\n')"
                        >{{ v }}</Button
                    >
                </div>
                <label
                    >Specifiche, una per riga<textarea
                        v-model="form.Editorial.Attributes"
                        rows="8"
                        class="form-field"
                    /></label
            ></template>
            <template #panel-related
                ><ModelInput
                    id="related"
                    label="Codici modello correlati, separati da virgola"
                    v-model="form.Editorial.Related"
            /></template>
            <template #panel-english
                ><ModelInput id="english" label="Nome inglese" v-model="p.english.name" /><label
                    >Descrizione inglese<textarea v-model="p.english.description" class="form-field" rows="8" /></label
            ></template>
            <template #panel-sync>
                <p v-if="create || d?.Manual">Prodotto centrale indipendente dal feed.</p>
                <div v-else class="grid gap-4">
                    <p>
                        I testi personalizzati restano al prossimo import. Giacenze e disponibilità seguono il
                        fornitore.
                    </p>
                    <label
                        ><input type="checkbox" v-model="form.LockPrices" /> Mantieni costi e listini personalizzati al
                        prossimo import, incluse le varianti</label
                    >
                    <template v-if="d?.Base">
                        <div v-for="field in ['name', 'description'] as const" :key="field">
                            <strong
                                >{{ field === 'name' ? 'Nome' : 'Descrizione' }} ·
                                {{
                                    p.italian[field] === d.Base.Product.italian[field] ? 'Ereditato' : 'Personalizzato'
                                }}</strong
                            >
                            <p class="whitespace-pre-wrap">{{ d.Base.Product.italian[field] }}</p>
                            <Button variant="text" @click="p.italian[field] = d.Base.Product.italian[field]"
                                >Ripristina dal fornitore</Button
                            >
                        </div>
                        <Button
                            variant="secondary"
                            @click="
                                form.Category = d.Base.Category;
                                form.Brand = clone(d.Base.Brand);
                            "
                            >Ripristina categoria e marchio</Button
                        >
                        <Button
                            variant="secondary"
                            @click="
                                Object.assign(p, clone(d.Base.Product));
                                form.List = d.Base.List || '';
                                form.VariantLists = clone(d.Base.VariantLists || {});
                                form.LockPrices = false;
                            "
                            >Ripristina dati prodotto, immagini e prezzi</Button
                        >
                    </template>
                </div>
            </template>
            <template #panel-shops
                ><p v-if="create || !item?.Shops.length">Nessun negozio associato sul nodo.</p>
                <template v-else
                    ><p v-for="s in item.Shops" :key="s.Domain">
                        {{ s.Domain }} · {{ s.Status }} · Revisione {{ s.Revision }}
                    </p></template
                >
                <p v-if="c.Unavailable.length">Non verificati {{ c.Unavailable.join(', ') }}</p></template
            >
        </Tabs>
    </Card>
    <Card title="Pubblicazione">
        <p v-if="error" role="alert" class="text-red-700">{{ error }}</p>
        <template v-if="review"
            ><p class="mb-3">
                {{ p.italian.name }} · {{ p.model }} · Costo {{ p.price }} · {{ p.variants?.length || 0 }} varianti. I
                negozi riceveranno la revisione alla sincronizzazione.
            </p>
            <Button :disabled="busy" @click="publish">Conferma pubblicazione</Button
            ><Button variant="text" @click="review = false">Annulla</Button></template
        >
        <Button v-else :disabled="!create && !changes.length" @click="review = true">Verifica modifiche</Button>
    </Card>
</template>
