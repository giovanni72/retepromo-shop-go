<script setup lang="ts">
import { useInterfaceLanguage } from '../../../resources/js/composables/interfaceLanguage';
import messagesIT from '../../../resources/translations/ui/configurator.json';

import Icon from '@/components/Icon.vue';

const tr = useInterfaceLanguage(messagesIT, 'configurator');
</script>
<template>
    <a
        href="#product-quote"
        class="inline-flex min-h-12 items-center justify-center gap-2 rounded-xl bg-mare-600 px-5 py-3 text-sm font-semibold tracking-wide text-white uppercase transition-colors hover:bg-mare-800"
    >
        <Icon name="list" />{{ tr('Get a quote') }}
    </a>
</template>
