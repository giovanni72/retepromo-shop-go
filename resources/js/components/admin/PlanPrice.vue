<script setup lang="ts">
defineProps<{ label: string }>();
const cents = defineModel<number>({ required: true });
function update(e: Event) {
    const el = e.target as HTMLInputElement;
    cents.value = el.validity.valid ? Math.round(el.valueAsNumber * 100) : NaN;
}
</script>
<template>
    <label
        >{{ label }} (€)<input
            type="number"
            step="0.01"
            min="0"
            required
            :value="Number.isFinite(cents) ? cents / 100 : ''"
            @change="update"
    /></label>
</template>
