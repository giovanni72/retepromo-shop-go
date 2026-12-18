<script setup lang="ts">
import Alert from '../Alert.vue';
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue';

import { useAdminLanguage } from '../../composables/adminLanguage';
import Button from '../Button.vue';
import FormInput from '../FormInput.vue';
import MediaPicker from '../media/MediaPicker.vue';
import RichEditor from './RichEditor.vue';
import { previewUrl } from '../../types/media';

const props = defineProps<{
    id: string;
    name?: string;
    rich: boolean;
    canPick: boolean;
    readonly?: boolean;
    error?: string;
}>();
const body = defineModel<string>({ required: true });
const editor = useTemplateRef<InstanceType<typeof RichEditor>>('editor');
const { t } = useAdminLanguage();
const picking = ref(false);
const selected = ref('');
const alt = ref('');
const limit = 60000;

const html = computed(() => {
    const description = alt.value
        .trim()
        .replaceAll('&', '&amp;')
        .replaceAll('"', '&quot;')
        .replaceAll('<', '&lt;')
        .replaceAll('>', '&gt;');
    return `\n<img data-media-id="${selected.value.slice(6)}" alt="${description}">\n`;
});
const fits = computed(() => body.value.length + html.value.length <= limit);

function openPicker() {
    editor.value?.markInsertionPoint();
    picking.value = true;
}

async function choose(files: string[]) {
    picking.value = false;
    const first = files[0];
    if (first && /^media:[1-9]\d*$/.test(first)) {
        selected.value = first;
        alt.value = '';
        await nextTick();
        document.getElementById(props.id + '-image-alt')?.focus();
    }
}

async function insert() {
    if (!selected.value || !props.rich || !fits.value) return;
    if (await editor.value?.insertImage(selected.value.slice(6), alt.value.trim(), html.value)) selected.value = '';
}

watch(
    () => props.rich,
    (rich) => {
        if (!rich) {
            picking.value = false;
            selected.value = '';
        }
    },
);
</script>

<template>
    <RichEditor
        :id="id"
        :name="name"
        ref="editor"
        v-model="body"
        :label="t('Contenuto', 'Content')"
        :error="error"
        :rich="rich"
        :readonly="readonly"
        :rows="12"
        :limit="limit"
        page-images
    />
    <div v-if="rich && canPick" class="grid gap-3">
        <Button
            v-if="!selected"
            type="button"
            variant="secondary"
            icon="image"
            class="justify-self-start"
            @click="openPicker"
        >
            {{ t('Scegli un’immagine dalla libreria', 'Choose an image from the library') }}
        </Button>
        <div v-else class="grid gap-3 rounded-lg border border-zinc-200 p-3 sm:grid-cols-[5rem_minmax(0,1fr)]">
            <img
                :src="previewUrl(selected)"
                alt=""
                class="aspect-square size-20 rounded border border-zinc-200 object-contain"
            />
            <div class="grid gap-3">
                <FormInput
                    :id="id + '-image-alt'"
                    :value="alt"
                    :label="t('Testo alternativo', 'Alternative text')"
                    :hint="
                        t(
                            'Descrivi l’immagine per chi usa un lettore di schermo. Lascialo vuoto per un’immagine decorativa.',
                            'Describe the image for screen readers. Leave empty for a decorative image.',
                        )
                    "
                    maxlength="300"
                    @input="alt = ($event.target as HTMLInputElement).value"
                    @keydown.enter.prevent="insert"
                />
                <Alert v-if="!fits" tone="warning">
                    {{
                        t(
                            'Riduci il contenuto della pagina per inserire l’immagine.',
                            'Shorten the page to insert the image.',
                        )
                    }}
                </Alert>
                <div class="flex flex-wrap gap-2">
                    <Button type="button" :disabled="!fits" @click="insert">{{
                        t('Inserisci immagine', 'Insert image')
                    }}</Button>
                    <Button type="button" variant="secondary" @click="selected = ''">{{
                        t('Annulla', 'Cancel')
                    }}</Button>
                </div>
            </div>
        </div>
        <MediaPicker v-if="picking" :limit="1" @select="choose" @close="picking = false" />
    </div>
</template>
