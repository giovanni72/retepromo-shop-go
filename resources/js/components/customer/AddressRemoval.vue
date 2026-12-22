<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';

import { useForm } from '@inertiajs/vue3';

import Button from '../Button.vue';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{ action: string; csrfToken: string; label: string; revision: number | null }>();

const form = useForm({ revision: props.revision });

function remove() {
    form.revision = props.revision;
    form.delete(props.action);
}
</script>

<template>
    <details class="w-fit">
        <summary class="w-fit cursor-pointer text-sm font-medium text-red-700 hover:underline">
            {{ tr('Remove address') }}
        </summary>
        <form method="post" :action="action" class="mt-2 grid gap-2" @submit.prevent="remove">
            <input type="hidden" name="_method" value="DELETE" />
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="revision" :value="revision ?? ''" />
            <p class="text-sm">{{ tr('Remove the address “:value0”?', { value0: label }) }}</p>
            <Button type="submit" variant="sabbia" class="justify-self-start" :disabled="form.processing">{{
                tr('Confirm removal')
            }}</Button>
        </form>
    </details>
</template>
