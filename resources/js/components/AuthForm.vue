<script setup lang="ts">
import { Form, usePage } from '@inertiajs/vue3';

defineProps<{ action: string; csrfToken: string; resetOnError?: string[]; resetOnSuccess?: string[] }>();
const page = usePage();
</script>

<template>
    <Form
        :action="action"
        method="post"
        :reset-on-error="resetOnError"
        :reset-on-success="resetOnSuccess"
        v-slot="{ errors, processing }"
    >
        <input type="hidden" name="_token" :value="csrfToken" />
        <slot :errors="{ ...page.props.errors, ...errors }" :processing="processing" />
    </Form>
</template>
