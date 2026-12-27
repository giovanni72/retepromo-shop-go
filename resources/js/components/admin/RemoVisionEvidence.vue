<script setup lang="ts">
import { Link } from '@inertiajs/vue3';
import type { VisualResult } from '../../types/adminRemo';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messages from '../../../translations/ui/remoInstructions.json';
import Icon from '../Icon.vue';
defineProps<{ result: VisualResult; product: number }>();
const tr = useInterfaceLanguage(messages);
</script>
<template>
    <div class="my-1 space-y-1.5 rounded-lg border border-mare-700/15 bg-white p-2 text-xs text-zinc-800">
        <div class="flex flex-wrap items-center gap-1 font-semibold text-mare-800">
            <Icon name="image" class="size-4" />
            {{ result.photos ? tr('Photos checked') + ' · ' + result.photos : tr('No readable photo') }}
        </div>
        <div v-for="detail in result.details" :key="detail.feature" class="wrap-anywhere">
            <p class="font-medium">
                {{ detail.feature }} ·
                <span :class="detail.verdict === 'unknown' ? 'text-amber-800' : 'text-mare-800'">{{
                    detail.verdict === 'yes'
                        ? tr('Confirmed visually')
                        : detail.verdict === 'no'
                          ? tr('Ruled out visually')
                          : tr('Needs review')
                }}</span>
                <span v-if="detail.reused" class="rounded bg-zinc-100 px-1 text-zinc-600">{{
                    tr('Reused observation')
                }}</span>
            </p>
            <p v-if="detail.evidence !== result.reason" class="text-zinc-600">{{ detail.evidence }}</p>
        </div>
        <p v-if="result.note" class="text-violet-900">{{ result.note }}</p>
        <p :class="result.ids?.length ? 'text-zinc-600' : 'text-amber-900'">{{ result.reason }}</p>
        <Link
            :href="'/admin/catalog/products/' + product"
            target="_blank"
            rel="noopener"
            class="inline-flex font-semibold text-mare-800 underline"
            >{{ tr('View product and photos') }}</Link
        >
    </div>
</template>
