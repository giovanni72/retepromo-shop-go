<script setup lang="ts">
import { useForm } from '@inertiajs/vue3';
import FormSelect from '@/components/FormSelect.vue';
import Button from '@/components/Button.vue';
import Card from '@/components/Card.vue';
import { useVersion } from './version';
const props = defineProps<{ required: boolean; allowGeneral: boolean; stale: boolean }>();
const version = useVersion();
const form = useForm({ artwork_required: String(props.required) });
async function save() {
    if (!props.stale && props.allowGeneral && (await version.check()))
        form.put('/admin/settings/artwork', { headers: version.headers, preserveScroll: true });
}
</script>
<template>
    <Card title="Personalizzazioni">
        <FormSelect
            id="artwork-required"
            label="File grafico obbligatorio per ogni posizione che accetta allegati"
            v-model="form.artwork_required"
            :options="[
                { value: 'true', label: 'Sì' },
                { value: 'false', label: 'No' },
            ]"
            :error="form.errors.artwork_required"
            :disabled="!allowGeneral || stale || form.processing"
        />
        <Button v-if="allowGeneral" type="button" class="mt-3" :disabled="stale || form.processing" @click="save"
            >Salva preferenza file grafici</Button
        >
    </Card>
</template>
