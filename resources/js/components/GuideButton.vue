<script setup lang="ts">
import { useGuideLanguage } from '../composables/guideLanguage';
const guideText = useGuideLanguage();
import Icon from './Icon.vue';
import { buttonBase } from './buttonStyles';

defineProps<{ controls: string }>();
const open = defineModel<boolean>({ required: true });
</script>

<template>
    <button
        type="button"
        :aria-controls="controls"
        :aria-expanded="open"
        :class="[
            buttonBase,
            'min-h-10 shrink-0 cursor-pointer gap-2 rounded-lg px-4 py-2 text-sm whitespace-nowrap text-white shadow-sm focus-visible:outline-blue-700',
            open ? 'bg-violet-700 hover:bg-violet-800' : 'bg-blue-700 hover:bg-blue-800',
        ]"
        @click="open = !open"
    >
        <Icon :name="open ? 'close' : 'book-open'" />
        <span class="font-semibold">{{ guideText(open ? 'Chiudi la guida' : 'Leggi la guida') }}</span>
    </button>
</template>
