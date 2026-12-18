<script setup lang="ts">
import { Head } from '@inertiajs/vue3';
import ButtonLink from '../../../components/ButtonLink.vue';
import PageHeader from '../../../components/PageHeader.vue';
import { computed, onMounted, ref } from 'vue';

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
</script>

<template>
    <Head :title="title" />
    <div class="grid gap-4">
        <PageHeader
            :title="title"
            :description="
                personal
                    ? t(
                          'Immagini caricate da te, visibili solo nel tuo account.',
                          'Images you uploaded, visible only in your account.',
                      )
                    : t(
                          'Immagini condivise usate da prodotti, banner e pagine.',
                          'Shared images used by products, banners and pages.',
                      )
            "
        >
            <template #actions>
                <ButtonLink v-if="!personal" :href="personalMediaPath" variant="secondary" icon="folder">
                    {{ t('File personali', 'Personal files') }}
                </ButtonLink>
                <template v-else>
                    <ButtonLink href="/admin/account" variant="secondary">{{ t('Profilo', 'Profile') }}</ButtonLink>
                    <ButtonLink v-if="allowed('media.read')" :href="mediaPath" variant="secondary" icon="folder">
                        {{ t('Libreria condivisa', 'Shared library') }}
                    </ButtonLink>
                </template>
            </template>
        </PageHeader>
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
