<script setup lang="ts">
import { Form } from '@inertiajs/vue3';

defineProps<{ action: string; csrfToken: string; methodOverride?: 'PUT' | 'DELETE' }>();
</script>

<template>
    <Form :action="action" method="post">
        <input type="hidden" name="_token" :value="csrfToken" />
        <input v-if="methodOverride" type="hidden" name="_method" :value="methodOverride" />
        <slot />
    </Form>
</template>
