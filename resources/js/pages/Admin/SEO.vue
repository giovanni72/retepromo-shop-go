<script setup lang="ts">
import { Head, Link, useForm } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import PageHeader from '../../components/PageHeader.vue';
import Card from '../../components/Card.vue';
import Button from '../../components/Button.vue';
import Alert from '../../components/Alert.vue';
import { useAdminPermissions } from '../../composables/adminPermissions';

const props = defineProps<{
    selection: { kind: string; locale: string; slug: string };
    target: number;
    record: { title: string; description: string; revision: number };
    diagnostics: {
        products: number;
        missing: number;
        images: number;
        duplicates: number;
        hidden: number;
        sample: string;
    };
    store: string;
    origin: string;
    indexing: boolean;
    maintenance: boolean;
}>();
const can = useAdminPermissions();
const url = '/admin/marketing/seo';
const form = useForm({ ...props.selection, ...props.record, target: props.target });
const kinds = [
    ['products', 'Prodotti'],
    ['catalog', 'Categorie'],
    ['brands', 'Marchi'],
] as const;
const variables = computed(() => [
    '{nome}',
    '{negozio}',
    ...(form.kind === 'catalog'
        ? ['{categoria}']
        : form.kind === 'products'
          ? ['{prodotto}', '{marchio}']
          : ['{marchio}']),
]);
const example = computed(
    () => form.slug || ({ products: 'Borsa in cotone', catalog: 'Borse', brands: 'Linea Verde' }[form.kind] ?? ''),
);
function preview(value: string) {
    return value.replace(/\{(nome|categoria|prodotto|negozio|marchio)\}/g, (_, key) =>
        key === 'negozio'
            ? props.store || 'Negozio'
            : key === 'marchio' && form.kind === 'products'
              ? 'Linea Verde'
              : example.value,
    );
}
const checks = ref<string[]>([]);
const busy = ref(false);
async function inspect() {
    if (busy.value) return;
    busy.value = true;
    checks.value = [];
    const targets = ['/', '/products'];
    if (props.diagnostics.sample) targets.push('/products/' + encodeURIComponent(props.diagnostics.sample));
    for (const path of [...targets, '/sitemap.xml']) {
        try {
            const response = await fetch(path, {
                credentials: 'omit',
                cache: 'no-store',
                redirect: 'error',
                signal: AbortSignal.timeout(8000),
            });
            if (path === '/sitemap.xml') {
                if (!props.indexing && response.status === 404) {
                    checks.value.push('Sitemap disabilitata come previsto.');
                    continue;
                }
                const xml = new DOMParser().parseFromString(await response.text(), 'application/xml');
                const maps = Array.from(xml.getElementsByTagName('loc'));
                checks.value.push(
                    response.ok && maps.length && !xml.querySelector('parsererror')
                        ? 'Indice sitemap valido · ' + maps.length + ' mappe'
                        : 'Indice sitemap non disponibile o non valido · HTTP ' + response.status,
                );
                continue;
            }
            if (!response.ok) {
                checks.value.push(path + ' · HTTP ' + response.status);
                continue;
            }
            const doc = new DOMParser().parseFromString(await response.text(), 'text/html');
            const rendered = !!doc.querySelector('#app')?.childElementCount;
            const missing = doc.querySelectorAll('#app img:not([alt]),#app img[alt=""]').length;
            checks.value.push(
                [
                    path,
                    response.headers.get('X-Robots-Tag') ?? 'Direttiva robots assente',
                    rendered ? 'SSR attivo' : 'HTML senza contenuto SSR',
                    doc.querySelector('link[rel="canonical"]') ? 'Canonical presente' : 'Canonical assente',
                    ...(rendered ? ['Immagini con alt vuoto o assente ' + missing] : []),
                ].join(' · '),
            );
        } catch {
            checks.value.push(path + ' · Verifica non riuscita');
        }
    }
    busy.value = false;
}
</script>
<template>
    <Head title="SEO" />
    <PageHeader title="SEO" description="Visibilità sui motori di ricerca e metadati del catalogo." />
    <div class="grid gap-5">
        <Card title="Visibilità della vetrina" icon="settings">
            <template #actions
                ><Link href="/admin/settings" class="font-semibold text-mare-800">Impostazioni negozio</Link></template
            >
            <p>
                {{ indexing ? 'Indicizzazione consentita' : 'Indicizzazione disattivata' }} ·
                {{ maintenance ? 'In manutenzione' : 'Manutenzione disattivata' }} ·
                {{ origin || 'Indirizzo pubblico mancante' }}
            </p>
            <div class="grid grid-cols-2 gap-3 lg:grid-cols-5">
                <div
                    v-for="[label, count] in [
                        ['Prodotti pubblici', diagnostics.products],
                        ['Senza descrizione SEO', diagnostics.missing],
                        ['Con titolo duplicato', diagnostics.duplicates],
                        ['Senza foto principale', diagnostics.images],
                        ['Prodotti non pubblici', diagnostics.hidden],
                    ]"
                    :key="String(label)"
                    class="rounded-lg bg-zinc-50 p-3"
                >
                    <div class="text-xl font-semibold tabular-nums">{{ count }}</div>
                    <span class="text-sm">{{ label }}</span>
                </div>
            </div>
            <p class="text-xs text-zinc-600">
                I conteggi usano i campi originali dei prodotti pubblici prima dei modelli e delle traduzioni. In
                assenza di titolo SEO si considera il nome.
            </p>
            <div>
                <Button variant="secondary" :disabled="busy" @click="inspect">{{
                    busy ? 'Verifica in corso…' : 'Verifica HTML e sitemap'
                }}</Button>
            </div>
            <ul aria-live="polite" class="space-y-1 text-sm">
                <li v-for="line in checks" :key="line">{{ line }}</li>
            </ul>
            <p v-if="checks.length" class="text-xs text-zinc-600">
                Campione pubblico senza sessione. Le immagini decorative possono avere un testo alternativo vuoto.
            </p>
        </Card>
        <Card title="Modelli e singole pagine" icon="pencil">
            <form method="get" :action="url" class="flex flex-wrap items-end gap-3">
                <label
                    >Sezione<select name="kind" class="form-field">
                        <option v-for="[key, name] in kinds" :key="key" :value="key" :selected="key === form.kind">
                            {{ name }}
                        </option>
                    </select></label
                >
                <label
                    >Lingua<select name="locale" class="form-field">
                        <option value="it" :selected="form.locale === 'it'">Italiano</option>
                        <option value="en" :selected="form.locale === 'en'">Inglese</option>
                    </select></label
                >
                <label class="grow"
                    >Slug facoltativo<input
                        class="form-field"
                        name="slug"
                        :value="form.slug"
                        placeholder="Lascia vuoto per il modello della sezione"
                        maxlength="160"
                /></label>
                <Button type="submit" variant="secondary">Apri</Button>
            </form>
            <form
                class="grid gap-4 border-t border-zinc-200 pt-4"
                @submit.prevent="form.put(url, { preserveState: 'errors', preserveScroll: true })"
            >
                <h2 class="font-semibold">
                    {{ kinds.find(([id]) => id === form.kind)?.[1] }} · {{ form.locale.toUpperCase() }} ·
                    {{ form.slug || 'Modello generale' }}
                </h2>
                <p class="text-sm">
                    I campi compilati nella scheda prodotto hanno priorità. Seguono le impostazioni del singolo slug e
                    infine il modello generale. Lascia vuoto un campo per ereditare il valore successivo.
                </p>
                <p class="text-sm">
                    Variabili disponibili
                    <code
                        v-for="token in variables"
                        :key="token"
                        class="ml-1 inline-block rounded bg-zinc-100 px-2 py-1"
                        >{{ token }}</code
                    >
                </p>
                <fieldset class="grid gap-3" :disabled="form.processing || !can('settings.write')">
                    <label
                        >Titolo SEO<input
                            v-model="form.title"
                            class="form-field"
                            maxlength="120"
                            placeholder="{nome} – {negozio}"
                    /></label>
                    <label
                        >Descrizione SEO<textarea
                            v-model="form.description"
                            class="form-field"
                            rows="3"
                            maxlength="320"
                        />
                    </label>
                </fieldset>
                <div class="rounded-lg border border-zinc-200 p-4 wrap-anywhere">
                    <p class="text-xs text-zinc-500">Esempio con valori illustrativi</p>
                    <p class="mt-2 text-sm">{{ origin }}/{{ form.kind }}/{{ form.slug || 'esempio' }}</p>
                    <p class="text-lg text-mare-800">{{ preview(form.title) || example }}</p>
                    <p class="text-sm">{{ preview(form.description) || 'Nessuna descrizione impostata qui.' }}</p>
                </div>
                <Alert v-for="error in form.errors" :key="error" tone="error">{{ error }}</Alert>
                <div v-if="can('settings.write')">
                    <Button type="submit" :disabled="form.processing || !form.isDirty">Salva impostazioni SEO</Button>
                </div>
            </form>
        </Card>
    </div>
</template>
