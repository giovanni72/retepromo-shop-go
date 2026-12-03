<script setup lang="ts">
import { Head, setLayoutProps } from '@inertiajs/vue3';

import MediaBrowser from '../../../components/media/MediaBrowser.vue';

setLayoutProps({ title: 'Libreria immagini' });
</script>

<template>
    <Head title="Libreria immagini" />
    <MediaBrowser />
</template>
