<script setup lang="ts">
import { onMounted, onUnmounted, ref, useTemplateRef } from 'vue';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';
import Icon from '../Icon.vue';

defineProps<{ description: string }>();
const tr = useInterfaceLanguage(messagesIT);
const paragraph = useTemplateRef<HTMLParagraphElement>('paragraph');
const expanded = ref(false);
const overflows = ref(false);
let observer: ResizeObserver | undefined;

onMounted(() => {
    const text = paragraph.value;
    if (!text) return;
    if (typeof ResizeObserver === 'undefined') {
        expanded.value = true;
        return;
    }
    observer = new ResizeObserver(() => {
        if (!expanded.value) overflows.value = text.scrollHeight > text.clientHeight;
    });
    observer.observe(text);
});
onUnmounted(() => observer?.disconnect());
</script>

<template>
    <div class="mt-1.5 flex flex-col items-start gap-1 text-sm leading-relaxed sm:flex-row sm:items-baseline sm:gap-4">
        <p
            id="category-description"
            ref="paragraph"
            class="min-w-0 grow whitespace-pre-line wrap-anywhere text-zinc-600"
            :class="{
                '[@media(scripting:enabled)]:line-clamp-2 lg:[@media(scripting:enabled)]:line-clamp-1': !expanded,
            }"
        >
            {{ description }}
        </p>
        <button
            v-if="overflows"
            type="button"
            aria-controls="category-description"
            :aria-expanded="expanded"
            class="inline-flex shrink-0 cursor-pointer items-center gap-1 rounded font-semibold text-brand-800 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-600 max-sm:min-h-8"
            @click="expanded = !expanded"
        >
            {{ expanded ? tr('Show less') : tr('Read more') }}
            <Icon name="chevron-down" size="sm" :class="{ 'rotate-180': expanded }" />
        </button>
    </div>
</template>
