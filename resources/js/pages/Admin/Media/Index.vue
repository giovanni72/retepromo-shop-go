<script setup lang="ts">
import { Head, Link, setLayoutProps } from '@inertiajs/vue3';
import { computed, onMounted, ref, watchEffect } from 'vue';

import MediaBrowser from '../../../components/media/MediaBrowser.vue';
import MediaLibraryForms from '../../../components/media/MediaLibraryForms.vue';
import { useAdminLanguage } from '../../../composables/adminLanguage';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import {
    mediaPath,
    personalMediaPath,
    type MediaFilter,
    type MediaListing,
    type MediaMaintenanceRun,
} from '../../../types/media';

const props = defineProps<{
    personal: boolean;
    listing: MediaListing;
    filter: MediaFilter;
    csrfToken: string;
    maintenance?: MediaMaintenanceRun | null;
}>();
const enhanced = ref(false);
onMounted(() => (enhanced.value = true));
const { t } = useAdminLanguage();
const allowed = useAdminPermissions();
const title = computed(() =>
    props.personal ? t('File personali', 'Personal files') : t('Libreria media', 'Media library'),
);
watchEffect(() => setLayoutProps({ title: title.value }));
</script>

<template>
    <Head :title="title" />
    <div class="grid gap-4">
        <h2 v-if="!enhanced" class="text-xl font-semibold text-sabbia-900">{{ title }}</h2>
        <div class="flex flex-wrap gap-4 text-sm">
            <Link
                v-if="!personal"
                :href="personalMediaPath"
                class="font-medium text-mare-800 underline underline-offset-4"
            >
                {{ t('File personali', 'Personal files') }}
            </Link>
            <template v-else>
                <Link href="/admin/account" class="font-medium text-mare-800 underline underline-offset-4">{{
                    t('Profilo', 'Profile')
                }}</Link>
                <Link
                    v-if="allowed('media.read')"
                    :href="mediaPath"
                    class="font-medium text-mare-800 underline underline-offset-4"
                >
                    {{ t('Libreria condivisa', 'Shared library') }}
                </Link>
            </template>
        </div>
        <MediaBrowser
            v-if="enhanced"
            :key="String(personal)"
            :personal="personal"
            :initial-listing="listing"
            :initial-filter="filter"
        />
        <MediaLibraryForms v-else v-bind="props" />
    </div>
</template>
