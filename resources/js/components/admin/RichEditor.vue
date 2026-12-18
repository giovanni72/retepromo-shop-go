<script setup lang="ts">
import Alert from '../Alert.vue';
import type { Editor } from '@tiptap/core';
import {
    computed,
    nextTick,
    onBeforeUnmount,
    onMounted,
    ref,
    shallowRef,
    triggerRef,
    useTemplateRef,
    watch,
} from 'vue';

import { useAdminLanguage } from '../../composables/adminLanguage';
import Icon from '../Icon.vue';
import Button from '../Button.vue';
import FormField from '../FormField.vue';

const props = defineProps<{
    id: string;
    name?: string;
    label: string;
    rich: boolean;
    limit: number;
    rows: number;
    pageImages?: boolean;
    readonly?: boolean;
    error?: string;
}>();
const value = defineModel<string>({ required: true });
const { t } = useAdminLanguage();
const surface = useTemplateRef<HTMLDivElement>('surface');
const source = useTemplateRef<HTMLTextAreaElement>('source');
const linkInput = useTemplateRef<HTMLInputElement>('linkInput');
const editor = shallowRef<Editor>();
const mode = ref<'visual' | 'html'>('html');
const busy = ref(false);
const enhanced = ref(false);
const notice = ref<'source' | 'unavailable' | 'paste'>();
const linkOpen = ref(false);
const url = ref('');
const linkError = ref(false);
const tooLong = computed(() => Array.from(value.value).length > props.limit);
const currentError = computed(
    () => props.error || (tooLong.value ? t('Riduci la lunghezza del contenuto.', 'Shorten the content.') : ''),
);
let syncedHTML: string | undefined;
let generation = 0;
let insertionPoint = 0;
let isLinkAllowed: ((value: string) => boolean) | undefined;

const toolbar = computed(() => {
    const api = editor.value;
    if (!api) return [];
    return [
        [
            {
                icon: 'paragraph',
                name: t('Paragrafo', 'Paragraph'),
                active: api.isActive('paragraph'),
                apply: () => api.chain().focus().setParagraph().run(),
            },
            {
                icon: 'heading2',
                name: t('Titolo', 'Heading'),
                active: api.isActive('heading', { level: 2 }),
                apply: () => api.chain().focus().toggleHeading({ level: 2 }).run(),
            },
            {
                icon: 'heading3',
                name: t('Sottotitolo', 'Subheading'),
                active: api.isActive('heading', { level: 3 }),
                apply: () => api.chain().focus().toggleHeading({ level: 3 }).run(),
            },
        ],
        [
            {
                icon: 'bold',
                name: t('Grassetto', 'Bold'),
                active: api.isActive('bold'),
                apply: () => api.chain().focus().toggleBold().run(),
            },
            {
                icon: 'italic',
                name: t('Corsivo', 'Italic'),
                active: api.isActive('italic'),
                apply: () => api.chain().focus().toggleItalic().run(),
            },
            {
                icon: 'underline',
                name: t('Sottolineato', 'Underline'),
                active: api.isActive('underline'),
                apply: () => api.chain().focus().toggleUnderline().run(),
            },
            {
                icon: 'strike',
                name: t('Barrato', 'Strikethrough'),
                active: api.isActive('strike'),
                apply: () => api.chain().focus().toggleStrike().run(),
            },
        ],
        [
            {
                icon: 'list',
                name: t('Elenco puntato', 'Bulleted list'),
                active: api.isActive('bulletList'),
                apply: () => api.chain().focus().toggleBulletList().run(),
            },
            {
                icon: 'orderedList',
                name: t('Elenco numerato', 'Numbered list'),
                active: api.isActive('orderedList'),
                apply: () => api.chain().focus().toggleOrderedList().run(),
            },
            {
                icon: 'quote',
                name: t('Citazione', 'Quote'),
                active: api.isActive('blockquote'),
                apply: () => api.chain().focus().toggleBlockquote().run(),
            },
            { icon: 'link', name: t('Link', 'Link'), active: api.isActive('link'), apply: openLink },
        ],
        [
            {
                icon: 'clearFormat',
                name: t('Rimuovi formattazione', 'Clear formatting'),
                active: undefined,
                apply: () => api.chain().focus().unsetAllMarks().clearNodes().run(),
            },
            {
                icon: 'undo',
                name: t('Annulla', 'Undo'),
                active: undefined,
                disabled: !api.can().undo(),
                apply: () => api.chain().focus().undo().run(),
            },
            {
                icon: 'redo',
                name: t('Ripristina', 'Redo'),
                active: undefined,
                disabled: !api.can().redo(),
                apply: () => api.chain().focus().redo().run(),
            },
        ],
    ] as const;
});

function syncAttributes() {
    const api = editor.value;
    if (!api) return;
    api.setOptions({
        editorProps: {
            ...api.options.editorProps,
            attributes: {
                id: props.id,
                role: 'textbox',
                'aria-label': props.label,
                'aria-multiline': 'true',
                ...(currentError.value ? { 'aria-invalid': 'true', 'aria-describedby': `${props.id}-error` } : {}),
            },
        },
    });
}

