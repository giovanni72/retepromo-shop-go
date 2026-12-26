<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { onMounted, ref } from 'vue';
import { Link } from '@inertiajs/vue3';
import Button from '../Button.vue';

const tr = useInterfaceLanguage(messagesIT);
withDefaults(
    defineProps<{
        resetHref?: string;
        count?: number;
        dirty?: boolean;
        processing?: boolean;
        only?: string[];
        preserveState?: boolean;
    }>(),
    { dirty: true },
);
const advancedOpen = defineModel<boolean>();
const enhanced = ref(false);
onMounted(() => (enhanced.value = true));
</script>

<template>
    <div class="flex flex-wrap items-center gap-3" :class="count !== undefined && 'col-span-2 @min-[54rem]:col-span-1'">
        <Button
            v-if="count !== undefined"
            variant="secondary"
            icon="sliders"
            class="min-h-9! py-1! [@media(scripting:none)]:hidden!"
            aria-controls="advanced-filters"
            :aria-expanded="advancedOpen"
            @click="advancedOpen = !advancedOpen"
        >
            {{ tr('More filters') }}{{ count ? ` (${count})` : '' }}
        </Button>
        <Button
            type="submit"
            class="min-h-9! py-1!"
            :disabled="enhanced && (!dirty || processing)"
            :aria-busy="processing"
        >
            {{ processing ? tr('Update…') : tr('Apply') }}
        </Button>
        <Link
            v-if="resetHref"
            :href="resetHref"
            :only="only"
            :preserve-state="preserveState"
            preserve-scroll
            class="text-sm font-semibold text-mare-800 hover:underline"
            >{{ tr('Reset') }}</Link
        >
        <slot v-else />
    </div>
</template>
