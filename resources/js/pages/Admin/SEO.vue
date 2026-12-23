<script setup lang="ts">
import { useRegistry } from '../../composables/storeLanguage';
const { codes, languageNames } = useRegistry();
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { Head, Link, useForm } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import PageHeader from '../../components/PageHeader.vue';
import Card from '../../components/Card.vue';
import Button from '../../components/Button.vue';
import Alert from '../../components/Alert.vue';
import { useAdminPermissions } from '../../composables/adminPermissions';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    selection: { kind: string; locale: string; slug: string };
    target: number;
    record: { local_slug: string; exclude_missing: boolean; title: string; description: string; revision: number };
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
    ['products', tr('Prodotti', 'Products')],
    ['catalog', tr('Categorie', 'Categories')],
    ['brands', tr('Marchi', 'Brands')],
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
    () =>
        form.slug ||
        ({
            products: tr('Borsa in cotone', 'Cotton bag'),
            catalog: tr('Borse', 'Bags'),
            brands: tr('Linea Verde', 'Green Line'),
        }[form.kind] ??
            ''),
);
function preview(value: string) {
    return value.replace(/\{(nome|categoria|prodotto|negozio|marchio)\}/g, (_, key) =>
        key === 'negozio'
            ? props.store || tr('Negozio', 'Store')
            : key === 'marchio' && form.kind === 'products'
              ? tr('Green Line')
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
                    checks.value.push(tr('Sitemap disabilitata come previsto.', 'Sitemap disabled as expected.'));
                    continue;
                }
                const xml = new DOMParser().parseFromString(await response.text(), 'application/xml');
                const maps = Array.from(xml.getElementsByTagName('loc'));
                checks.value.push(
                    response.ok && maps.length && !xml.querySelector('parsererror')
                        ? tr('Indice sitemap valido', 'Valid sitemap index') + ' · ' + maps.length + ' mappe'
                        : tr(
                              'Indice sitemap non disponibile o non valido · HTTP',
                              'Sitemap index unavailable or invalid · HTTP',
                          ) +
                              ' ' +
                              response.status,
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
                    response.headers.get('X-Robots-Tag') ?? tr('Direttiva robots assente', 'Robots directive missing'),
                    rendered
                        ? tr('SSR attivo', 'SSR active')
                        : tr('HTML senza contenuto SSR', 'HTML without SSR content'),
                    doc.querySelector('link[rel="canonical"]') ? tr('Canonical present') : tr('Canonical absent'),
                    ...(rendered
                        ? [tr('Immagini con alt vuoto o assente', 'Images with empty or missing alt') + ' ' + missing]
                        : []),
                ].join(' · '),
            );
        } catch {
            checks.value.push(path + ' · ' + tr('Verifica non riuscita', 'Check failed'));
        }
    }
    busy.value = false;
}
</script>
<template>
    <Head title="SEO" />
    <PageHeader title="SEO" :description="tr('Visibility on search engines and metadata of the catalog.')" />
    <div class="grid gap-5">
        <Card :title="tr('Visibility of the showcase')" icon="settings">
            <template #actions
                ><Link href="/admin/settings" class="font-semibold text-mare-800">{{
                    tr('Store settings')
                }}</Link></template
            >
            <p>
                {{ indexing ? tr('Allowed indexing') : tr('Deactivated indexing') }} ·
                {{ maintenance ? tr('Maintenance [2]') : tr('Deactivated maintenance') }} ·
                {{ origin || tr('Indirizzo pubblico mancante', 'Public address missing') }}
            </p>
            <div class="grid grid-cols-2 gap-3 lg:grid-cols-5">
                <div
                    v-for="[label, count] in [
                        [tr('Prodotti pubblici', 'Public products'), diagnostics.products],
                        [tr('Senza descrizione SEO', 'Without SEO description'), diagnostics.missing],
                        [tr('Con titolo duplicato', 'With duplicate title'), diagnostics.duplicates],
                        [tr('Senza foto principale', 'Without main photo'), diagnostics.images],
                        [tr('Prodotti non pubblici', 'Non-public products'), diagnostics.hidden],
                    ]"
                    :key="String(label)"
                    class="rounded-lg bg-zinc-50 p-3"
                >
                    <div class="text-xl font-semibold tabular-nums">{{ count }}</div>
                    <span class="text-sm">{{ label }}</span>
                </div>
            </div>
            <p class="text-xs text-zinc-600">
                {{
                    tr(
                        'Counts use the original fields of public products before models and translations. In the absence of SEO title you consider the name.',
                    )
                }}
            </p>
            <div>
                <Button variant="secondary" :disabled="busy" @click="inspect">{{
                    busy ? tr('Check in progress…') : tr('HTML verification and sitemap')
                }}</Button>
            </div>
            <ul aria-live="polite" class="space-y-1 text-sm">
                <li v-for="line in checks" :key="line">{{ line }}</li>
            </ul>
            <p v-if="checks.length" class="text-xs text-zinc-600">
                {{ tr('Public sample without session. Decorative images can have an empty alternative text.') }}
            </p>
        </Card>
        <Card :title="tr('Models and single pages')" icon="pencil">
            <form method="get" :action="url" class="flex flex-wrap items-end gap-3">
                <label
                    >{{ tr('Section')
                    }}<select name="kind" class="form-field">
                        <option v-for="[key, name] in kinds" :key="key" :value="key" :selected="key === form.kind">
                            {{ name }}
                        </option>
                    </select></label
                >
                <label
                    >{{ tr('Language')
                    }}<select name="locale" class="form-field">
                        <option v-for="code in codes" :key="code" :value="code" :selected="form.locale === code">
                            {{ languageNames[code] }}
                        </option>
                    </select></label
                >
                <label class="grow"
                    >{{ tr('Optional Slug')
                    }}<input
                        class="form-field"
                        name="slug"
                        :value="form.slug"
                        :placeholder="tr('Leave empty for section model')"
                        maxlength="160"
                /></label>
                <Button type="submit" variant="secondary">{{ tr('Open') }}</Button>
            </form>
            <form
                class="grid gap-4 border-t border-zinc-200 pt-4"
                @submit.prevent="form.put(url, { preserveState: 'errors', preserveScroll: true })"
            >
                <h2 class="font-semibold">
                    {{ kinds.find(([id]) => id === form.kind)?.[1] }} · {{ form.locale.toUpperCase() }} ·
                    {{ form.slug || tr('Modello generale', 'General template') }}
                </h2>
                <p class="text-sm">
                    {{
                        tr(
                            'The fields compiled in the product sheet have priority. They follow the settings of the single slug and finally the general model.',
                        )
                    }}
                </p>
                <p class="text-sm">
                    {{ tr('Variables available') }}
                    <code
                        v-for="token in variables"
                        :key="token"
                        class="ml-1 inline-block rounded bg-zinc-100 px-2 py-1"
                        >{{ token }}</code
                    >
                </p>
                <fieldset class="grid gap-3" :disabled="form.processing || !can('settings.write')">
                    <label v-if="form.kind === 'products' && target"
                        >{{ tr('Slug tradotto facoltativo', 'Optional translated slug')
                        }}<input class="form-field" v-model="form.local_slug"
                    /></label>
                    <label v-if="!target"
                        ><input v-model="form.exclude_missing" type="checkbox" />
                        {{
                            tr(
                                'Escludi dalle ricerche le pagine senza traduzione',
                                'Exclude untranslated pages from search engines',
                            )
                        }}</label
                    >
                    <label
                        >{{ tr('SEO title')
                        }}<input
                            v-model="form.title"
                            class="form-field"
                            maxlength="120"
                            :placeholder="tr('{name} – {negotiation}')"
                    /></label>
                    <label
                        >{{ tr('SEO description')
                        }}<textarea v-model="form.description" class="form-field" rows="3" maxlength="320" />
                    </label>
                </fieldset>
                <div class="rounded-lg border border-zinc-200 p-4 wrap-anywhere">
                    <p class="text-xs text-zinc-500">{{ tr('Example with illustrative values') }}</p>
                    <p class="mt-2 text-sm">
                        {{ origin }}/{{ form.kind }}/{{ form.local_slug || form.slug || 'esempio' }}
                    </p>
                    <p class="text-lg text-mare-800">{{ preview(form.title) || example }}</p>
                    <p class="text-sm">
                        {{
                            preview(form.description) ||
                            tr('Nessuna descrizione impostata qui.', 'No description set here.')
                        }}
                    </p>
                </div>
                <Alert v-for="error in form.errors" :key="error" tone="error">{{ error }}</Alert>
                <div v-if="can('settings.write')">
                    <Button type="submit" :disabled="form.processing || !form.isDirty">{{
                        tr('Save SEO Settings')
                    }}</Button>
                </div>
            </form>
        </Card>
    </div>
</template>
