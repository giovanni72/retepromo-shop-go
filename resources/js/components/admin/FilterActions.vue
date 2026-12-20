<script setup lang="ts">
import { Link } from '@inertiajs/vue3';
import { useAdminLanguage } from '../../composables/adminLanguage';
import Button from '../Button.vue';

defineProps<{ resetHref: string; count: number }>();
const { t } = useAdminLanguage();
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
            {{ t('Altri filtri', 'More filters') }}{{ count ? ` (${count})` : '' }}
        </Button>
        <Button type="submit" class="min-h-9! py-1!">{{ t('Applica', 'Apply') }}</Button>
        <Link :href="resetHref" class="text-sm font-semibold text-mare-800 hover:underline">{{
            t('Azzera', 'Reset')
        }}</Link>
    </div>
</template>
