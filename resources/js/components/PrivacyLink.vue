<script setup lang="ts">
import { Link, usePage } from '@inertiajs/vue3';
import { computed } from 'vue';
import { useStoreLanguage } from '../composables/storeLanguage';
import { useInterfaceLanguage } from '../composables/interfaceLanguage';
import messages from '../../translations/ui/shop.json';

const page = usePage();
const { path } = useStoreLanguage();
const tr = useInterfaceLanguage(messages);
const privacy = computed(() =>
    page.props.contentNavigation?.find((item) => item.roles?.split(',').includes('privacy')),
);
</script>
<template>
    <Link
        v-if="privacy"
        :href="path('/pages/' + privacy.slug)"
        target="_blank"
        rel="noopener"
        class="w-fit text-sm font-medium text-mare-800 underline underline-offset-2"
        >{{ tr('Read the privacy policy') }}</Link
    >
</template>
