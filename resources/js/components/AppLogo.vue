<script setup lang="ts">
import { ref } from 'vue';
import CatalogImage from './catalog/CatalogImage.vue';
import { Link, usePage } from '@inertiajs/vue3';

withDefaults(defineProps<{ href?: string; admin?: boolean }>(), { href: '/' });

const page = usePage();
const failedLogo = ref('');
</script>

<template>
    <Link v-if="admin" :href="href" class="inline-flex min-w-0 items-center justify-center text-zinc-900">
        <img
            v-if="page.props.storeBranding?.logo && failedLogo !== page.props.storeBranding.logo"
            :src="page.props.storeBranding.logo"
            :alt="page.props.name"
            class="h-11 w-full object-contain"
            @error="failedLogo = page.props.storeBranding?.logo ?? ''"
        />
        <span v-else class="truncate text-lg font-semibold">{{ page.props.name }}</span>
    </Link>
    <Link
        v-else
        :href="href"
        class="inline-flex min-w-0 items-center gap-2.5 font-semibold tracking-tight text-zinc-900"
    >
        <CatalogImage
            v-if="page.props.storeBranding?.logo"
            :url="page.props.storeBranding.logo"
            :photo="page.props.storeBranding.logo_photo"
            slot-size="logo"
            alt=""
            class="h-auto max-h-9 w-auto max-w-14 sm:max-w-24 object-contain"
        />
        <span
            v-else
            class="grid size-8 shrink-0 place-items-center rounded-lg bg-brand-600 text-sm font-bold text-white"
        >
            {{ page.props.name.charAt(0) }}
        </span>
        <span class="truncate">{{ page.props.name }}</span>
    </Link>
</template>
