<script setup lang="ts">
import { Head, router } from '@inertiajs/vue3';
import { computed, onMounted, onBeforeUnmount, ref, watch, useTemplateRef } from 'vue';
import Alert from '../../../components/Alert.vue';
import Button from '../../../components/Button.vue';
import Icon from '../../../components/Icon.vue';
import type { IconName } from '../../../components/icons';
import PageHeader from '../../../components/PageHeader.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import HomeSections from '../../../components/catalog/HomeSections.vue';
import HomeSectionEditor from '../../../components/admin/HomeSectionEditor.vue';
import { useAdminLanguage } from '../../../composables/adminLanguage';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { ordered, useRegistry, type StoreLanguages } from '../../../composables/storeLanguage';
import { JsonFieldError, jsonRequest } from '../../../types/requests';
import {
    homePath,
    section,
    blankCopy,
    seconds,
    localDate,
    type CopyIssue,
    type Section,
    type Design,
    type HomeEditor,
    type Kind,
    type Mode,
    type Options,
    type RenderedBlock,
    type Version,
} from '../../../types/homepage';

const props = defineProps<
    Options & {
        actor: number;
        editor: HomeEditor;
        initial: Design | null;
        templates: Design[] | null;
        offline: boolean;
        canShare: boolean;
        standard: { banners: boolean; products: boolean };
        languages: StoreLanguages;
        storeName: string;
        styleSettings: { theme_id: string; palette: string; typography: string; density: string };
    }
