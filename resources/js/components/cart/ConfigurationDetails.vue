<script setup lang="ts" generic="T extends ConfigurationLine">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';

import { variantDescription, type ConfigurationLine } from '../../types/cart';
import { useStoreLanguage } from '../../composables/storeLanguage';

const tr = useInterfaceLanguage(messagesIT);
defineProps<{
    members: { line: T; index: number }[];
    expanded?: boolean;
    lineIds?: number[] | null;
    selectedLineId?: number;
}>();
const { locale } = useStoreLanguage();
</script>
<template>
    <template v-if="members[0] && !members[0].line.configuration_id">
        <p v-if="members[0].line.variant_values?.length" class="wrap-anywhere text-sm font-medium">
            {{ variantDescription(members[0].line, locale) }}
        </p>
        <slot :line="members[0].line" :index="members[0].index" />
    </template>
    <details v-else class="group grid min-w-0 text-sm" :open="expanded">
        <summary class="cursor-pointer font-medium text-brand-800 hover:underline">
            {{ tr('Configuration details') }} · {{ members.length }}
            {{ members.length === 1 ? tr('variant') : tr('variants') }}
        </summary>
        <ul class="mt-2 divide-y divide-zinc-200 border-y border-zinc-200">
            <li
                v-for="{ line, index } in members"
                :key="index"
                :id="lineIds?.[index] ? 'order-line-' + lineIds[index] : undefined"
                :data-selected="selectedLineId !== undefined && selectedLineId === lineIds?.[index] ? '' : undefined"
                class="flex scroll-mt-24 flex-wrap items-center justify-between gap-2 py-2 target:bg-brand-50 data-selected:bg-brand-50"
            >
                <div class="min-w-0 wrap-anywhere">
                    <p class="font-medium">{{ variantDescription(line, locale) }}</p>
                    <p class="text-xs text-zinc-600">
                        {{ line.code }}
                        <span v-if="lineIds?.[index]">· {{ tr('Line') }} #{{ lineIds[index] }}</span>
                    </p>
                    <p v-if="line.issue" class="text-red-700">{{ line.issue }}</p>
                </div>
                <strong class="tabular-nums">{{ line.quantity }} {{ tr('pcs') }}</strong>
                <slot :line="line" :index="index" />
            </li>
        </ul>
        <div v-if="members[0]?.line.prints?.length" class="mt-3 grid gap-1">
            <strong>{{ tr('Printing on all pieces') }}</strong>
            <div v-for="print in members[0].line.prints" :key="print.combination_id" class="wrap-anywhere">
                {{ print.position }} · {{ print.technique }} {{ print.format }}
                <span v-if="print.filename" class="block text-zinc-600">{{ print.filename }}</span>
            </div>
        </div>
    </details>
</template>
