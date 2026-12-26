<script setup lang="ts">
import { onMounted, useTemplateRef, watch } from 'vue';
import { useAdminFilters } from '../../composables/adminFilters';

const props = defineProps<{
    action: string;
    only: string[];
    results?: object;
    resetHref?: string;
    preserveState?: boolean;
}>();
const form = useTemplateRef('form');
const { dirty, processing, remember, inspect, apply } = useAdminFilters(props);
onMounted(() => remember(read()));
watch(
    () => props.results,
    () => remember(read()),
    { flush: 'post' },
);

function read() {
    return new FormData(form.value!);
}

function change(event: Event) {
    const target = event.target;
    if (target instanceof HTMLSelectElement && target.name === 'per_page') {
        apply(read(), true);
    } else {
        inspect(read());
    }
}
</script>

<template>
    <form
        ref="form"
        method="get"
        role="search"
        :action="action"
        :aria-busy="processing"
        :inert="processing"
        @input="inspect(read())"
        @change="change"
        @submit.prevent="apply(read())"
    >
        <slot v-bind="{ dirty, processing, resetHref: resetHref ?? action, only, preserveState }" />
    </form>
</template>
