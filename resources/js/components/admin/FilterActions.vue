<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { Link } from '@inertiajs/vue3';
import Button from '../Button.vue';

const tr = useInterfaceLanguage(messagesIT);
defineProps<{ resetHref: string; count: number }>();

const advancedOpen = defineModel<boolean>({ required: true });
</script>

<template>
    <div class="col-span-2 flex flex-wrap items-center gap-3 @min-[54rem]:col-span-1">
        <Button
            variant="secondary"
            icon="sliders"
            class="min-h-9! py-1! [@media(scripting:none)]:hidden!"
            aria-controls="advanced-filters"
            :aria-expanded="advancedOpen"
            @click="advancedOpen = !advancedOpen"
        >
            {{ tr('More filters') }}{{ count ? ` (${count})` : '' }}
        </Button>
        <Button type="submit" class="min-h-9! py-1!">{{ tr('Apply') }}</Button>
        <Link :href="resetHref" class="text-sm font-semibold text-mare-800 hover:underline">{{ tr('Reset') }}</Link>
    </div>
</template>
