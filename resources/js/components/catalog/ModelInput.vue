<script setup lang="ts" generic="T extends string | number | null">
import FormInput from '../FormInput.vue';

defineOptions({ inheritAttrs: false });
const props = withDefaults(defineProps<{ id: string; label: string; type?: string; error?: string; hint?: string }>(), {
    type: 'text',
});
const value = defineModel<T>({ required: true });

function input(event: Event) {
    const field = event.target as HTMLInputElement;
    if (props.type === 'number') {
        value.value = (Number.isFinite(field.valueAsNumber) ? field.valueAsNumber : null) as T;
    } else {
        value.value = field.value as T;
    }
}
</script>

<template>
    <FormInput
        v-bind="$attrs"
        :id="id"
        :label="label"
        :hint="hint"
        :type="type"
        :error="error"
        :value="value ?? ''"
        @input="input"
    />
</template>
