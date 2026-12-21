<script setup lang="ts">
import { nextTick, ref, watch } from 'vue';

const props = defineProps<{ label: string; open?: boolean }>();
const panel = ref<HTMLElement>();
watch(
    () => props.open,
    async (open) => {
        if (!open) return;
        await nextTick();
        panel.value?.scrollIntoView({ block: 'nearest' });
    },
);
</script>

<template>
    <div
        class="grid min-h-10 grid-cols-[7.5rem_minmax(0,1fr)] items-center gap-x-4 gap-y-1.5 border-b border-zinc-200 px-4 py-1.5 sm:grid-cols-[10rem_minmax(0,1fr)_auto]"
    >
        <dt class="text-zinc-600">{{ label }}</dt>
        <dd class="min-w-0 font-mono text-[13px] break-words text-zinc-900"><slot /></dd>
        <dd v-if="$slots.actions" class="col-start-2 flex flex-wrap gap-1.5 sm:col-start-3 sm:justify-end">
            <slot name="actions" />
        </dd>
        <dd v-if="open" ref="panel" class="col-span-full -mx-4 mt-1 -mb-1.5 border-t border-zinc-200 bg-zinc-50 p-4">
            <slot name="panel" />
        </dd>
    </div>
</template>
