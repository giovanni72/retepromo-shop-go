<script setup lang="ts">
import { computed, ref } from 'vue';
import CatalogImage from './catalog/CatalogImage.vue';
import { Link, usePage } from '@inertiajs/vue3';

withDefaults(defineProps<{ href?: string; admin?: boolean; header?: boolean }>(), { href: '/' });

const page = usePage();
const failedLogo = ref('');
const logo = computed(() => {
    const url = page.props.storeBranding?.logo;
    return url && url !== failedLogo.value ? url : '';
});
</script>

<template>
    <Link v-if="admin" :href="href" class="inline-flex min-w-0 items-center justify-center text-zinc-900">
        <img
            v-if="logo"
            :src="logo"
            :alt="page.props.name"
            class="h-11 w-full object-contain"
            @error="failedLogo = logo"
        />
        <span v-else class="truncate text-lg font-semibold">{{ page.props.name }}</span>
    </Link>
    <Link
        v-else
        :href="href"
        :class="{ 'max-w-32 sm:max-w-42': header && logo }"
        class="inline-flex min-w-0 items-center gap-2.5 font-semibold tracking-tight text-zinc-900"
    >
        <CatalogImage
            v-if="logo"
            @error="failedLogo = logo"
            :url="logo"
            :photo="page.props.storeBranding?.logo_photo"
            :slot-size="header ? 'headerLogo' : 'logo'"
            :alt="header ? page.props.name : ''"
            class="h-auto w-auto object-contain"
            :class="header ? 'max-h-13 max-w-full sm:max-h-16' : 'max-h-9 max-w-14 sm:max-w-24'"
        />
        <span
            v-else
            class="grid size-8 shrink-0 place-items-center rounded-lg bg-brand-600 text-sm font-bold text-white"
        >
            {{ page.props.name.charAt(0) }}
        </span>
        <span v-if="!header || !logo" class="truncate">{{ page.props.name }}</span>
    </Link>
</template>
