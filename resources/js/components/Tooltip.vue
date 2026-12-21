<script setup lang="ts">
import { ref, useId, watch } from 'vue';

const props = withDefaults(
    defineProps<{ text: string; floating?: boolean; placement?: 'top' | 'bottom'; align?: 'center' | 'end' }>(),
    {
        placement: 'top',
    },
);
defineSlots<{ default(props: { describedBy: string }): unknown }>();

const id = useId();
const open = ref(false);

const tooltip = ref<HTMLElement>();
const position = ref<{ top: string; left: string }>();

function show(event: Event) {
    if (props.floating && tooltip.value) {
        const anchor = (event.currentTarget as HTMLElement).getBoundingClientRect();
        const { width, height } = tooltip.value.getBoundingClientRect();
        const gap = 8;
        const above = anchor.top - height - gap;
        const left = Math.max(
            gap,
            Math.min(anchor.left + (anchor.width - width) / 2, document.documentElement.clientWidth - width - gap),
        );
        position.value = { left: left + 'px', top: (above >= gap ? above : anchor.bottom + gap) + 'px' };
    }
    open.value = true;
}

function hide() {
    open.value = false;
}

watch(open, (visible, _, cleanup) => {
    if (!visible || !props.floating) return;
    window.addEventListener('scroll', hide, true);
    window.addEventListener('resize', hide);
    cleanup(() => {
        window.removeEventListener('scroll', hide, true);
        window.removeEventListener('resize', hide);
    });
});

const placements = {
    top: 'bottom-full mb-2 after:top-full after:border-t-zinc-900',
    bottom: 'top-full mt-2 after:bottom-full after:border-b-zinc-900',
};
</script>

<template>
    <span
        class="relative inline-flex"
        @mouseenter="show"
        @mouseleave="hide"
        @focusin="show"
        @focusout="hide"
        @keydown.esc="hide"
    >
        <slot :described-by="id" />
        <span
            :id="id"
            ref="tooltip"
            role="tooltip"
            :style="position"
            class="pointer-events-none rounded-md bg-zinc-900 px-2 py-1 text-xs font-medium text-white shadow-md transition-opacity duration-150"
            :class="[
                floating
                    ? 'fixed z-[100] w-max max-w-56 wrap-anywhere whitespace-normal'
                    : [
                          'absolute z-20 whitespace-nowrap after:absolute after:border-4 after:border-transparent',
                          placements[placement],
                          align === 'end'
                              ? 'right-0 after:right-3'
                              : 'left-1/2 -translate-x-1/2 after:left-1/2 after:-translate-x-1/2',
                      ],
                open ? 'visible opacity-100' : 'invisible opacity-0',
            ]"
        >
            {{ text }}
        </span>
    </span>
</template>
