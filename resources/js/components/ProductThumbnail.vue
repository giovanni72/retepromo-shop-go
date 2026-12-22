<script setup lang="ts">
import { useInterfaceLanguage } from '../composables/interfaceLanguage';
import messagesIT from '../../translations/ui/shop.json';

import { useId, watch } from 'vue';
import { useImagePreview } from './useImagePreview';
import Icon from './Icon.vue';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{ src: string; name: string; large?: boolean }>();
const id = useId();

const { position, show, hide } = useImagePreview(320);
watch(() => props.src, hide);
</script>

<template>
    <button
        v-if="src"
        :class="large ? 'size-12' : 'size-10'"
        type="button"
        class="block shrink-0 cursor-zoom-in rounded-md border border-zinc-200 bg-white p-0.5 focus-visible:outline-2 focus-visible:outline-brand-600"
        :aria-label="tr('Enlarge image of ') + name"
        :aria-describedby="position ? id : undefined"
        @mouseenter="show"
        @mouseleave="hide"
        @focus="show"
        @blur="hide"
        @click="show"
    >
        <img :src="src" alt="" loading="lazy" class="size-full object-contain" />
    </button>
    <div
        v-else
        :class="large ? 'size-12' : 'size-10'"
        class="grid shrink-0 place-items-center rounded-md border border-zinc-200 bg-zinc-50 text-zinc-400"
    >
        <Icon name="box" />
    </div>
    <Teleport v-if="position" to="body">
        <div
            :id="id"
            role="tooltip"
            :style="position"
            class="pointer-events-none fixed z-[100] rounded-xl border border-zinc-200 bg-white p-2 shadow-xl"
        >
            <img :src="src" :alt="name" class="size-full object-contain" />
        </div>
    </Teleport>
</template>
