<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';
import { computed } from 'vue';

import RichContent from '../../../components/RichContent.vue';
import { useStoreLanguage, type StoreLocale } from '../../../composables/storeLanguage';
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
    <Head :title="seoTitle || name">
        <meta v-if="seoDescription" head-key="description" name="description" :content="seoDescription" />
        <template v-if="publicOrigin">
            <link
                head-key="canonical"
                rel="canonical"
                :href="publicOrigin + path(local, available.includes(language) ? language : primary)"
            />
            <link
                v-for="code in available"
                :key="code"
                :head-key="'alternate-' + code"
                rel="alternate"
                :hreflang="code"
                :href="publicOrigin + path(local, code)"
            />
            <link
                head-key="alternate-default"
                rel="alternate"
                hreflang="x-default"
                :href="publicOrigin + path(local, primary)"
            />
        </template>
    </Head>
    <article :lang="language" class="grid w-full max-w-3xl gap-5">
        <div class="flex flex-wrap items-baseline justify-between gap-4">
            <h1 class="text-3xl font-semibold tracking-tight text-zinc-900 sm:text-4xl">{{ name }}</h1>
            <Link
                v-if="other"
                :href="path(local, other)"
                :lang="other"
                class="text-sm font-medium text-brand-800 underline underline-offset-4"
            >
                {{ other === 'it' ? 'Italiano' : 'English' }}
            </Link>
        </div>
        <RichContent :body="body" :rich="rich" />
    </article>
</template>
