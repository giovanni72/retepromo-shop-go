<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { onMounted, ref } from 'vue';
import type { MediaFile } from '../../types/media';
import Button from '../Button.vue';
import MediaPicker from './MediaPicker.vue';

const tr = useInterfaceLanguage(messagesIT);
defineProps<{ excluded?: string[]; invalid?: boolean; replace?: boolean }>();
const emit = defineEmits<{ select: [file: MediaFile] }>();

const mounted = ref(false);
const open = ref(false);
onMounted(() => (mounted.value = true));

function assign(_refs: string[], files: MediaFile[]) {
    if (files[0]) emit('select', files[0]);
    open.value = false;
}
</script>

<template>
    <slot v-if="!mounted && $slots.native" name="native" />
    <Button
        v-else
        variant="secondary"
        icon="image"
        class="w-fit"
        aria-haspopup="dialog"
        :aria-invalid="invalid || undefined"
        @click="open = true"
    >
        {{ replace ? tr('Replace from library') : tr('Choose from the library') }}
    </Button>
    <MediaPicker v-if="open" :limit="1" :excluded="excluded" @close="open = false" @select="assign" />
</template>
