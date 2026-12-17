<script setup lang="ts">
defineOptions({ inheritAttrs: false });
defineProps<{ label: string }>();
const checked = defineModel<boolean>({ required: true });
</script>

<template>
    <label
        class="inline-flex min-h-11 w-fit cursor-pointer items-center gap-3 text-sm font-medium has-disabled:cursor-not-allowed has-disabled:opacity-50"
    >
        <input v-model="checked" type="checkbox" role="switch" class="peer sr-only" v-bind="$attrs" />
        <span
            aria-hidden="true"
            class="h-6 w-11 shrink-0 rounded-full bg-zinc-400 p-0.5 peer-checked:bg-brand-800 peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-brand-800 after:block after:size-5 after:rounded-full after:bg-white after:shadow-sm peer-checked:after:translate-x-5 motion-safe:transition-colors motion-safe:after:transition-transform forced-colors:border forced-colors:after:bg-current"
        ></span>
        <span><slot>{{ label }}</slot></span>
    </label>
</template>
