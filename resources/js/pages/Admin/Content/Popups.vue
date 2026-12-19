<script setup lang="ts">
import { Head, useForm } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import { useAdminLanguage } from '../../../composables/adminLanguage';
import type { Page } from '../../../types/catalog';
import type { PopupEntry } from '../../../types/popups';
import { mediaRef, previewUrl } from '../../../types/media';
import PageHeader from '../../../components/PageHeader.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import Alert from '../../../components/Alert.vue';
import PageNav from '../../../components/PageNav.vue';
import Card from '../../../components/Card.vue';
import Button from '../../../components/Button.vue';
import Badge from '../../../components/Badge.vue';
import FormSwitch from '../../../components/FormSwitch.vue';
import ImageField from '../../../components/media/ImageField.vue';
import PopupMessage from '../../../components/PopupMessage.vue';
const props = defineProps<{ popups: Page<PopupEntry>; canWrite: boolean; canReadMedia: boolean; timezone: string }>();
const { t, locale } = useAdminLanguage();
const path = '/admin/content/popups';
const title = t('Popup e messaggi', 'Popups and messages');
const formats = {
    modal: t('Finestra', 'Modal'),
    slide: t('Avviso laterale', 'Slide-in'),
    banner: t('Banner chiudibile', 'Dismissible banner'),
    fixed: t('Banner fisso', 'Permanent banner'),
};
const tones = {
    ocean: t('Blu notte', 'Midnight'),
    light: t('Bianco', 'White'),
    green: t('Verde', 'Green'),
    amber: t('Ambra', 'Amber'),
    red: t('Rosso', 'Red'),
};
const blank: PopupEntry = {
    id: 0,
    revision: 0,
    active: false,
    title: '',
    body: '',
    title_en: '',
    body_en: '',
    kind: 'modal',
    tone: 'ocean',
    priority: 0,
    delay: 3,
    starts: '',
    ends: '',
    href: '',
    targets: '',
    media_id: null,
};
const form = useForm<PopupEntry>({ ...blank });
const editing = ref(false);
const english = ref(false);
const image = computed({
    get: () => (form.media_id ? mediaRef(form.media_id) : ''),
    set: (v: string) => (form.media_id = v ? Number(v.slice(6)) : null),
});
const preview = computed(() => ({
    ...form,
    title: (english.value && form.title_en) || form.title,
    body: (english.value && form.body_en) || form.body,
}));
function open(item?: PopupEntry) {
    form.clearErrors();
    Object.assign(form, blank, item);
    english.value = false;
    editing.value = true;
    window.scrollTo(0, 0);
}
function done() {
    editing.value = false;
}
function save() {
    if (form.kind === 'fixed') form.delay = 0;
    const options = { onSuccess: done, onError: () => window.scrollTo(0, 0) };
    if (form.id) form.put(path + '/' + form.id, options);
    else form.post(path, options);
}
function remove() {
    if (!window.confirm(t('Eliminare definitivamente questo messaggio?', 'Permanently delete this message?'))) return;
    form.transform((data) => ({ revision: data.revision, confirm: true })).delete(path + '/' + form.id, {
        onSuccess: done,
        onFinish: () => form.transform((data) => data),
    });
}
</script>
<template>
    <Head :title="title" />
    <PageHeader
        :title="title"
        :description="
            t(
                'Per ogni formato viene mostrato il messaggio con priorità più alta. A parità di priorità prevale il più recente.',
                'The highest priority message wins per format. The newest wins ties.',
            )
        "
    >
        <template #actions>
            <Button v-if="!editing && canWrite" icon="plus" @click="open()">{{
                t('Nuovo messaggio', 'New message')
            }}</Button>
            <Button v-if="editing" variant="secondary" :disabled="form.processing" @click="done">{{
                t('Torna alla lista', 'Back to list')
            }}</Button>
        </template>
        <template v-if="!editing" #nav>
            <PageNav
                :label="t('Contenuti della vetrina', 'Storefront content')"
                :items="[
                    { label: t('Popup e messaggi', 'Popups and messages'), href: '/admin/content/popups' },
                    { label: t('Banner della home', 'Homepage banners'), href: '/admin/content/banners' },
                    { label: t('Pagine del negozio', 'Store pages'), href: '/admin/content/pages' },
                ]"
            />
        </template>
    </PageHeader>
    <Card v-if="!editing">
        <p v-if="!popups.data.length" class="py-8 text-center text-zinc-600">
            {{ t('Non ci sono ancora messaggi per la vetrina.', 'No storefront messages yet.') }}
        </p>
        <ul class="divide-y divide-zinc-200">
            <li v-for="row in popups.data" :key="row.id" class="flex flex-wrap items-center gap-4 py-4">
                <div class="min-w-0 flex-1 text-sm">
                    <button
                        class="line-clamp-2 text-left font-semibold wrap-anywhere text-mare-800 hover:underline"
                        @click="open(row)"
                    >
                        {{ row.title || row.body || t('Immagine', 'Image') + ' #' + row.id }}
                    </button>
                    <p class="text-zinc-600">
                        {{ formats[row.kind] }} · {{ t('Priorità', 'Priority') }} {{ row.priority || 0 }} ·
                        {{ row.targets?.split('\n').join(', ') || t('Tutte le pagine', 'All pages') }}
                    </p>
                    <p v-if="row.starts || row.ends" class="text-xs">
                        {{ row.starts?.replace('T', ' ') || '…' }} → {{ row.ends?.replace('T', ' ') || '…' }} ({{
                            timezone
                        }})
                    </p>
                </div>
                <Badge :variant="row.active ? 'cielo' : 'sabbia'">{{
                    row.active ? t('Attivato', 'Enabled') : t('Disattivato', 'Disabled')
                }}</Badge>
                <Button variant="secondary" @click="open(row)">{{
                    canWrite ? t('Modifica', 'Edit') : t('Dettagli', 'Details')
                }}</Button>
            </li>
        </ul>
        <CatalogPager :page="popups" :label="title" :locale="locale" />
    </Card>
    <form v-else class="grid items-start gap-5 xl:grid-cols-[3fr_2fr]" @submit.prevent="save">
        <fieldset :disabled="!canWrite || form.processing" class="grid min-w-0 gap-5">
            <Alert v-if="Object.keys(form.errors).length" tone="error"
                ><ul>
                    <li v-for="(error, field) in form.errors" :key="field">{{ error }}</li>
                </ul></Alert
            >
            <Card :title="form.id ? t('Modifica messaggio', 'Edit message') : t('Nuovo messaggio', 'New message')">
                <div class="grid gap-4 sm:grid-cols-2">
                    <label
                        >{{ t('Formato', 'Format')
                        }}<select v-model="form.kind" class="form-field">
                            <option v-for="(name, key) in formats" :key="key" :value="key">{{ name }}</option>
                        </select></label
                    >
                    <label
                        >{{ t('Sfondo', 'Background')
                        }}<select v-model="form.tone" class="form-field">
                            <option v-for="(name, key) in tones" :key="key" :value="key">{{ name }}</option>
                        </select></label
                    >
                </div>
                <label
                    >{{ t('Titolo', 'Title') }}<input v-model="form.title" class="form-field" maxlength="160"
                /></label>
                <label
                    >{{ t('Messaggio', 'Message')
                    }}<textarea
                        v-model="form.body"
                        class="form-field"
                        maxlength="5000"
                        rows="4"
                        :required="!form.media_id"
                    />
                </label>
                <details>
                    <summary class="cursor-pointer text-sm font-semibold text-mare-800">
                        {{ t('Traduzione inglese facoltativa', 'Optional English translation') }}
                    </summary>
                    <label
                        >{{ t('Titolo inglese', 'English title')
                        }}<input v-model="form.title_en" class="form-field" maxlength="160"
                    /></label>
                    <label
                        >{{ t('Messaggio inglese', 'English message')
                        }}<textarea v-model="form.body_en" class="form-field" maxlength="5000" rows="4" />
                    </label>
                </details>
                <ImageField
                    v-if="canReadMedia"
                    v-model="image"
                    :label="t('Immagine facoltativa', 'Optional image')"
                    :preview-only="!canWrite"
                />
                <label
                    >{{ t('Link “Scopri di più”', '“Learn more” link')
                    }}<input v-model.trim="form.href" class="form-field" placeholder="/promotions"
                /></label>
            </Card>
            <Card :title="t('Pubblicazione', 'Publication')">
                <FormSwitch v-model="form.active" :label="t('Attivo', 'Enabled')" />
                <label
                    >{{ t('Pagine di destinazione', 'Target pages')
                    }}<textarea
                        v-model="form.targets"
                        class="form-field"
                        rows="3"
                        :placeholder="t('Tutte le pagine', 'All pages')"
                    />
                </label>
                <p class="text-sm text-zinc-600">
                    {{
                        t(
                            'Lascia vuoto per tutto il negozio. Un percorso per riga, ad esempio / per la home, /cart per il carrello o /products/* per le schede prodotto.',
                            'Leave blank for the whole store. Enter one path per line, e.g. / for home, /cart for cart or /products/* for product pages.',
                        )
                    }}
                </p>
                <div class="grid gap-4 sm:grid-cols-2">
                    <label
                        >{{ t('Priorità', 'Priority')
                        }}<input
                            v-model.number="form.priority"
                            class="form-field"
                            type="number"
                            min="0"
                            max="9999"
                            required
                    /></label>
                    <label v-if="form.kind !== 'fixed'"
                        >{{ t('Ritardo in secondi', 'Delay in seconds')
                        }}<input
                            v-model.number="form.delay"
                            class="form-field"
                            type="number"
                            min="0"
                            max="600"
                            required
                    /></label>
                    <label
                        >{{ t('Inizio', 'Start')
                        }}<input v-model="form.starts" class="form-field" type="datetime-local"
                    /></label>
                    <label
                        >{{ t('Fine', 'End') }}<input v-model="form.ends" class="form-field" type="datetime-local"
                    /></label>
                </div>
                <p class="text-sm text-zinc-600">
                    {{ timezone }} · {{ t('Date facoltative.', 'Dates are optional.') }}
                </p>
            </Card>
        </fieldset>
        <div class="grid min-w-0 gap-4 xl:sticky xl:top-20">
            <Card :title="t('Anteprima', 'Preview')">
                <template #actions><FormSwitch v-model="english" label="EN" /></template>
                <div class="rounded-xl bg-zinc-100 p-3">
                    <PopupMessage
                        :item="preview"
                        preview
                        :english="english"
                        :image="canReadMedia ? previewUrl(image) : ''"
                    />
                </div>
                <p class="text-sm text-zinc-600">
                    {{
                        form.kind === 'fixed'
                            ? t('Sempre visibile sulle pagine selezionate.', 'Always visible on selected pages.')
                            : t(
                                  'Una volta per cliente e ogni 7 giorni per gli ospiti. Ogni salvataggio riavvia le visualizzazioni.',
                                  'Once per customer and every 7 days for guests. Saving resets views.',
                              )
                    }}
                </p>
                <template v-if="canWrite" #footer>
                    <Button type="submit" :disabled="form.processing">{{
                        t('Salva messaggio', 'Save message')
                    }}</Button>
                    <Button v-if="form.id" variant="danger-text" :disabled="form.processing" @click="remove">{{
                        t('Elimina', 'Delete')
                    }}</Button>
                </template>
            </Card>
        </div>
    </form>
</template>
<style scoped>
label:has(.form-field) {
    display: grid;
    gap: 0.375rem;
    font-size: 0.875rem;
    font-weight: 500;
    min-width: 0;
}
.form-field {
    font-weight: 400;
}
</style>
