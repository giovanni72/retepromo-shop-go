<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { useForm } from '@inertiajs/vue3';
import { ref, watch } from 'vue';
import Card from '../Card.vue';
import Button from '../Button.vue';
import FormFile from '../FormFile.vue';
import FormSelect from '../FormSelect.vue';
import FormCheckbox from '../FormCheckbox.vue';

const tr = useInterfaceLanguage(messagesIT);
export type OrderDocument = {
    id: number;
    filename: string;
    revision: number;
    kind: 'invoice' | 'delivery' | 'other';
    shared: boolean;
    author?: string;
};
const props = defineProps<{
    files: OrderDocument[];
    endpoint: string;
    revision: number;
    admin?: boolean;
    writable?: boolean;
    english?: boolean;
}>();
const t = (it: string, en: string) => (props.english ? en : it);
const labels = {
    invoice: t('Fattura', 'Invoice'),
    delivery: t('Documento di trasporto', 'Delivery note'),
    other: t('Altro documento', 'Other document'),
};
const upload = useForm({ kind: 'other', revision: props.revision, shared: false, file: undefined as File | undefined });
const remove = useForm({});
const selected = ref<number>();
const picker = ref(0);
function reset() {
    upload.reset();
    upload.revision = props.revision;
    picker.value++;
    selected.value = undefined;
}
watch(() => [props.revision, props.endpoint], reset);
function send() {
    if (!upload.file || upload.processing) return;
    upload.post(props.endpoint, { preserveScroll: true, onSuccess: reset });
}
</script>
<template>
    <Card
        v-if="admin || files?.length"
        :title="t('Documenti commerciali', 'Commercial documents')"
        icon="document"
        class="print:hidden"
    >
        <div class="grid gap-4">
            <p v-if="!files?.length" class="text-sm text-zinc-600">{{ tr('No attached document.') }}</p>
            <div
                v-for="doc in files"
                :key="doc.id"
                class="flex flex-wrap items-center justify-between gap-2 border-b border-zinc-100 pb-3"
            >
                <div class="grid min-w-0 gap-1">
                    <span class="text-sm font-medium">{{ labels[doc.kind] }}</span>
                    <a class="wrap-anywhere text-mare-800 underline" :href="endpoint + '/' + doc.id" download>{{
                        doc.filename
                    }}</a>
                    <span v-if="admin" class="text-xs text-zinc-600"
                        >Rev. {{ doc.revision }} · {{ doc.author }} ·
                        {{ doc.shared && revision === doc.revision ? tr('Visible to customer') : tr('Internal') }}</span
                    >
                </div>
                <template v-if="writable">
                    <div v-if="selected === doc.id" class="flex flex-wrap items-center gap-2">
                        <span class="text-sm">{{ tr('Delete the file?') }}</span>
                        <Button variant="secondary" :disabled="remove.processing" @click="selected = undefined">{{
                            tr('Cancel')
                        }}</Button>
                        <Button
                            :disabled="remove.processing"
                            @click="remove.delete(endpoint + '/' + doc.id, { preserveScroll: true })"
                            >{{ tr('Delete') }}</Button
                        >
                    </div>
                    <Button v-else variant="secondary" @click="selected = doc.id">{{ tr('Remove') }}</Button>
                </template>
            </div>
            <form v-if="writable" class="grid gap-3" @submit.prevent="send">
                <FormSelect
                    id="order-document-kind"
                    v-model="upload.kind"
                    :label="tr('Type of document')"
                    :options="Object.entries(labels).map(([value, label]) => ({ value, label }))"
                />
                <FormFile
                    :key="picker"
                    v-model="upload.file"
                    :label="tr('PDF document (maximum 10 MB)')"
                    accept=".pdf,application/pdf"
                    required
                />
                <label class="flex items-center gap-2 text-sm"
                    ><FormCheckbox v-model="upload.shared" /> {{ tr('Show to customer for current review') }}</label
                >
                <p v-if="upload.errors.file" class="text-sm text-red-700" role="alert">{{ upload.errors.file }}</p>
                <Button class="justify-self-start" type="submit" :disabled="upload.processing || !upload.file">{{
                    tr('Attachment document')
                }}</Button>
            </form>
        </div>
    </Card>
</template>
