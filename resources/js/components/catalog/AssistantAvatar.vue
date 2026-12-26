<script setup lang="ts">
import artwork from './assistants.webp';
defineProps<{ avatar: { portrait: string; badge: string }; large?: boolean }>();
</script>
<template>
    <svg aria-hidden="true" class="bot" :class="{ portrait: large }" :viewBox="large ? avatar.portrait : avatar.badge">
        <image :href="artwork" width="1536" height="1024" />
    </svg>
</template>
<style scoped>
.bot {
    display: block;
    overflow: hidden;
    border-radius: 50%;
    box-shadow: 0 6px 16px #132f481a;
}
.portrait {
    border-radius: 24px;
    box-shadow: none;
    height: 100%;
    width: auto;
    margin: auto;
}
</style>