async function showVisual(focus = false) {
    if (!props.rich || props.readonly) return;
    const request = ++generation;
    busy.value = true;
    notice.value = undefined;
    try {
        const { createEditor, safeLink, visualSource } = await import('./richEditor');
        if (request !== generation || !surface.value) return;
        const html = visualSource(value.value, !!props.pageImages);
        if (html === null) {
            mode.value = 'html';
            notice.value = 'source';
            if (focus) await nextTick(() => source.value?.focus());
            return;
        }
        isLinkAllowed = safeLink;
        editor.value ??= createEditor(
            surface.value,
            !!props.pageImages,
            (updated) => {
                syncedHTML = updated;
                value.value = updated;
                notice.value = undefined;
            },
            () => triggerRef(editor),
            () => {
                notice.value = 'paste';
            },
        );
        if (syncedHTML !== value.value) {
            try {
                editor.value.commands.setContent(html, { emitUpdate: false, errorOnInvalidContent: true });
            } catch {
                mode.value = 'html';
                notice.value = 'source';
                if (focus) await nextTick(() => source.value?.focus());
                return;
            }
            syncedHTML = value.value;
        }
        syncAttributes();
        mode.value = 'visual';
        if (focus) await nextTick(() => editor.value?.commands.focus());
    } catch {
        if (request === generation) {
            mode.value = 'html';
            notice.value = 'unavailable';
        }
    } finally {
        if (request === generation) busy.value = false;
    }
}

function showSource() {
    ++generation;
    busy.value = false;
    mode.value = 'html';
    notice.value = undefined;
    linkOpen.value = false;
}

async function openLink() {
    url.value = String(editor.value?.getAttributes('link').href ?? '');
    linkError.value = false;
    linkOpen.value = true;
    await nextTick(() => linkInput.value?.focus());
}

function closeLink() {
    linkOpen.value = false;
    editor.value?.commands.focus();
}

function applyLink() {
    const href = url.value.trim();
    if (!isLinkAllowed?.(href)) {
        linkError.value = true;
        linkInput.value?.focus();
        return;
    }
    editor.value?.chain().focus().extendMarkRange('link').setLink({ href }).run();
    closeLink();
}

function removeLink() {
    editor.value?.chain().focus().extendMarkRange('link').unsetLink().run();
    closeLink();
}

function markInsertionPoint() {
    insertionPoint = source.value?.selectionEnd ?? value.value.length;
}

async function insertImage(mediaId: string, alt: string, markup: string) {
    if (mode.value === 'visual' && editor.value) {
        return editor.value.chain().focus().insertContent({ type: 'managedImage', attrs: { mediaId, alt } }).run();
    }
    const at = Math.min(insertionPoint, value.value.length);
    value.value = value.value.slice(0, at) + markup + value.value.slice(at);
    await nextTick(() => {
        source.value?.focus();
        source.value?.setSelectionRange(at + markup.length, at + markup.length);
    });
    return true;
}

defineExpose({ markInsertionPoint, insertImage });

onMounted(() => {
    enhanced.value = true;
    if (props.rich) void showVisual();
});
onBeforeUnmount(() => {
    ++generation;
    editor.value?.destroy();
});
watch(
    () => props.rich,
    (rich) => (rich ? void showVisual() : showSource()),
);
watch(
    () => props.readonly,
    (readonly) => {
        if (readonly) showSource();
    },
);
watch(value, (html) => {
    if (mode.value === 'visual' && syncedHTML !== html) void showVisual();
});
watch([() => props.label, currentError], syncAttributes);
</script>

