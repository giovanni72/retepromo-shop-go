<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { onBeforeUnmount, onMounted, useId, useTemplateRef } from 'vue';

import { mediaRef, type MediaFile } from '../../types/media';
import Button from '../Button.vue';
import MediaBrowser from './MediaBrowser.vue';

const tr = useInterfaceLanguage(messagesIT);
defineProps<{ limit: number; excluded?: string[]; personal?: boolean }>();
const emit = defineEmits<{ close: []; select: [refs: string[], files: MediaFile[]] }>();
const dialog = useTemplateRef<HTMLDialogElement>('dialog');
const title = useId();

function select(files: MediaFile[]) {
    emit(
        'select',
        files.map((file) => mediaRef(file.id)),
        files,
    );
}

onMounted(() => dialog.value?.showModal());
onBeforeUnmount(() => dialog.value?.close());
</script>

<template>
    <Teleport to="body">
        <dialog
            ref="dialog"
            :aria-labelledby="title"
            class="m-auto max-h-[92dvh] w-[min(96vw,78rem)] max-w-none overflow-auto rounded-2xl border border-sabbia-500 bg-white px-4 pt-4 shadow-xl backdrop:bg-zinc-950/60 sm:px-6 sm:pt-6"
            @cancel.prevent="emit('close')"
        >
            <header class="mb-4 flex flex-wrap items-center justify-between gap-3 border-b border-sabbia-500/50 pb-3">
                <h2 :id="title" class="text-xl font-semibold text-zinc-900">
                    {{ limit === 1 ? tr('Choose an image') : tr('Choose images') }}
                </h2>
                <Button variant="secondary" icon="close" size="sm" @click="emit('close')">{{ tr('Close') }}</Button>
            </header>
            <MediaBrowser :selection-limit="limit" :excluded="excluded" :personal="personal" @select="select" />
        </dialog>
    </Teleport>
</template>