>();
const { t } = useAdminLanguage();
const { languageNames } = useRegistry();
const can = useAdminPermissions();
const write = can('pages.write');
const kinds: Record<Kind | 'quote', { label: string; icon: IconName }> = {
    banners: { label: t('Banner', 'Banners'), icon: 'flag' },
    products: { label: t('Prodotti', 'Products'), icon: 'package' },
    categories: { label: t('Categorie', 'Categories'), icon: 'hierarchy' },
    brands: { label: t('Marchi', 'Brands'), icon: 'tag' },
    columns: { label: t('Testo, immagini e pulsanti', 'Text, images and buttons'), icon: 'columns' },
    faq: { label: 'FAQ', icon: 'chat' },
    divider: { label: t('Separatore', 'Divider'), icon: 'minus' },
    quote: { label: t('Richiedi un preventivo', 'Request a quote'), icon: 'quote' },
};
const modes: Record<Mode, string> = {
    draft: t('Bozza', 'Draft'),
    published: t('Pubblicazione', 'Publication'),
    standard: 'Standard',
    scheduled: t('Campagna', 'Campaign'),
    template: t('Modello centrale', 'Central template'),
};
const languages = [...new Set(['it', ...ordered(props.languages)])].map((value) => ({
    value,
    label: languageNames[value] ?? value,
}));
const locale = ref(props.languages.primary);
const state = ref(props.editor);
const now = ref(state.value.server_time);
const live = computed(() => {
    const { timeline: history, base } = state.value;
    return (
        history.find((v) => v.mode === 'scheduled' && v.starts_at <= now.value && now.value < v.ends_at) ??
        history.find((v) => v.revision === base)
    );
});
let clock: ReturnType<typeof setTimeout>;
let clockOffset = 0;
function refreshCampaign() {
    clearTimeout(clock);
    const time = Date.now() + clockOffset;
    now.value = Math.floor(time / 1000);
    let next = Infinity;
    for (const version of state.value.timeline) {
        if (version.starts_at > now.value) next = Math.min(next, version.starts_at);
        if (version.ends_at > now.value) next = Math.min(next, version.ends_at);
    }
    if (Number.isFinite(next)) clock = setTimeout(refreshCampaign, Math.min(next * 1000 - time, 86400000));
}
function syncClock() {
    clockOffset = state.value.server_time * 1000 - Date.now();
    refreshCampaign();
}
const catalog = section('products', 'Dal catalogo', 'From the catalogue');
const latest = { ...section('products', 'Nuovi arrivi', 'New arrivals'), source: 'new', limit: 4 };
const promotions = {
    ...section('products', 'In promozione', 'Special offers'),
    source: 'promotions',
    layout: 'carousel',
};
const brands = section('brands', 'I nostri marchi', 'Our brands');
const categories = section('categories', 'Scegli per categoria', 'Shop by category');
const intro = section('columns');
intro.tiles[0].copy.it = {
    title: 'Personalizza la tua fornitura',
    text: 'Scegli il prodotto per la tua azienda.',
    button: 'Sfoglia il catalogo',
    href: '/products',
    alt: '',
};
intro.tiles[0].copy.en = {
    title: 'Customise your order',
    text: 'Choose products for your business.',
    button: 'Browse the catalogue',
    href: '/products',
    alt: '',
};
intro.tone = 'brand';
const standard: Design = {
    name: 'Home page',
    sections: [...(props.standard.banners ? [section('banners')] : []), ...(props.standard.products ? [catalog] : [])],
};
const presets: Design[] = [
    { name: t('Pagina vuota', 'Blank page'), sections: [] },
    { name: t('Home standard', 'Default home'), sections: standard.sections },
    { name: t('Catalogo professionale', 'Professional catalogue'), sections: [categories, brands, catalog, intro] },
    {
        name: t('Gadget promozionali', 'Promotional gifts'),
        sections: [section('banners'), promotions, categories, latest],
    },
    {
        name: t('Abbigliamento da lavoro', 'Workwear'),
        sections: [section('banners'), categories, brands, latest, intro],
    },
    { name: t('Tipografia', 'Print shop'), sections: [intro, categories, section('banners'), catalog] },
    { name: t('Vetrina essenziale', 'Minimal storefront'), sections: [latest, brands] },
];
function clone<T>(value: T): T {
    return JSON.parse(JSON.stringify(value)) as T;
}
function normalize(value: Design): Design {
    const item = clone(value);
    for (const s of item.sections) {
        s.copy ??= {};
        s.banners ??= [];
        s.categories ??= [];
        s.brands ??= [];
        s.products ??= [];
        s.tiles ??= [];
        for (const tile of s.tiles) tile.copy ??= {};
    }
    return item;
}
const page = ref(normalize(props.initial ?? standard));
const saved = ref(JSON.stringify(page.value));
const savedRevision = ref<number | undefined>(state.value.initial_revision || undefined);
const dirty = computed(
    () => write && (JSON.stringify(page.value) !== saved.value || period.value !== savedPeriod.value),
);
const restrictedMedia = computed(
    () => !can('media.read') && page.value.sections.some((s) => s.tiles.some((tile) => tile.image || tile.mobile)),
);
const selected = ref(0);
const current = computed(() => page.value.sections[selected.value]);
const adding = ref(false);
const panel = ref<'' | 'history' | 'templates' | 'schedule' | 'publish' | 'standard' | 'template'>('');
const start = ref('');
const end = ref('');
const replacing = ref(0);
const period = computed(() => JSON.stringify([start.value, end.value, replacing.value]));
const savedPeriod = ref(period.value);
const conflict = ref(false);
const storageError = ref(false);
const recovered = ref(false);
const recoveryKey = 'home-editor:v1:' + props.actor;
function remember() {
    if (!write || !mounted.value) return;
    try {
        if (!dirty.value) sessionStorage.removeItem(recoveryKey);
        else
            sessionStorage.setItem(
                recoveryKey,
                JSON.stringify({
                    revision: state.value.visible_revision,
                    design: page.value,
                    start: start.value,
                    end: end.value,
                    replace: replacing.value,
                    conflict: conflict.value,
                }),
            );
        storageError.value = false;
    } catch {
        storageError.value = true;
    }
}
function recover() {
    if (!write) return;
    try {
        const raw = sessionStorage.getItem(recoveryKey);
        if (!raw) return;
        const snapshot = JSON.parse(raw);
        if (
            !Array.isArray(snapshot.design?.sections) ||
            snapshot.design.sections.some((s: Section) => !Object.hasOwn(kinds, s.kind))
        )
            return;
        page.value = normalize(snapshot.design);
        start.value = snapshot.start;
        end.value = snapshot.end;
        replacing.value = snapshot.replace;
        conflict.value = snapshot.conflict || snapshot.revision !== state.value.visible_revision;
        recovered.value = true;
    } catch {
        storageError.value = true;
    }
}
function resetRecovery() {
    if (!guard()) return;
    try {
        sessionStorage.removeItem(recoveryKey);
    } catch {
        storageError.value = true;
    }
    saved.value = JSON.stringify(page.value);
    savedPeriod.value = period.value;
    window.location.reload();
}
watch([page, period, saved, savedPeriod, conflict], remember, { deep: true });
const busy = ref(false);
const notice = ref('');
const error = ref('');
const copyIssue = ref<CopyIssue>();
const previewError = ref('');
const blocks = ref<RenderedBlock[]>([]);
const pending = ref(false);
const mounted = ref(false);
const sizes = [
    { name: 'Desktop', width: 1152 },
    { name: 'Tablet', width: 768 },
    { name: 'Mobile', width: 375 },
];
const width = ref(1152);
const previewBlocks = computed(() =>
    blocks.value.filter((block) => !block.device || block.device === (width.value === 375 ? 'mobile' : 'desktop')),
);
const holder = useTemplateRef('holder');
const available = ref(0);
const zoom = computed(() => (available.value ? Math.min(1, available.value / width.value) : 1));
const drag = ref<number | null>(null);
const hovered = ref<number | null>(null);
const guard = () => !dirty.value || window.confirm(t('Scartare le modifiche non salvate?', 'Discard unsaved changes?'));
const beforeLeave = (event: BeforeUnloadEvent) => {
    if (dirty.value) {
        event.preventDefault();
        event.returnValue = true;
    }
};
let observer: ResizeObserver | undefined;
let unsubscribe: (() => void) | undefined;
onMounted(() => {
    mounted.value = true;
    recover();
    syncClock();
    document.addEventListener('visibilitychange', refreshCampaign);
    observer = new ResizeObserver(([entry]) => {
        if (entry) available.value = entry.contentRect.width;
    });
    if (holder.value) observer.observe(holder.value);
    window.addEventListener('beforeunload', beforeLeave);
    unsubscribe = router.on('before', () => {
        if (!guard()) return false;
        if (dirty.value) {
            try {
                sessionStorage.removeItem(recoveryKey);
            } catch {
                storageError.value = true;
            }
        }
    });
});
onBeforeUnmount(() => {
    clearTimeout(clock);
    document.removeEventListener('visibilitychange', refreshCampaign);
    observer?.disconnect();
    unsubscribe?.();
    window.removeEventListener('beforeunload', beforeLeave);
});
watch(
    [() => page.value.sections, locale, mounted],
    (_, __, cleanup) => {
        if (!mounted.value) return;
        const controller = new AbortController();
        pending.value = true;
        previewError.value = '';
        const timer = setTimeout(async () => {
            try {
                const next = await jsonRequest<RenderedBlock[]>(
                    homePath + '/preview',
                    'post',
                    { sections: page.value.sections, locale: locale.value },
                    controller.signal,
                );
                if (!controller.signal.aborted) blocks.value = next;
            } catch (e) {
                if (!controller.signal.aborted) {
                    previewError.value = (e as Error).message;
                }
            } finally {
                if (!controller.signal.aborted) pending.value = false;
            }
        }, 300);
        cleanup(() => {
            clearTimeout(timer);
            controller.abort();
        });
    },
    { deep: true },
);
watch(
    page,
    (next, previous) => {
        if (next === previous) notice.value = '';
        if (copyIssue.value) {
            copyIssue.value = undefined;
            error.value = '';
        }
    },
    { deep: true },
);
function toggle(key: typeof panel.value) {
    panel.value = panel.value === key ? '' : key;
    error.value = '';
    notice.value = '';
}
function add(kind: Kind | 'quote') {
    const item = section(kind === 'quote' ? 'columns' : kind);
    if (kind === 'quote') {
        item.tone = 'brand';
        item.tiles[0].copy = {
            it: { ...blankCopy(), button: 'Richiedi un preventivo' },
            en: { ...blankCopy(), button: 'Request a quote' },
        };
    }
    page.value.sections.push(item);
    selected.value = page.value.sections.length - 1;
    adding.value = false;
}
function duplicate() {
    if (!current.value) return;
    page.value.sections.splice(selected.value + 1, 0, clone(current.value));
    selected.value++;
}
function move(from: number, to: number) {
    const rows = page.value.sections;
    if (!write || busy.value || !rows[from] || !rows[to]) return;
    rows.splice(to, 0, rows.splice(from, 1)[0]);
    selected.value = to;
}
function drop(to: number) {
    if (drag.value !== null) move(drag.value, to);
    drag.value = null;
    hovered.value = null;
}
function remove() {
    if (!window.confirm(t('Rimuovere questa sezione dalla bozza?', 'Remove this section from the draft?'))) return;
    page.value.sections.splice(selected.value, 1);
    selected.value = Math.max(0, selected.value - 1);
}
function load(design: Design, row?: Version, editCampaign = false) {
    if (!guard()) return;
    page.value = normalize(design);
    start.value = localDate(row?.starts_at ?? 0);
    end.value = localDate(row?.ends_at ?? 0);
    replacing.value = editCampaign && row ? row.revision : 0;
    recovered.value = false;
    selected.value = 0;
    panel.value = editCampaign ? 'schedule' : '';
    adding.value = false;
    notice.value = t(
        'Composizione caricata nell’editor. Salva o pubblica per applicarla.',
        'Design loaded in the editor. Save or publish to apply it.',
    );
}
function locateField(issue: JsonFieldError) {
    const match =
        /^sections\.(\d+)(?:\.tiles\.(\d+))?\.(?:copy\.([^.]+)\.)?(href|title|text|alt|button|image|mobile)$/.exec(
            issue.field,
        );
    if (!match) return;
    const section = Number(match[1]);
    const tile = match[2] === undefined ? null : Number(match[2]);
    const language = match[3] ?? locale.value;
    if (!page.value.sections[section] || !languages.some((option) => option.value === language)) return;
    selected.value = section;
    locale.value = language;
    copyIssue.value = { section, tile, locale: language, field: match[4], message: issue.message };
}
async function request(action: () => Promise<void>) {
    if (busy.value) return;
    error.value = '';
    copyIssue.value = undefined;
    notice.value = '';
    busy.value = true;
    try {
        await action();
    } catch (e) {
        error.value = (e as Error).message;
        if (e instanceof JsonFieldError) {
            if (e.field === 'conflict') conflict.value = true;
            locateField(e);
        }
    } finally {
        busy.value = false;
    }
}
function acceptRevision(updated: HomeEditor) {
    if (updated.revision <= state.value.revision)
        throw new Error(
            t('Un altro utente ha modificato la home. Ricarica la pagina.', 'The home page changed. Reload the page.'),
        );
    state.value = updated;
    conflict.value = false;
    syncClock();
}
function save(mode: Mode, fork = false) {
    if (conflict.value && !fork) {
        panel.value = '';
        return;
    }
    const design = mode === 'standard' ? clone(standard) : clone(page.value);
    void request(async () => {
        const revision = state.value.revision;
        const updated = await jsonRequest<HomeEditor>(homePath + '/versions', 'post', {
            ...design,
            revision,
            mode,
            fork,
            replace: mode === 'scheduled' ? replacing.value : 0,
            starts_at: mode === 'scheduled' ? seconds(start.value) : 0,
            ends_at: mode === 'scheduled' ? seconds(end.value) : 0,
        });
        acceptRevision(updated);
        if (mode === 'standard') {
            page.value = normalize(standard);
            selected.value = 0;
        }
        if (mode !== 'draft') {
            start.value = '';
            end.value = '';
            replacing.value = 0;
        }
        savedPeriod.value = period.value;
        recovered.value = false;
        saved.value = JSON.stringify(design);
        savedRevision.value = updated.revision;
        panel.value = '';
        notice.value =
            mode === 'draft'
                ? t('Bozza salvata. La vetrina non è cambiata.', 'Draft saved. The storefront is unchanged.')
                : mode === 'scheduled'
                  ? t('Campagna programmata.', 'Campaign scheduled.')
                  : mode === 'template'
                    ? t('Modello condiviso con i negozi.', 'Template shared with stores.')
                    : t('Home permanente aggiornata.', 'Permanent home page updated.');
    });
}
function storeVersion(row: Version, editCampaign = false) {
    void request(async () =>
        load(
            row.mode === 'standard' ? standard : await jsonRequest<Design>(homePath + '/versions/' + row.revision),
            row,
            editCampaign,
        ),
    );
}
function historyPage(index: number) {
    void request(async () => {
        const next = await jsonRequest<HomeEditor>(homePath + '/versions?page=' + index);
        if (next.visible_revision !== state.value.visible_revision) {
            if (dirty.value) {
                conflict.value = true;
                return;
            }
            window.location.reload();
            return;
        }
        state.value = next;
        syncClock();
    });
}
function cleanHistory() {
    if (
        !window.confirm(
            t(
                'Eliminare definitivamente le vecchie versioni non protette? Le immagini non più usate potranno essere rimosse dalla libreria.',
                'Permanently delete unprotected older versions? Unused images will be released in the library.',
            ),
        )
    )
        return;
    void request(async () => {
        acceptRevision(
            await jsonRequest<HomeEditor>(homePath + '/archive', 'delete', { revision: state.value.revision }),
        );
        notice.value = t('Storico ripulito.', 'History cleaned up.');
    });
}
function discard(row: Version) {
    if (
        !window.confirm(
            t(
                'Eliminare questa versione e la sua eventuale programmazione?',
                'Delete this version and any related schedule?',
            ),
        )
    )
        return;
    void request(async () => {
        const updated = await jsonRequest<HomeEditor>(homePath + '/versions/' + row.revision, 'delete', {
            revision: state.value.revision,
        });
        acceptRevision(updated);
        if (replacing.value === row.revision) replacing.value = 0;
        if (savedRevision.value === row.revision) {
            savedRevision.value = undefined;
            saved.value = '';
        }
        notice.value = t('Versione rimossa.', 'Version removed.');
    });
}
function title(s: Section) {
    return (
        s.copy[locale.value]?.title ||
        s.copy[props.languages.primary]?.title ||
        s.copy.it?.title ||
        s.tiles[0]?.copy[locale.value]?.title ||
        s.tiles[0]?.copy.it?.title ||
        s.tiles[0]?.copy[locale.value]?.button ||
        s.tiles[0]?.copy.it?.button ||
        kinds[s.kind].label
    );
}
</script>

