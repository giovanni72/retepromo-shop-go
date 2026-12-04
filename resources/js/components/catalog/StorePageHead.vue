<script setup lang="ts">
import { Head } from '@inertiajs/vue3';

import { useStoreLanguage } from '../../composables/storeLanguage';

defineProps<{ title: string; description?: string; origin: string; local: string }>();
const { enabled, path, primary } = useStoreLanguage();
</script>

<template>
    <Head :title="title">
        <meta v-if="description" head-key="description" name="description" :content="description" />
        <template v-if="origin">
            <link head-key="canonical" rel="canonical" :href="origin + path(local)" />
            <link
                v-for="code in enabled"
                :key="code"
                :head-key="'alternate-' + code"
                rel="alternate"
                :hreflang="code"
                :href="origin + path(local, code)"
            />
            <link
                head-key="alternate-default"
                rel="alternate"
                hreflang="x-default"
                :href="origin + path(local, primary)"
            />
        </template>
    </Head>
</template>
