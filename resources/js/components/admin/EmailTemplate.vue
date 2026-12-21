<script setup lang="ts">
import { useForm } from '@inertiajs/vue3';
import { computed, ref, watch } from 'vue';
import Alert from '../Alert.vue';
import Button from '../Button.vue';
import Card from '../Card.vue';
import FormCheckbox from '../FormCheckbox.vue';
import FormSelect from '../FormSelect.vue';
import ModelInput from '../catalog/ModelInput.vue';
import ImageField from '../media/ImageField.vue';
import { mediaRef } from '../../types/media';
import { useAdminPermissions } from '../../composables/adminPermissions';

export type Design = {
    accent: string;
    outer_background: string;
    align: string;
    width: number;
    art: boolean;
    art_style: string;
    help: boolean;
    footer: boolean;
    social: boolean;
    name: string;
    contact: string;
    phone: string;
    legal: string;
    instagram: string;
    facebook: string;
    linkedin: string;
    privacy: string;
};
export type TemplateSettings = { revision: number; logo_media_id: number | null; design: Design };
type Preview = { logo_width: string; subject: string; html: string; text: string; kind: string; locale: string };
const props = defineProps<{
    settings: TemplateSettings;
    defaults: Design;
    token: string;
    templates: { kind: string; label: string }[];
    preview: Preview;
    active: boolean;
}>();
const can = useAdminPermissions();
const path = '/admin/settings/email/template';
const form = useForm<TemplateSettings>({ ...props.settings, design: { ...props.settings.design } });
const logo = computed({
    get: () => (form.logo_media_id ? mediaRef(form.logo_media_id) : ''),
    set: (v: string) => {
        form.logo_media_id = v.startsWith('media:') ? Number(v.slice(6)) : null;
    },
});
const preview = ref(props.preview);
const logoWidth = computed(() => Number(preview.value.logo_width));
const kind = ref(props.preview.kind);
const locale = ref(props.preview.locale);
const mobile = ref(false);
const expanded = ref(false);
const busy = ref(false);
const error = ref('');
const fields = [
    { key: 'name', label: 'Nome del negozio', max: 100 },
    { key: 'contact', label: 'Email di assistenza', max: 254 },
    { key: 'phone', label: 'Telefono', max: 50 },
    { key: 'legal', label: 'Dati aziendali e partita IVA', max: 500 },
    { key: 'privacy', label: 'Informativa privacy', max: 500 },
    { key: 'instagram', label: 'Instagram', max: 500 },
    { key: 'facebook', label: 'Facebook', max: 500 },
    { key: 'linkedin', label: 'LinkedIn', max: 500 },
] as const;
const styles = { classic: 'Classico', line: 'Linea', stationery: 'Cartoleria', seal: 'Sigillo' };
const artwork = import.meta.glob<string>('../../../../mails/artwork/*.png', {
    eager: true,
    import: 'default',
    query: '?url',
});
const illustrationKind = computed(() =>
    ['verification', 'activation', 'reset', 'admin_reset', 'mockup', 'store_activation', 'store_handover'].includes(
        kind.value,
    )
        ? 'account'
        : 'order',
);
const toggles = [
    ['help', 'Mostra assistenza'],
    ['social', 'Mostra social'],
    ['footer', 'Mostra dati aziendali e privacy'],
] as const;
const colors = ['#0045e8', '#007762', '#723ac5', '#bd382d', '#19263b'];