<template>
    <Head title="Home page" />
    <PageHeader
        title="Home page"
        :description="t('In vetrina', 'Live') + ' · ' + (live ? live.name + ' · v' + live.revision : 'Standard')"
    >
        <template #badges
            ><span v-if="dirty" class="rounded-full bg-amber-100 px-2 py-1 text-xs text-amber-900">{{
                t('Modifiche da salvare', 'Unsaved changes')
            }}</span></template
        >
        <template #actions>
            <Button variant="secondary" icon="layers" :disabled="busy" @click="toggle('templates')">{{
                t('Modelli', 'Templates')
            }}</Button>
            <Button variant="secondary" icon="history" :disabled="busy" @click="toggle('history')">{{
                t('Versioni', 'Versions')
            }}</Button>
            <template v-if="write">
                <Button variant="secondary" :disabled="busy || restrictedMedia || conflict" @click="save('draft')">{{
                    t('Salva bozza', 'Save draft')
                }}</Button>
                <Button
                    variant="secondary"
                    :disabled="busy || restrictedMedia || conflict"
                    @click="toggle('schedule')"
                    >{{ t('Programma', 'Schedule') }}</Button
                >
                <Button icon="check" :disabled="busy || restrictedMedia || conflict" @click="toggle('publish')">{{
                    t('Pubblica', 'Publish')
                }}</Button>
            </template>
        </template>
    </PageHeader>
    <Alert v-if="error" tone="error">{{ error }}</Alert>
    <Alert v-else-if="notice" tone="success">{{ notice }}</Alert>
    <Alert v-if="storageError" tone="warning">{{
        t(
            'Recupero locale non disponibile. Salva una bozza prima di uscire.',
            'Local recovery unavailable. Save a draft before leaving.',
        )
    }}</Alert>
    <div
        v-if="recovered || conflict"
        class="flex flex-wrap items-center gap-3 rounded-xl bg-amber-50 p-4 text-sm text-amber-900"
    >
        <p class="min-w-0 flex-1">
            {{
                conflict
                    ? t(
                          'Esiste una versione più recente. Salva il tuo lavoro come bozza personale per poterlo confrontare.',
                          'A newer version exists. Save your work as a private draft to compare it.',
                      )
                    : t('Modifiche recuperate da questa scheda.', 'Unsaved changes recovered from this tab.')
            }}
        </p>
        <Button v-if="conflict" :disabled="busy || restrictedMedia" @click="save('draft', true)">{{
            t('Salva come bozza personale', 'Save as private draft')
        }}</Button>
        <Button variant="secondary" :disabled="busy" @click="resetRecovery">{{
            t('Scarta e ricarica', 'Discard and reload')
        }}</Button>
    </div>
    <Alert v-if="restrictedMedia" tone="warning">{{
        t(
            'Serve l’accesso alla libreria media per vedere le immagini e salvare questa composizione.',
            'Media library access is required to view the images and save this design.',
        )
    }}</Alert>
    <Alert v-if="live?.mode === 'scheduled'">{{
        t(
            'È attiva una campagna. Le modifiche alla home permanente saranno visibili alla scadenza.',
            'A campaign is live. Changes to the permanent page apply when it ends.',
        )
    }}</Alert>
    <Card v-if="panel === 'templates'" :title="t('Carica una copia', 'Load a copy')" icon="layers">
        <div class="flex flex-wrap gap-2">
            <Button
                v-for="preset in presets"
                :key="preset.name"
                variant="secondary"
                size="sm"
                :disabled="busy"
                @click="load(preset)"
                >{{ preset.name }}</Button
            >
        </div>
        <Alert v-if="offline" tone="warning">{{
            t(
                'Modelli del centrale non disponibili. Puoi lavorare con quelli locali.',
                'Central templates unavailable. Local designs are still available.',
            )
        }}</Alert>
        <div v-if="templates?.length" class="flex flex-wrap items-center gap-2">
            <strong class="text-sm">{{ t('Dal centrale', 'From the central catalogue') }}</strong>
            <Button
                v-for="(preset, i) in templates"
                :key="i"
                variant="secondary"
                size="sm"
                :disabled="busy"
                @click="load(preset)"
                >{{ preset.name }}</Button
            >
        </div>
        <template #footer>
            <Button v-if="canShare" variant="secondary" :disabled="busy" @click="toggle('template')">{{
                t('Condividi come modello', 'Share as template')
            }}</Button>
            <Button v-if="write" variant="text" :disabled="busy" @click="toggle('standard')">{{
                t('Ripristina la home standard', 'Restore default home')
            }}</Button>
        </template>
    </Card>
    <Card v-else-if="panel === 'history'" :title="t('Versioni e campagne', 'Versions and campaigns')" icon="history">
        <p v-if="!state.history.length" class="text-sm text-zinc-600">
            {{ t('Non ci sono ancora versioni salvate.', 'No saved versions yet.') }}
        </p>
        <div class="max-h-80 divide-y divide-zinc-200 overflow-auto">
            <div v-for="v in state.history" :key="v.revision" class="flex flex-wrap items-center gap-2 py-2 text-sm">
                <div class="min-w-0 flex-1 wrap-anywhere">
                    <strong>v{{ v.revision }} · {{ v.name }}</strong> · {{ modes[v.mode] }}
                    <span v-if="v.superseded"> · {{ t('Sostituita', 'Replaced') }}</span>
                    <span v-if="v.revision === live?.revision" class="font-semibold text-mare-800">
                        · {{ t('In vetrina', 'Live') }}</span
                    >
                    <p class="text-xs text-zinc-600">
                        {{ new Date(v.created_at).toLocaleString() }}
                        <span v-if="v.starts_at">
                            · {{ localDate(v.starts_at).replace('T', ' ') }} →
                            {{ localDate(v.ends_at).replace('T', ' ') }}</span
                        >
                    </p>
                </div>
                <Button
                    v-if="write && v.mode === 'scheduled' && !v.superseded && v.ends_at > now"
                    size="sm"
                    :disabled="busy"
                    @click="storeVersion(v, true)"
                    >{{ t('Modifica campagna', 'Edit campaign') }}</Button
                >
                <Button size="sm" variant="secondary" :disabled="busy" @click="storeVersion(v)">{{
                    t('Apri copia', 'Open copy')
                }}</Button>
                <Button
                    v-if="write && v.revision !== state.base && (v.mode !== 'template' || canShare)"
                    variant="danger-text"
                    :disabled="busy"
                    @click="discard(v)"
                    >{{ t('Elimina', 'Delete') }}</Button
                >
            </div>
        </div>
        <div v-if="state.page || state.more" class="flex flex-wrap items-center gap-3 text-sm">
            <Button
                size="sm"
                variant="secondary"
                :disabled="busy || !state.page"
                @click="historyPage(state.page - 1)"
                >{{ t('Precedente', 'Previous') }}</Button
            >
            {{ state.page + 1 }}
            <Button
                size="sm"
                variant="secondary"
                :disabled="busy || !state.more"
                @click="historyPage(state.page + 1)"
                >{{ t('Successiva', 'Next') }}</Button
            >
        </div>
        <div v-if="write && state.prunable" class="grid gap-1 text-xs">
            <p>
                {{
                    t(
                        'Conserva le ultime 20 versioni, la home permanente, le campagne in corso e future, i modelli e la bozza più recente.',
                        'Keep the last 20 versions, permanent page, current and future campaigns, templates and latest draft.',
                    )
                }}
            </p>
            <Button variant="danger-text" size="sm" :disabled="busy || dirty" @click="cleanHistory"
                >{{ t('Elimina versioni precedenti', 'Delete older versions') }} ({{ state.prunable }})</Button
            >
        </div>
    </Card>
    <Card
        v-else-if="panel"
        :title="
            panel === 'schedule'
                ? modes.scheduled
                : panel === 'template'
                  ? modes.template
                  : panel === 'standard'
                    ? t('Ripristina la home standard', 'Restore default home')
                    : t('Pubblica questa home', 'Publish this home')
        "
    >
        <template v-if="panel === 'schedule'">
            <Alert v-if="replacing" tone="warning"
                >{{
                    t(
                        'Confermando sostituirai la campagna selezionata. La versione precedente resterà nello storico.',
                        'Confirm to replace the selected campaign. The previous version will remain in history.',
                    )
                }}
                · v{{ replacing }}</Alert
            >
            <p class="text-sm">
                {{
                    t(
                        'Le date seguono il fuso orario del dispositivo. Alla scadenza tornerà la home permanente.',
                        'Dates use the device time zone. The permanent page returns at the end.',
                    )
                }}
            </p>
            <div class="flex flex-wrap gap-3">
                <label class="grid gap-1 text-sm"
                    >{{ t('Inizio', 'Start') }}<input v-model="start" type="datetime-local" class="form-field"
                /></label>
                <label class="grid gap-1 text-sm"
                    >{{ t('Fine', 'End') }}<input v-model="end" type="datetime-local" class="form-field"
                /></label>
            </div>
        </template>
        <p v-else-if="panel === 'template'" class="text-sm">
            {{
                t(
                    'Condividi testi e struttura con tutti i negozi. Usa banner automatici e rimuovi immagini locali, date, selezioni manuali e sezioni nascoste.',
                    'Share content and structure with all stores. Use automatic banners and remove local images, dates, manual selections and hidden sections.',
                )
            }}
        </p>
        <p v-else-if="panel === 'standard'" class="text-sm">
            {{
                t(
                    'Torna alle impostazioni della vetrina e scarta eventuali modifiche non salvate. Le campagne restano programmate.',
                    'Use storefront defaults and discard unsaved changes. Campaign schedules remain active.',
                )
            }}
        </p>
        <p v-else class="text-sm">
            {{
                t(
                    'La versione corrente resterà nello storico. Le campagne programmate avranno la precedenza.',
                    'The current version stays in history. Scheduled campaigns take precedence.',
                )
            }}
        </p>
        <template #footer>
            <Button
                :disabled="busy"
                @click="
                    save(
                        panel === 'schedule'
                            ? 'scheduled'
                            : panel === 'template'
                              ? 'template'
                              : panel === 'standard'
                                ? 'standard'
                                : 'published',
                    )
                "
                >{{ t('Conferma', 'Confirm') }}</Button
            >
            <Button variant="text" :disabled="busy" @click="panel = ''">{{ t('Annulla', 'Cancel') }}</Button>
        </template>
    </Card>
    <div class="grid min-w-0 items-start gap-5 lg:grid-cols-[minmax(19rem,23rem)_minmax(0,1fr)]">
        <div class="grid min-w-0 gap-4">
            <Card :title="t('Sezioni', 'Sections') + ' · ' + page.sections.length" icon="layers">
                <template v-if="write" #actions
                    ><Button
                        variant="secondary"
                        size="sm"
                        icon="plus"
                        :disabled="busy || page.sections.length >= 32"
                        :aria-expanded="adding"
                        @click="adding = !adding"
                        >{{ t('Aggiungi', 'Add') }}</Button
                    ></template
                >
                <div v-if="adding" class="grid grid-cols-2 gap-2">
                    <button
                        v-for="(kind, key) in kinds"
                        :key="key"
                        class="flex items-center gap-2 rounded-lg bg-mare-50 p-2 text-left text-xs font-medium text-mare-900 hover:bg-mare-500/20"
                        type="button"
                        :disabled="busy"
                        @click="add(key)"
                    >
                        <Icon :name="kind.icon" size="md" />{{ kind.label }}
                    </button>
                </div>
                <ModelInput
                    id="home-name"
                    v-model="page.name"
                    :disabled="busy || !write"
                    :label="t('Nome della versione', 'Version name')"
                    :maxlength="100"
                />
                <p v-if="!page.sections.length" class="text-sm text-zinc-600">
                    {{ t('Aggiungi una sezione o apri un modello.', 'Add a section or choose a template.') }}
                </p>
                <div class="grid gap-1.5">
                    <div
                        v-for="(s, i) in page.sections"
                        :key="i"
                        :draggable="write && !busy"
                        class="flex min-w-0 items-center rounded-lg border p-1"
                        :class="[
                            selected === i ? 'border-mare-500 bg-mare-50 text-mare-900' : 'border-zinc-200',
                            hovered === i ? 'ring-2 ring-mare-500' : '',
                        ]"
                        @dragstart="drag = i"
                        @dragover.prevent="hovered = i"
                        @dragend="
                            drag = null;
                            hovered = null;
                        "
                        @drop.prevent="drop(i)"
                    >
                        <button
                            type="button"
                            class="flex min-w-0 flex-1 items-center gap-2 px-2 py-1.5 text-left"
                            :aria-pressed="selected === i"
                            @click="selected = i"
                        >
                            <Icon :name="kinds[s.kind].icon" size="md" class="shrink-0" />
                            <span
                                class="min-w-0 truncate text-sm font-medium"
                                :class="s.hidden ? 'line-through opacity-60' : ''"
                                >{{ title(s) }}</span
                            >
                        </button>
                        <template v-if="write">
                            <button
                                v-for="step in [-1, 1]"
                                :key="step"
                                class="size-8 shrink-0 rounded hover:bg-white disabled:opacity-25"
                                type="button"
                                :disabled="busy || !page.sections[i + step]"
                                :aria-label="
                                    (step === 1 ? t('Sposta giù', 'Move down') : t('Sposta su', 'Move up')) +
                                    ' ' +
                                    title(s)
                                "
                                @click="move(i, i + step)"
                            >
                                {{ step === 1 ? '↓' : '↑' }}
                            </button>
                            <button
                                type="button"
                                class="rounded px-2 py-2 text-xs text-mare-800 hover:underline"
                                :disabled="busy"
                                @click="s.hidden = !s.hidden"
                            >
                                {{ s.hidden ? t('Mostra', 'Show') : t('Nascondi', 'Hide') }}
                            </button>
                        </template>
                    </div>
                </div>
            </Card>
            <Card v-if="current" :title="kinds[current.kind].label" :icon="kinds[current.kind].icon">
                <template v-if="write" #actions>
                    <Button variant="text" :disabled="busy || page.sections.length >= 32" @click="duplicate">{{
                        t('Duplica', 'Duplicate')
                    }}</Button>
                    <Button
                        variant="danger-text"
                        icon="trash"
                        :disabled="busy"
                        :aria-label="t('Rimuovi sezione', 'Remove section')"
                        @click="remove"
                    />
                </template>
                <fieldset :disabled="busy || !write" class="grid min-w-0 gap-3">
                    <HomeSectionEditor
                        :key="selected + '-' + current.kind"
                        v-model="page.sections[selected]"
                        :options="props"
                        :locale="locale"
                        :copy-issue="
                            copyIssue?.section === selected && copyIssue.locale === locale ? copyIssue : undefined
                        "
                    />
                </fieldset>
            </Card>
        </div>
        <section class="grid min-w-0 gap-3 rounded-xl border border-zinc-200 bg-zinc-100 p-3 lg:sticky lg:top-4">
            <div class="flex flex-wrap items-center justify-between gap-2">
                <h2 class="text-sm font-semibold">{{ t('Anteprima', 'Preview') }}</h2>
                <div class="flex flex-wrap gap-1 rounded-lg bg-white p-1">
                    <button
                        v-for="size in sizes"
                        :key="size.name"
                        type="button"
                        :aria-pressed="width === size.width"
                        class="rounded-md px-2 py-1.5 text-xs font-semibold aria-pressed:bg-mare-800 aria-pressed:text-white"
                        @click="width = size.width"
                    >
                        {{ size.name }}
                    </button>
                </div>
                <FormSelect
                    id="home-locale"
                    v-model="locale"
                    :label="t('Lingua dei contenuti', 'Content language')"
                    :options="languages"
                />
            </div>
            <p class="text-xs text-zinc-600">
                {{
                    t(
                        'Prezzi ospite. I testi mancanti usano la lingua principale e poi quella di origine.',
                        'Guest pricing. Missing text falls back to the primary language and then the original language.',
                    )
                }}
            </p>
            <Alert v-if="previewError" tone="error">{{ previewError }}</Alert>
            <div ref="holder" class="max-h-[70vh] overflow-auto" :aria-busy="pending">
                <div
                    :inert="pending || !!previewError"
                    class="store-shell mx-auto grid gap-5 rounded-xl bg-white p-5 text-zinc-700"
                    :class="pending || previewError ? 'opacity-60' : ''"
                    :lang="locale"
                    :data-theme="styleSettings.theme_id"
                    :data-palette="styleSettings.palette"
                    :data-typography="styleSettings.typography"
                    :data-density="styleSettings.density"
                    :style="{ width: width + 'px', zoom }"
                >
                    <strong class="store-display border-b border-zinc-200 pb-4 text-xl">{{
                        storeName || 'Home page'
                    }}</strong>
                    <HomeSections
                        v-if="previewBlocks.length"
                        :blocks="previewBlocks"
                        preview
                        :mobile="width === 375"
                        :selected="selected"
                        @select="selected = $event"
                    />
                    <p v-else class="py-12 text-center">
                        {{
                            pending
                                ? t('Aggiornamento…', 'Updating…')
                                : t('Nessuna sezione visibile', 'No visible sections')
                        }}
                    </p>
                </div>
            </div>
        </section>
    </div>
</template>
