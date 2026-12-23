<script setup lang="ts">
import { computed } from 'vue';
import { Link } from '@inertiajs/vue3';
import type { Popup } from '../types/popups';
import { translator } from '../composables/translator';
import { useStoreLanguage } from '../composables/storeLanguage';
import Icon from './Icon.vue';
const props = defineProps<{ item: Popup; english: boolean; preview?: boolean; image?: string }>();
defineEmits<{ close: [] }>();
const { bannerPath, locale } = useStoreLanguage();
const { text: t } = translator(() => (props.preview ? (props.english ? 'en' : 'it') : locale.value));
const strip = computed(() => ['banner', 'fixed'].includes(props.item.kind));
const tones = {
    light: 'bg-white text-zinc-900',
    ocean: 'bg-sky-950 text-white',
    amber: 'bg-amber-100 text-amber-950',
    red: 'bg-red-100 text-red-950',
    green: 'bg-emerald-100 text-emerald-950',
};
</script>
<template>
    <section
        class="relative overflow-auto text-center wrap-anywhere"
        :class="[
            tones[item.tone],
            strip ? 'max-h-[28dvh] px-12 py-3 text-sm' : 'max-h-[85dvh] rounded-2xl p-6',
            item.kind === 'slide' ? 'max-h-[55dvh]!' : '',
        ]"
    >
        <button
            v-if="item.kind !== 'fixed' && !preview"
            type="button"
            class="sticky top-0 float-right -mr-3 -mt-2 grid size-10 place-items-center rounded-full bg-white text-zinc-900 shadow-sm"
            :class="strip && '-mr-10!'"
            :aria-label="t('Chiudi messaggio', 'Close message')"
            @click="$emit('close')"
        >
            <Icon name="close" />
        </button>
        <div class="mx-auto flex max-w-5xl items-center justify-center gap-3" :class="strip ? 'flex-wrap' : 'flex-col'">
            <img
                v-if="image"
                :src="image"
                :alt="item.title || t('Avviso', 'Notice')"
                class="max-w-full rounded-lg object-contain"
                :class="strip ? 'max-h-14' : 'max-h-[40dvh]'"
            />
            <strong v-if="item.title" :class="!strip && 'text-xl'">{{ item.title }}</strong>
            <p v-if="item.body" class="whitespace-pre-line">{{ item.body }}</p>
            <component
                :is="preview ? 'span' : item.href.startsWith('/') ? Link : 'a'"
                v-if="item.href"
                :href="preview ? undefined : bannerPath(item.href)"
                class="font-semibold underline underline-offset-4"
                @click="$emit('close')"
                >{{ t('Scopri di più', 'Learn more') }} →</component
            >
        </div>
    </section>
</template>
