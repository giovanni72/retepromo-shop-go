<script setup lang="ts">
import { onBeforeUnmount, onMounted, useId, useTemplateRef } from 'vue';

import { useAdminLanguage } from '../../composables/adminLanguage';
import Button from '../Button.vue';
import MediaBrowser from './MediaBrowser.vue';

defineProps<{ limit: number; excluded?: string[]; personal?: boolean }>();
const emit = defineEmits<{ close: []; select: [files: string[]] }>();
const dialog = useTemplateRef<HTMLDialogElement>('dialog');
const title = useId();
const { t } = useAdminLanguage();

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
                    {{
                        limit === 1
                            ? t('Scegli un’immagine', 'Choose an image')
                            : t('Scegli le immagini', 'Choose images')
                    }}
                </h2>
                <Button variant="secondary" icon="close" size="sm" @click="emit('close')">{{
                    t('Chiudi', 'Close')
                }}</Button>
            </header>
            <MediaBrowser
                :selection-limit="limit"
                :excluded="excluded"
                :personal="personal"
                @select="emit('select', $event)"
            />
        </dialog>
    </Teleport>
</template>
