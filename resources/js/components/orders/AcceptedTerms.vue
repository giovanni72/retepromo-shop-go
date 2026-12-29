<script setup lang="ts">
import type { SaleTerms } from '../../types/content';
import { useRegionalDate } from '../../composables/regionalDate';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messages from '../../../translations/ui/shop.json';
import RichContent from '../RichContent.vue';
defineProps<{ terms: SaleTerms }>();
const tr = useInterfaceLanguage(messages);
const date = useRegionalDate();
</script>
<template>
    <details class="surface-frame grid min-w-0 gap-4 px-5 py-4 text-sm">
        <summary class="cursor-pointer font-semibold text-mare-800">
            {{ tr('Accepted terms of sale') }} · {{ terms.locale.toUpperCase() }} · v{{ terms.revision }}
            <time v-if="terms.accepted_at" :datetime="terms.accepted_at"> · {{ date(terms.accepted_at) }}</time>
        </summary>
        <div :lang="terms.locale" class="mt-4 grid min-w-0 gap-3">
            <h3 class="font-semibold">{{ terms.title }}</h3>
            <RichContent :body="terms.body" :rich="terms.rich" />
        </div>
    </details>
</template>