<template>
    <FormField :id="id" :label="label" :error="currentError" v-slot="{ describedBy }">
        <div
            v-if="rich && enhanced && !readonly"
            role="group"
            :aria-label="t('Modalità di modifica', 'Editing mode')"
            class="flex flex-wrap gap-2"
        >
            <Button
                size="sm"
                :variant="mode === 'visual' ? 'primary' : 'secondary'"
                :aria-pressed="mode === 'visual'"
                :disabled="busy"
                @click="showVisual(true)"
            >
                {{ t('Visuale', 'Visual') }}
            </Button>
            <Button
                size="sm"
                :variant="mode === 'html' ? 'primary' : 'secondary'"
                :aria-pressed="mode === 'html'"
                @click="showSource"
            >
                HTML
            </Button>
        </div>
        <textarea
            v-if="mode === 'html'"
            :id="id"
            :name="name"
            ref="source"
            v-model="value"
            :rows="rows"
            :maxlength="limit"
            :readonly="readonly"
            :spellcheck="!rich"
            :aria-describedby="describedBy"
            :aria-invalid="!!currentError || undefined"
            class="form-field h-auto min-h-28 resize-y py-2"
            :class="{ 'font-mono text-sm': rich }"
        />
        <input v-else-if="name" type="hidden" :name="name" :value="value" />
        <div v-show="mode === 'visual'" class="min-w-0 overflow-hidden rounded-lg border border-sabbia-700/40 bg-white">
            <div class="grid gap-2 border-b border-sabbia-700/30 bg-sabbia-200/50 px-2 py-2">
                <div role="group" :aria-label="t('Formattazione', 'Formatting')" class="flex flex-wrap gap-1">
                    <div
                        v-for="group in toolbar"
                        :key="group[0].icon"
                        class="flex gap-0.5 border-sabbia-700/35 pr-1 last:pr-0 not-last:border-r"
                    >
                        <button
                            v-for="tool in group"
                            :key="tool.icon"
                            type="button"
                            class="rich-tool"
                            :aria-label="tool.name"
                            :title="tool.name"
                            :aria-pressed="tool.active"
                            :aria-expanded="tool.icon === 'link' ? linkOpen : undefined"
                            :disabled="'disabled' in tool && tool.disabled"
                            @mousedown.prevent
                            @click="tool.apply"
                        >
                            <Icon :name="tool.icon" size="md" />
                        </button>
                    </div>
                </div>
                <div
                    v-if="linkOpen"
                    class="grid gap-2 rounded-md border border-sabbia-700/30 bg-white p-2"
                    @keydown.esc.stop.prevent="closeLink"
                >
                    <label :for="`${id}-link`" class="text-sm font-medium">{{
                        t('Indirizzo del link', 'Link address')
                    }}</label>
                    <input
                        :id="`${id}-link`"
                        ref="linkInput"
                        v-model="url"
                        type="text"
                        inputmode="url"
                        class="form-field"
                        :aria-invalid="linkError || undefined"
                        @keydown.enter.prevent.stop="applyLink"
                    />
                    <Alert v-if="linkError" tone="error">
                        {{
                            t(
                                'Inserisci un indirizzo valido, ad esempio https://esempio.it.',
                                'Enter a valid address, such as https://example.com.',
                            )
                        }}
                    </Alert>
                    <div class="flex flex-wrap gap-2">
                        <Button size="sm" @click="applyLink">{{ t('Applica link', 'Apply link') }}</Button>
                        <Button size="sm" variant="secondary" @click="removeLink">{{
                            t('Rimuovi link', 'Remove link')
                        }}</Button>
                        <Button size="sm" variant="secondary" @click="closeLink">{{ t('Chiudi', 'Close') }}</Button>
                    </div>
                </div>
            </div>
            <div ref="surface" class="rich-surface" :style="{ '--editor-lines': rows }" />
        </div>
        <p v-if="notice" role="status" class="text-sm text-zinc-700">
            <template v-if="notice === 'source'">{{
                t(
                    'Modifica questo contenuto in HTML per conservarne la struttura.',
                    'Edit this content in HTML to preserve its structure.',
                )
            }}</template>
            <template v-else-if="notice === 'paste'">{{
                t('Incolla il codice della tabella in modalità HTML.', 'Paste the table markup in HTML mode.')
            }}</template>
            <template v-else>{{
                t(
                    'L’editor visuale non è disponibile. Puoi usare la modalità HTML.',
                    'The visual editor is unavailable. You can use HTML mode.',
                )
            }}</template>
        </p>
    </FormField>
</template>

<style scoped>
@reference "../../../css/app.css";

.rich-tool {
    @apply inline-flex size-9 items-center justify-center rounded-md border border-transparent text-sm font-semibold text-zinc-800 hover:bg-cielo-200/60 focus-visible:outline-2 focus-visible:outline-mare-800 disabled:opacity-40 aria-pressed:border-mare-800 aria-pressed:bg-cielo-200 aria-pressed:text-mare-800;
}

.rich-surface {
    @apply overflow-x-auto;
}
.rich-surface :deep(table) {
    @apply my-2 w-full border-collapse;
}
.rich-surface :deep(td),
.rich-surface :deep(th) {
    @apply min-w-14 border border-sabbia-700/40 px-2 py-1 text-left align-top;
}
.rich-surface :deep(th) {
    @apply bg-sabbia-200/50 font-semibold;
}
.rich-surface :deep(.tiptap) {
    @apply min-w-0 whitespace-pre-wrap break-words px-3 py-2 leading-6 outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-mare-600;
    min-height: max(7rem, calc(var(--editor-lines) * 1.5rem));
}

.rich-surface :deep(.tiptap[aria-invalid='true']) {
    @apply ring-2 ring-inset ring-red-600;
}
.rich-surface :deep(p + p) {
    @apply mt-2;
}
.rich-surface :deep(h2) {
    @apply mt-2 text-xl font-semibold;
}
.rich-surface :deep(h3) {
    @apply mt-2 text-lg font-semibold;
}
.rich-surface :deep(h4),
.rich-surface :deep(h5) {
    @apply font-semibold;
}
.rich-surface :deep(ul) {
    @apply list-disc pl-6;
}
.rich-surface :deep(ol) {
    @apply list-decimal pl-6;
}
.rich-surface :deep(blockquote) {
    @apply border-l-4 border-sabbia-700/50 pl-3;
}
.rich-surface :deep(a) {
    @apply text-mare-800 underline;
}
.rich-surface :deep(img) {
    @apply my-2 max-h-44 max-w-full rounded-md;
}
.rich-surface :deep(.ProseMirror-selectednode) {
    @apply outline-2 outline-offset-2 outline-mare-600;
}
</style>
