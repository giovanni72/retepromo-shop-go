<script setup lang="ts">
import { Head, Link, useForm, router } from '@inertiajs/vue3';
import { computed, ref, onMounted, onBeforeUnmount } from 'vue';
import type { Copy, Version } from '../../../types/homepage';
import { useAdminLanguage } from '../../../composables/adminLanguage';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { useRegistry } from '../../../composables/storeLanguage';
import Alert from '../../../components/Alert.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import PageHeader from '../../../components/PageHeader.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import FormTextarea from '../../../components/FormTextarea.vue';
type Row = { section: number; tile: number; hidden: boolean; faq: boolean; image: boolean; source: Copy; text: Copy };
const props = defineProps<{
    locale: string;
    version: number;
    versions: Version[];
    revision: number;
    primary: string;
    rows: Row[];
}>();
const { t } = useAdminLanguage();
const { languageNames } = useRegistry();
const can = useAdminPermissions();
const write = can('pages.write') && can('settings.write');
const title = t('Sezioni della home', 'Home page sections');
const path = '/admin/settings/translations/home';
const form = useForm({
    version: props.version,
    revision: props.revision,
    locale: props.locale,
    texts: props.rows.map((r) => ({ ...r.text })),
});
const search = ref('');
const rows = computed(() =>
    props.rows
        .map((r, i) => ({ ...r, i }))
        .filter((r) =>
            [...Object.values(r.source), ...Object.values(r.text)]
                .join(' ')
                .toLowerCase()
                .includes(search.value.trim().toLowerCase()),
        ),
);
function leave(event: MouseEvent) {
    if (form.isDirty && !window.confirm(t('Scartare le modifiche non salvate?', 'Discard unsaved changes?')))
        event.preventDefault();
}
function beforeLeave(event: BeforeUnloadEvent) {
    if (form.isDirty) event.preventDefault();
}
onMounted(() => window.addEventListener('beforeunload', beforeLeave));
onBeforeUnmount(() => window.removeEventListener('beforeunload', beforeLeave));
function save() {
    if (
        window.confirm(
            t(
                'Pubblicare le traduzioni in una nuova versione della home selezionata?',
                'Publish translations as a new version of the selected home page?',
            ),
        )
    )
        form.put(path, { preserveState: 'errors' });
}
function selectVersion(event: Event) {
    if (form.isDirty && !window.confirm(t('Scartare le modifiche non salvate?', 'Discard unsaved changes?'))) {
        (event.target as HTMLSelectElement).value = String(props.version);
        return;
    }
    router.get(path, { locale: props.locale, version: (event.target as HTMLSelectElement).value });
}
</script>
<template>
    <Head :title="title" />
    <PageHeader
        :title="title + ' · ' + languageNames[locale]"
        :description="
            t(
                'Traduci la home permanente o una campagna. Le bozze personali si modificano nell’editor.',
                'Translate the permanent home page or a campaign. Edit private drafts in the home editor.',
            )
        "
    >
        <template #actions>
            <Link class="text-sm underline" :href="'/admin/settings/translations?locale=' + locale" @click="leave">{{
                t('Lingue e traduzioni', 'Languages and translations')
            }}</Link>
            <Button v-if="write && version" :disabled="!form.isDirty || form.processing" @click="save">{{
                t('Pubblica traduzioni', 'Publish translations')
            }}</Button>
        </template>
    </PageHeader>
    <Alert v-if="Object.values(form.errors).length" tone="error">{{ Object.values(form.errors)[0] }}</Alert>
    <Alert v-if="!version">{{
        t(
            'Nessuna home personalizzata pubblicata o programmata.',
            'No custom home page has been published or scheduled.',
        )
    }}</Alert>
    <template v-else>
        <div class="grid gap-3 md:grid-cols-2">
            <label class="grid gap-1 text-sm"
                >{{ t('Versione', 'Version')
                }}<select class="form-field" :value="version" @change="selectVersion">
                    <option v-for="v in versions" :key="v.revision" :value="v.revision">
                        v{{ v.revision }} · {{ v.name }} ·
                        {{ v.mode === 'scheduled' ? t('Campagna', 'Campaign') : t('Pubblicazione', 'Publication') }}
                    </option>
                </select></label
            >
            <ModelInput id="home-search" v-model="search" :label="t('Cerca', 'Search')" type="search" />
        </div>
        <Card
            v-for="row in rows"
            :key="row.i"
            :title="
                t('Sezione', 'Section') +
                ' ' +
                (row.section + 1) +
                (row.tile >= 0
                    ? ' · ' + (row.faq ? t('Domanda', 'Question') : t('Colonna', 'Column')) + ' ' + (row.tile + 1)
                    : '') +
                (row.hidden ? ' · ' + t('Nascosta', 'Hidden entry') : '')
            "
        >
            <div class="grid gap-5 md:grid-cols-2">
                <div class="grid content-start gap-2 text-sm wrap-anywhere whitespace-pre-line">
                    <strong>{{ languageNames[primary] }}</strong>
                    <p v-for="(value, key) in row.source" :key="key">{{ value }}</p>
                </div>
                <fieldset class="grid min-w-0 gap-3" :lang="locale" :disabled="!write || form.processing">
                    <legend class="mb-2 text-sm font-semibold">{{ languageNames[locale] }}</legend>
                    <ModelInput
                        :id="'title-' + row.i"
                        v-model="form.texts[row.i].title"
                        :label="row.faq ? t('Domanda', 'Question') : t('Titolo', 'Title')"
                        :maxlength="150"
                    />
                    <FormTextarea
                        :id="'text-' + row.i"
                        v-model="form.texts[row.i].text"
                        :label="row.faq ? t('Risposta', 'Answer') : t('Testo', 'Text')"
                        rows="3"
                        maxlength="4000"
                    />
                    <template v-if="!row.faq">
                        <ModelInput
                            :id="'button-' + row.i"
                            v-model="form.texts[row.i].button"
                            :label="t('Testo pulsante', 'Button label')"
                            :maxlength="80"
                        />
                        <ModelInput
                            :id="'href-' + row.i"
                            v-model="form.texts[row.i].href"
                            :label="t('Destinazione', 'Destination')"
                            :maxlength="2048"
                        />
                    </template>
                    <ModelInput
                        v-if="row.image"
                        :id="'alt-' + row.i"
                        v-model="form.texts[row.i].alt"
                        :label="t('Testo alternativo', 'Alternative text')"
                        :maxlength="250"
                    />
                </fieldset>
            </div>
        </Card>
        <p v-if="!rows.length">{{ t('Nessun risultato', 'No results') }}</p>
    </template>
</template>
