<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, useId, useTemplateRef, watch } from 'vue';

import Button, { type ButtonVariant } from './Button.vue';
import Icon from './Icon.vue';
import type { IconName } from './icons';

export interface DropdownItem {
    value: string;
    label: string;
    icon?: IconName;
}

const props = withDefaults(
    defineProps<{ label: string; items: DropdownItem[]; variant?: ButtonVariant; align?: 'left' | 'right' }>(),
    { variant: 'secondary', align: 'left' },
);
const emit = defineEmits<{ select: [value: string] }>();

const id = useId();
const open = ref(false);
const root = useTemplateRef<HTMLElement>('root');
const menu = useTemplateRef<HTMLElement>('menu');

const menuItems = () => [...(menu.value?.querySelectorAll<HTMLButtonElement>('[role=menuitem]') ?? [])];

function focusItem(index: number) {
    const items = menuItems();
    items[(index + items.length) % items.length]?.focus();
}

async function show(index = 0) {
    open.value = true;
    await nextTick();
    focusItem(index);
}

function close(returnFocus = true) {
    open.value = false;
    if (returnFocus) root.value?.querySelector<HTMLButtonElement>('[aria-haspopup]')?.focus();
}

function choose(value: string) {
    emit('select', value);
    close();
}

function onMenuKeydown(event: KeyboardEvent) {
    const current = menuItems().indexOf(document.activeElement as HTMLButtonElement);
    const moves: Record<string, number> = {
        ArrowDown: current + 1,
        ArrowUp: current - 1,
        Home: 0,
        End: props.items.length - 1,
    };
    if (event.key in moves) {
        event.preventDefault();
        focusItem(moves[event.key]);
    } else if (event.key === 'Escape') {
        close();
    } else if (event.key === 'Tab') {
        close(false);
    }
}

function onOutsidePointer(event: PointerEvent) {
    if (!root.value?.contains(event.target as Node)) close(false);
}

watch(open, (isOpen) => {
    if (isOpen) document.addEventListener('pointerdown', onOutsidePointer);
    else document.removeEventListener('pointerdown', onOutsidePointer);
});
onBeforeUnmount(() => document.removeEventListener('pointerdown', onOutsidePointer));
</script>

<template>
    <div ref="root" class="relative inline-flex">
        <Button
            :variant="variant"
            aria-haspopup="menu"
            :aria-expanded="open"
            :aria-controls="id"
            @click="open ? close(false) : show()"
            @keydown.down.prevent="show(0)"
            @keydown.up.prevent="show(items.length - 1)"
        >
            {{ label }}
            <Icon name="chevron-down" size="md" class="transition-transform" :class="{ 'rotate-180': open }" />
        </Button>
        <Transition
            enter-from-class="opacity-0 -translate-y-1"
            leave-to-class="opacity-0 -translate-y-1"
            enter-active-class="transition duration-150"
            leave-active-class="transition duration-100"
        >
            <div
                v-show="open"
                class="surface-frame absolute top-full z-30 mt-2.5 min-w-52"
                :class="align === 'right' ? 'right-0' : 'left-0'"
            >
                <div
                    :id="id"
                    ref="menu"
                    role="menu"
                    :aria-label="label"
                    class="flex flex-col gap-0.5 rounded-lg border border-sabbia-700/30 bg-white p-1"
                    @keydown="onMenuKeydown"
                >
                    <button
                        v-for="item in items"
                        :key="item.value"
                        type="button"
                        role="menuitem"
                        tabindex="-1"
                        class="flex items-center gap-2.5 rounded-md px-3 py-2 text-left text-sm font-medium text-zinc-800 outline-none hover:bg-cielo-200/60 focus:bg-cielo-200 focus:text-cielo-900"
                        @click="choose(item.value)"
                    >
                        <Icon v-if="item.icon" :name="item.icon" size="md" class="text-sabbia-700" />
                        {{ item.label }}
                    </button>
                </div>
            </div>
        </Transition>
    </div>
</template>
