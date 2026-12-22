<script setup lang="ts">
import { Link } from '@inertiajs/vue3';
import { computed } from 'vue';

import RichContent from '../../../components/RichContent.vue';
import { useRegistry, useStoreLanguage, type StoreLocale } from '../../../composables/storeLanguage';
const { languageNames } = useRegistry();
const props = defineProps<{
    slug: string;
    name: string;
    body: string;
    rich: boolean;
    seoTitle: string;
    seoDescription: string;
    language: StoreLocale;
    hasEnglish: boolean;
    publicOrigin: string;
}>();
const { enabled, primary, path } = useStoreLanguage();
const local = computed(() => '/pages/' + props.slug);
const available = computed(() =>
    enabled.value.filter((code) => code !== 'en' || props.hasEnglish || primary.value === 'en'),
);
const other = computed(() => available.value.find((code) => code !== props.language));
</script>
<template>
    <article :lang="language" class="grid w-full max-w-3xl gap-5">
        <div class="flex flex-wrap items-baseline justify-between gap-4">
            <h1 class="text-3xl font-semibold tracking-tight text-zinc-900 sm:text-4xl">{{ name }}</h1>
            <Link
                v-if="other"
                :href="path(local, other)"
                :lang="other"
                class="text-sm font-medium text-brand-800 underline underline-offset-4"
            >
                {{ languageNames[other] }}
            </Link>
        </div>
        <RichContent :body="body" :rich="rich" />
    </article>
</template>
