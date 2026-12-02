<script setup lang="ts">
import { usePage } from '@inertiajs/vue3';

import Icon from './Icon.vue';

const page = usePage();
</script>

<template>
    <div
        v-if="typeof page.props.status === 'string' && page.props.status"
        role="status"
        class="flex items-center gap-3 rounded-lg border border-brand-200 bg-brand-50 px-4 py-3 text-sm text-brand-800"
    >
        <Icon name="info" />
        {{ page.props.status }}
    </div>
</template>
