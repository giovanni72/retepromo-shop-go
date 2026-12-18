<script setup lang="ts">
import Alert from '../Alert.vue';
import { ref, useId } from 'vue';

import Button from '../Button.vue';
import Icon from '../Icon.vue';
import MediaPicker from './MediaPicker.vue';
import { previewUrl } from '../../types/media';

defineProps<{ label: string; error?: string; excluded?: string[]; previewOnly?: boolean }>();
const value = defineModel<string>({ required: true });
const open = ref(false);
const title = useId();

function assign(files: string[]) {
    value.value = files[0] ?? '';
    open.value = false;
}
</script>

<template>
    <div class="grid gap-2" role="group" :aria-labelledby="title">
        <p :id="title" class="text-sm font-semibold text-zinc-900">{{ label }}</p>
        <div class="flex flex-wrap items-center gap-3">
            <div
                class="grid size-24 shrink-0 place-items-center overflow-hidden rounded-lg border border-sabbia-500/60 bg-sabbia-100"
            >
                <img v-if="value" :src="previewUrl(value)" :alt="label" class="h-full w-full object-contain" />
                <Icon v-else name="image" class="text-sabbia-800" />
            </div>
            <div v-if="!previewOnly" class="flex flex-wrap gap-2">
                <Button
                    icon="image"
                    variant="secondary"
                    :aria-invalid="error ? true : undefined"
                    @click="open = true"
                    >{{ value ? 'Sostituisci dalla libreria' : 'Scegli dalla libreria' }}</Button
                >
                <Button v-if="value" variant="secondary" @click="value = ''">Rimuovi immagine</Button>
            </div>
        </div>
        <Alert v-if="error" tone="error">{{ error }}</Alert>
        <MediaPicker v-if="open" :limit="1" :excluded="excluded" @close="open = false" @select="assign" />
    </div>
</template>
