<script setup lang="ts">
import { ref, useId, useTemplateRef, watch } from 'vue';
import Icon from '../Icon.vue';

const props = defineProps<{ src: string; name: string }>();
const trigger = useTemplateRef<HTMLButtonElement>('trigger');
const id = useId();
const position = ref<{ left: string; top: string; width: string; height: string }>();

function show() {
    if (!trigger.value) return;
    const rect = trigger.value.getBoundingClientRect();
    const gap = 12;
    const { clientWidth: width, clientHeight: height } = document.documentElement;
    const right = width - rect.right;
    const below = height - rect.bottom;
    const horizontal = Math.max(right, rect.left);
    const vertical = Math.max(below, rect.top);
    const beside = horizontal >= Math.min(320, height - 2 * gap) + 2 * gap || horizontal >= vertical;
    const size = Math.min(320, width - 2 * gap, height - 2 * gap, (beside ? horizontal : vertical) - 2 * gap);
    if (size <= 0) return;
    const center = (start: number, length: number, limit: number) =>
        Math.max(gap, Math.min(start + (length - size) / 2, limit - size - gap));
    const left = beside
        ? right >= rect.left
            ? rect.right + gap
            : rect.left - gap - size
        : center(rect.left, rect.width, width);
    const top = beside
        ? center(rect.top, rect.height, height)
        : below >= rect.top
          ? rect.bottom + gap
          : rect.top - gap - size;
    position.value = { left: left + 'px', top: top + 'px', width: size + 'px', height: size + 'px' };
}

function hide() {
    position.value = undefined;
}

function dismiss(event: KeyboardEvent) {
    if (event.key === 'Escape') hide();
}

watch(() => props.src, hide);
watch(position, (value, _, cleanup) => {
    if (!value) return;
    window.addEventListener('keydown', dismiss);
    window.addEventListener('scroll', hide, true);
    window.addEventListener('resize', hide);
    cleanup(() => {
        window.removeEventListener('keydown', dismiss);
        window.removeEventListener('scroll', hide, true);
        window.removeEventListener('resize', hide);
    });
});
</script>

<template>
    <button
        v-if="src"
        ref="trigger"
        type="button"
        class="block size-10 shrink-0 cursor-zoom-in rounded-md border border-zinc-200 bg-white p-0.5 focus-visible:outline-2 focus-visible:outline-mare-600"
        :aria-label="'Ingrandisci immagine di ' + name"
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
        class="grid size-10 shrink-0 place-items-center rounded-md border border-zinc-200 bg-zinc-50 text-zinc-400"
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
