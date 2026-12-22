<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import Button from '../Button.vue';
import FormInput from '../FormInput.vue';
import { mediaRef, previewUrl } from '../../types/media';

const tr = useInterfaceLanguage(messagesIT);
defineProps<{
    search?: string;
    candidates?: { id: number; name: string }[];
    primary: string;
    gallery?: string[];
    chooseLabel?: string;
}>();
</script>

<template>
    <div class="grid gap-3 border-t border-zinc-200 pt-3">
        <div class="flex flex-wrap items-end gap-3">
            <FormInput
                id="product-image-search"
                name="image_search"
                :value="search ?? ''"
                :label="tr('File name in library')"
                type="search"
                maxlength="120"
                class="grow"
            />
            <Button type="submit" name="editor_action" value="image-search" variant="secondary" formnovalidate>
                {{ tr('Search images') }}
            </Button>
        </div>
        <p v-if="candidates && !candidates.length" class="text-sm">{{ tr('No images found.') }}</p>
        <ul v-if="candidates?.length" class="grid grid-cols-2 gap-3 sm:grid-cols-4">
            <li
                v-for="image in candidates"
                :key="image.id"
                class="grid gap-2 rounded-lg border border-zinc-200 p-2 text-sm"
            >
                <img :src="previewUrl(mediaRef(image.id))" alt="" class="aspect-[4/3] w-full object-contain" />
                <span class="break-all">{{ image.name }}</span>
                <Button
                    type="submit"
                    name="editor_action"
                    :value="'image-main:' + image.id"
                    size="sm"
                    formnovalidate
                    :disabled="primary === mediaRef(image.id) || gallery?.includes(mediaRef(image.id))"
                >
                    {{ chooseLabel ?? (gallery ? tr('Use as primary') : tr('Use for variant')) }}
                </Button>
                <Button
                    v-if="gallery"
                    type="submit"
                    name="editor_action"
                    :value="'gallery-add:' + image.id"
                    variant="secondary"
                    size="sm"
                    formnovalidate
                    :disabled="
                        gallery.length >= 12 || primary === mediaRef(image.id) || gallery.includes(mediaRef(image.id))
                    "
                >
                    {{ tr('Add to gallery') }}
                </Button>
            </li>
        </ul>
    </div>
</template>