watch(
    () => [props.active, kind.value, locale.value, form.data()],
    (_, __, cleanup) => {
        if (!props.active) return;
        const controller = new AbortController();
        busy.value = true;
        error.value = '';
        const timer = setTimeout(async () => {
            try {
                const response = await fetch(path + '/preview', {
                    method: 'POST',
                    headers: {
                        Accept: 'application/json',
                        'Content-Type': 'application/json',
                        'X-CSRF-TOKEN': props.token,
                    },
                    body: JSON.stringify({ ...form.data(), kind: kind.value, locale: locale.value }),
                    signal: controller.signal,
                });
                const data = await response.json();
                if (controller.signal.aborted) return;
                if (response.ok && data.html) preview.value = data;
                else
                    error.value = data.errors?.design?.[0] ?? 'Anteprima non disponibile. Controlla i valori inseriti.';
            } catch {
                if (!controller.signal.aborted) error.value = 'Impossibile aggiornare l’anteprima. Riprova.';
            } finally {
                if (!controller.signal.aborted) busy.value = false;
            }
        }, 250);
        cleanup(() => {
            clearTimeout(timer);
            controller.abort();
        });
    },
    { deep: true },
);
function save() {
    form.put(path, {
        preserveScroll: true,
        onSuccess: (page) => {
            const saved = page.props.emailTemplate as TemplateSettings;
            form.defaults(saved).reset();
        },
    });
}
function restore() {
    form.clearErrors();
    form.design = { ...props.defaults };
    if (can('media.read')) form.logo_media_id = null;
}
</script>
<template>
    <div class="grid min-w-0 items-start gap-4" :class="expanded ? '' : 'xl:grid-cols-[320px_minmax(0,1fr)]'">
        <Card v-show="!expanded" title="Personalizza il template" icon="envelope">
            <form class="grid gap-4 text-sm" @submit.prevent="save">
                <fieldset :disabled="!can('email.write') || form.processing" class="grid min-w-0 gap-4">
                    <div>
                        <ImageField
                            v-if="can('media.read')"
                            v-model="logo"
                            label="Logo dedicato alle email"
                            :error="form.errors.logo_media_id"
                            :preview-only="!can('email.write')"
                        />
                        <p class="mt-1 text-xs text-zinc-600">
                            Senza un logo dedicato viene usato quello del negozio o, se assente, il nome.
                        </p>
                    </div>
                    <label class="grid gap-2 font-semibold"
                        >Larghezza logo · {{ form.design.width }} px
                        <input
                            v-model.number="form.design.width"
                            type="range"
                            min="90"
                            max="240"
                            class="w-full accent-mare-700"
                        />
                    </label>
                    <p
                        v-if="!busy && !error && logoWidth > 0 && logoWidth < form.design.width * 2"
                        role="status"
                        class="text-xs text-amber-800"
                    >
                        Il logo è largo {{ logoWidth }} px. Per una resa nitida sugli schermi ad alta densità, scegli un
                        logo largo almeno {{ form.design.width * 2 }} px o riduci la larghezza di visualizzazione.
                    </p>
                    <FormSelect
                        id="email-align"
                        v-model="form.design.align"
                        label="Allineamento"
                        :options="[
                            { value: 'center', label: 'Centrale' },
                            { value: 'left', label: 'A sinistra' },
                            { value: 'right', label: 'A destra' },
                        ]"
                    />
                    <div class="grid gap-2 border-t border-zinc-200 pt-4">
                        <label class="font-semibold" for="email-accent">Colore principale</label>
                        <div class="flex flex-wrap items-center gap-2">
                            <button
                                v-for="color in colors"
                                :key="color"
                                type="button"
                                class="size-7 rounded-full border-2 border-white aria-pressed:ring-2 aria-pressed:ring-zinc-600"
                                :style="{ background: color }"
                                :aria-label="'Colore ' + color"
                                :aria-pressed="color === form.design.accent"
                                @click="form.design.accent = color"
                            />
                            <input
                                id="email-accent"
                                v-model="form.design.accent"
                                type="color"
                                class="h-8 w-10 cursor-pointer"
                            />
                        </div>
                        <label class="flex items-center justify-between font-semibold"
                            >Sfondo esterno (solo desktop)
                            <input
                                v-model="form.design.outer_background"
                                type="color"
                                class="h-8 w-10 cursor-pointer"
                            />
                        </label>
                        <div class="flex items-center gap-2 text-xs">
                            <button
                                type="button"
                                class="rounded border border-zinc-300 bg-white px-2 py-1 text-zinc-800"
                                @click="form.design.outer_background = '#ffffff'"
                            >
                                Bianco
                            </button>
                            <button
                                type="button"
                                class="rounded border border-zinc-300 bg-[#edf1f7] px-2 py-1 text-zinc-800"
                                @click="form.design.outer_background = '#edf1f7'"
                            >
                                Grigio chiaro
                            </button>
                        </div>
                        <p class="text-xs text-zinc-600">
                            Il contenuto resta bianco. La fascia del titolo usa una tonalità chiara del colore
                            principale.
                        </p>
                    </div>
                    <label class="flex items-center gap-2"
                        ><FormCheckbox v-model="form.design.art" />Mostra illustrazione</label
                    >
                    <fieldset v-if="form.design.art" class="min-w-0">
                        <legend class="mb-2 font-semibold">Stile illustrazione</legend>
                        <div class="grid grid-cols-2 gap-2">
                            <label
                                v-for="(label, style) in styles"
                                :key="style"
                                class="grid cursor-pointer justify-items-center gap-1 rounded-lg border border-zinc-200 bg-white p-2 text-xs font-medium text-zinc-800 has-checked:border-blue-600 has-checked:ring-1 has-checked:ring-blue-600 has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-disabled:cursor-default"
                            >
                                <img
                                    alt=""
                                    :src="artwork[`../../../../mails/artwork/${style}-${illustrationKind}.png`]"
                                    width="64"
                                    height="52"
                                />
                                <span class="flex items-center gap-1.5">
                                    <input
                                        v-model="form.design.art_style"
                                        type="radio"
                                        name="art_style"
                                        :value="style"
                                        class="accent-blue-600"
                                    />
                                    {{ label }}
                                </span>
                            </label>
                        </div>
                    </fieldset>
                    <label v-for="[field, label] in toggles" :key="field" class="flex items-center gap-2"
                        ><FormCheckbox v-model="form.design[field]" />{{ label }}</label
                    >
                    <details class="border-t border-zinc-200 pt-3">
                        <summary class="cursor-pointer font-semibold">Negozio e assistenza</summary>
                        <div class="mt-3 grid gap-3">
                            <p class="text-xs text-zinc-600">
                                Lascia vuoti nome, contatti e dati aziendali per usare l’identità del negozio. Inserisci
                                link HTTPS per social e privacy.
                            </p>
                            <ModelInput
                                v-for="field in fields"
                                :id="'email-' + field.key"
                                :key="field.key"
                                v-model="form.design[field.key]"
                                :label="field.label"
                                :maxlength="field.max"
                                :type="
                                    field.key === 'contact'
                                        ? 'email'
                                        : field.max === 500 && field.key !== 'legal'
                                          ? 'url'
                                          : 'text'
                                "
                            />
                        </div>
                    </details>
                </fieldset>
                <Alert v-if="form.hasErrors" tone="error">{{ Object.values(form.errors)[0] }}</Alert>
                <div v-if="can('email.write')" class="grid gap-2">
                    <Button type="submit" :disabled="!form.isDirty || form.processing">Salva template</Button>
                    <div class="flex flex-wrap gap-2">
                        <Button variant="secondary" :disabled="form.processing" @click="restore">Stile iniziale</Button>
                        <Button
                            variant="secondary"
                            :disabled="form.processing || !form.isDirty"
                            @click="form.resetAndClearErrors()"
                            >Annulla</Button
                        >
                    </div>
                </div>
            </form>
        </Card>
        <div class="min-w-0 overflow-hidden rounded-xl border border-zinc-200 bg-white xl:sticky xl:top-4">
            <div class="flex flex-wrap items-end gap-3 p-4">
                <FormSelect
                    id="design-message"
                    v-model="kind"
                    class="min-w-0 flex-1 basis-52"
                    label="Messaggio"
                    :options="templates.map((t) => ({ value: t.kind, label: t.label }))"
                />
                <FormSelect
                    id="design-language"
                    v-model="locale"
                    label="Lingua"
                    :options="[
                        { value: 'it', label: 'Italiano' },
                        { value: 'en', label: 'Inglese' },
                    ]"
                />
                <div class="flex gap-1">
                    <Button :variant="mobile ? 'secondary' : 'primary'" :aria-pressed="!mobile" @click="mobile = false"
                        >Desktop</Button
                    >
                    <Button :variant="mobile ? 'primary' : 'secondary'" :aria-pressed="mobile" @click="mobile = true"
                        >Smartphone</Button
                    >
                </div>
                <Button variant="secondary" @click="expanded = !expanded">{{
                    expanded ? 'Mostra controlli' : 'Solo anteprima'
                }}</Button>
            </div>
            <div class="border-t border-zinc-200 px-4 py-2 text-sm text-zinc-700" aria-live="polite">
                <span class="font-semibold">{{ preview.subject }}</span> ·
                {{ busy ? 'Aggiornamento…' : form.isDirty ? 'Bozza non salvata' : 'Dati dimostrativi' }}
            </div>
            <Alert v-if="error" tone="error">{{ error }} È visibile l’ultima anteprima valida.</Alert>
            <div class="bg-zinc-200">
                <iframe
                    sandbox=""
                    :srcdoc="preview.html"
                    title="Anteprima del template email"
                    class="mx-auto block h-[68vh] min-h-96 w-full border-0"
                    :class="mobile ? 'max-w-[375px]' : ''"
                />
            </div>
            <details class="p-4 text-sm">
                <summary class="cursor-pointer font-semibold">Versione testo</summary>
                <p class="mt-2 whitespace-pre-wrap">{{ preview.text }}</p>
            </details>
            <p class="px-4 pb-4 text-xs text-zinc-600">
                Per inviare una prova del template salvato usa la scheda Anteprime.
            </p>
        </div>
    </div>
</template>
