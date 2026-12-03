<script setup lang="ts">
import Card from './Card.vue';

defineProps<{ title: string; description?: string }>();
</script>

<template>
    <div class="mx-auto w-full max-w-md">
        <Card>
            <div class="flex flex-col gap-2">
                <h1 class="text-2xl font-semibold tracking-tight text-zinc-900">{{ title }}</h1>
                <p v-if="description" class="text-sm text-zinc-600">{{ description }}</p>
            </div>
            <slot />
        </Card>
    </div>
</template>
