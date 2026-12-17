<script setup lang="ts">
import { useId } from 'vue';

import Icon from './Icon.vue';
import type { IconName } from './icons';

export interface SegmentedOption {
    value: string;
    label: string;
    icon?: IconName;
    description?: string;
}

defineOptions({ inheritAttrs: false });
const props = defineProps<{
    label: string;
    options: SegmentedOption[];
    name?: string;
    hideLabel?: boolean;
}>();
const model = defineModel<string>({ required: true });
const id = useId();
const name = props.name ?? id;
</script>

<template>
    <fieldset class="flex min-w-0 flex-col gap-1.5 disabled:opacity-60" v-bind="$attrs">
        <legend class="mb-1.5 text-sm font-medium text-zinc-900" :class="{ 'sr-only': hideLabel }">
            {{ label }}
        </legend>
        <div
            class="grid w-full gap-1 rounded-xl bg-zinc-100 p-1 sm:auto-cols-fr sm:grid-flow-col"
            :class="options.some((option) => option.description) ? '' : 'sm:w-fit'"
        >
            <label
                v-for="option in options"
                :key="option.value"
                class="flex cursor-pointer items-start gap-2.5 rounded-lg px-3.5 py-2 text-sm text-zinc-600 transition has-checked:bg-white has-checked:text-zinc-900 has-checked:shadow-sm has-checked:ring-1 has-checked:ring-zinc-900/5 has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-mare-600 has-disabled:cursor-not-allowed hover:text-zinc-900"
            >
                <input v-model="model" type="radio" :name="name" :value="option.value" class="sr-only" />
                <Icon
                    v-if="option.icon"
                    :name="option.icon"
                    size="md"
                    class="mt-0.5"
                    :class="model === option.value ? 'text-mare-600' : 'text-zinc-400'"
                />
                <span class="grid gap-0.5">
                    <span class="font-medium">{{ option.label }}</span>
                    <span v-if="option.description" class="text-xs text-zinc-500">{{ option.description }}</span>
                </span>
            </label>
        </div>
    </fieldset>
</template>
