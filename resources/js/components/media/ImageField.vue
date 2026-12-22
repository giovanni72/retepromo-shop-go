<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import Alert from '../Alert.vue';
import { useId } from 'vue';

import Button from '../Button.vue';
import Icon from '../Icon.vue';
import ImagePickerButton from './ImagePickerButton.vue';
import { mediaRef, previewUrl } from '../../types/media';

const tr = useInterfaceLanguage(messagesIT);
defineProps<{ label: string; error?: string; excluded?: string[]; previewOnly?: boolean }>();
const value = defineModel<string>({ required: true });
const title = useId();
</script>

<template>
    <div class="grid gap-2" role="group" :aria-labelledby="title">
        <p :id="title" class="text-sm font-semibold text-zinc-900">{{ label }}</p>
        <div class="flex flex-wrap items-center gap-3">
            <div
                class="grid size-24 shrink-0 place-items-center overflow-hidden rounded-lg border border-sabbia-500/60 bg-white p-2"
            >
                <img v-if="value" :src="previewUrl(value)" :alt="label" class="h-full w-full object-contain" />
                <Icon v-else name="image" class="text-sabbia-800" />
            </div>
            <div v-if="!previewOnly" class="flex flex-wrap gap-2">
                <ImagePickerButton
                    :replace="!!value"
                    :invalid="!!error"
                    :excluded="excluded"
                    @select="value = mediaRef($event.id)"
                />
                <Button v-if="value" variant="secondary" @click="value = ''">{{ tr('Remove image') }}</Button>
            </div>
        </div>
        <Alert v-if="error" tone="error">{{ error }}</Alert>
    </div>
</template>
