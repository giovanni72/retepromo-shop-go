<script setup lang="ts">
import { photoAttributes, type PhotoLayout, type PhotoPresentation } from './photos';

defineProps<{ url: string; slotSize: PhotoLayout; photo?: PhotoPresentation; alt: string }>();
</script>

<template>
    <img v-bind="photoAttributes(url, slotSize, photo)" :alt="alt" />
</template>
