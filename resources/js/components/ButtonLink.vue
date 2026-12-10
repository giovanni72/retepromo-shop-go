<script setup lang="ts">
import { Link } from '@inertiajs/vue3';
import Icon from './Icon.vue';
import type { IconName } from './icons';
defineProps<{ href: string; icon?: IconName }>();
</script>
<template>
    <Link
        :href="href"
        class="inline-flex min-h-11 items-center gap-2 rounded-lg bg-mare-600 px-4 font-semibold text-white hover:bg-mare-800 focus-visible:outline-2 focus-visible:outline-offset-2"
    >
        <Icon v-if="icon" :name="icon" /><slot />
    </Link>
</template>
