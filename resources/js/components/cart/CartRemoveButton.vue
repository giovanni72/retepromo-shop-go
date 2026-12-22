<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';

import Icon from '../Icon.vue';

const tr = useInterfaceLanguage(messagesIT);
defineProps<{ label: string; busy?: boolean; type: 'button' | 'submit' }>();
</script>

<template>
    <button
        :type="type"
        class="grid size-10 place-items-center rounded-lg text-brand-800 transition-colors enabled:hover:bg-red-50 enabled:hover:text-red-700 focus-visible:outline-2 focus-visible:outline-brand-800 disabled:opacity-50"
        :aria-busy="busy"
        :aria-label="label"
        :title="busy ? tr('Removing…') : label"
    >
        <Icon v-if="busy" name="refresh" class="motion-safe:animate-spin" />
        <Icon v-else name="trash" />
    </button>
</template>
