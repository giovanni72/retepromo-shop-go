<script setup lang="ts">
import { useRegionalFormat } from '../../../resources/js/composables/regionalFormat';
import { useInterfaceLanguage } from '../../../resources/js/composables/interfaceLanguage';
import messagesIT from '../../../resources/translations/ui/configurator.json';

import { useForm } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import Card from '@/components/Card.vue';
import Button from '@/components/Button.vue';
import { mockupLabels, type Mockup } from '@/types/mockups';
import { useVersion } from './version';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT, 'configurator');
const props = defineProps<{ proposal: Mockup; path: string; writable: boolean }>();
const version = useVersion();
const editing = computed(() => props.writable && props.proposal.state !== 'confirmed');
const waiting = computed(() => props.proposal.state === 'awaiting_confirmation');
const fileInput = ref<HTMLInputElement>();
const form = useForm(() => ({ file: null as File | null, caption: '', mockup: '' }));
const date = (value: string) =>
    new Date(value).toLocaleString(formats.locale.value, {
        dateStyle: 'short',
        timeStyle: 'short',
        timeZone: formats.zone.value,
    });
function choose(event: Event) {
    form.file = (event.target as HTMLInputElement).files?.[0] ?? null;
}
async function submit(action: 'upload' | 'send' | 'remove' | 'reopen', fileID = 0) {
    if (!props.writable || form.processing || (action !== 'reopen' && !editing.value)) return;
    const { revision, version: sequence } = props.proposal;
    if (action === 'remove' && !window.confirm('Rimuovere il file dalla proposta?')) return;
    if (
        action === 'reopen' &&
        !window.confirm('Riaprire la proposta? Per ottenere una nuova conferma dovrai inviarla di nuovo.')
    )
        return;
    if (!(await version.check())) return;
    form.transform(({ file, caption }) => ({
        action,
        version: sequence,
        revision,
        file_id: fileID,
        ...(action === 'upload' ? { file, caption } : {}),
    })).post(props.path, {
        headers: version.headers,
        preserveScroll: true,
        onSuccess: () => {
            if (action === 'upload') {
                form.reset();
                if (fileInput.value) fileInput.value.value = '';
            }
        },
    });
}
</script>
<template>
    <Card title="Mockup" icon="document">
        <div class="grid gap-4 text-sm">
            <div class="flex flex-wrap items-center justify-between gap-2">
                <strong
                    class="rounded-md px-3 py-1"
                    :class="{
                        'bg-zinc-100 text-zinc-700': proposal.state === 'none',
                        'bg-amber-100 text-amber-900': proposal.state === 'to_prepare',
                        'bg-blue-100 text-blue-900': waiting,
                        'bg-red-100 text-red-900': proposal.state === 'revision',
                        'bg-emerald-100 text-emerald-900': proposal.state === 'confirmed',
                    }"
                    >{{ mockupLabels[proposal.state] }}</strong
                >
                <Button
                    v-if="writable && (waiting || proposal.state === 'confirmed')"
                    variant="secondary"
                    size="sm"
                    :disabled="form.processing"
                    @click="submit('reopen')"
                    >{{ tr('Reopening proposal') }}</Button
                >
            </div>
            <p v-if="!writable" class="text-zinc-600">{{ tr('Attached and sent in read-only.') }}</p>
            <p v-if="proposal.notes" class="whitespace-pre-wrap rounded-md bg-red-50 p-3 wrap-anywhere">
                <strong>{{ tr('Customer request') }}</strong><br />{{ proposal.notes }}
            </p>
            <p v-if="proposal.expires_at">
                {{ tr('Deadline for the link') }} {{ date(proposal.expires_at)
                }}{{ tr('. By editing files or sending the proposal again, the previous link will stop working.') }}
            </p>
            <template v-if="proposal.state !== 'none'">
                <div
                    v-for="file in proposal.files"
                    :key="file.id"
                    class="flex items-center justify-between gap-3 border-b border-zinc-200 pb-2"
                >
                    <div class="min-w-0 wrap-anywhere">
                        <a class="font-medium text-brand-800 underline" :href="path + '/' + file.id">{{
                            file.filename
                        }}</a>
                        <p>{{ file.caption }}</p>
                    </div>
                    <Button
                        v-if="editing"
                        variant="secondary"
                        size="sm"
                        :disabled="form.processing"
                        @click="submit('remove', file.id)"
                        >{{ tr('Remove') }}</Button
                    >
                </div>
                <template v-if="editing">
                    <form class="grid gap-3 rounded-lg bg-zinc-50 p-4" @submit.prevent="submit('upload')">
                        <label class="grid min-w-0 gap-1"
                            >{{ tr('User files · PDF, JPG, PNG or WebP up to 10 MB') }}
                            <input
                                ref="fileInput"
                                type="file"
                                class="w-full cursor-pointer file:mr-3 file:rounded-md file:border file:border-zinc-300 file:bg-white file:px-3 file:py-2"
                                required
                                accept=".pdf,.jpg,.jpeg,.png,.webp"
                                @change="choose"
                        /></label>
                        <label class="grid gap-1"
                            >{{ tr('Description for the customer (optional)') }}
                            <input
                                v-model="form.caption"
                                class="min-w-0 rounded-md border border-zinc-300 bg-white px-3 py-2"
                                maxlength="500"
                        /></label>
                        <Button
                            type="submit"
                            class="justify-self-start"
                            variant="secondary"
                            :disabled="form.processing || !form.file"
                            >{{ tr('Attach file') }}</Button
                        >
                    </form>
                    <p v-if="form.file">{{ tr('Attach the selected file before sending.') }}</p>
                    <div v-if="proposal.files.length" class="flex flex-wrap items-center justify-between gap-3">
                        <span class="wrap-anywhere">{{ proposal.email }} {{ tr('· link valid 7 days') }}</span>
                        <Button :disabled="form.processing || !!form.file || !proposal.email" @click="submit('send')">{{
                            waiting ? tr('Send again') : tr('Send proposal to the customer')
                        }}</Button>
                    </div>
                </template>
            </template>
            <p v-if="form.hasErrors" role="alert" class="text-red-700">{{ Object.values(form.errors)[0] }}</p>
            <details v-if="proposal.history.length">
                <summary class="cursor-pointer font-medium">{{ tr('Mockup History') }}</summary>
                <p v-for="(item, index) in proposal.history" :key="index" class="mt-2 wrap-anywhere">
                    <span class="text-zinc-500">{{ date(item.at) }} · {{ item.actor }}</span><br />{{ item.message }}
                </p>
            </details>
        </div>
    </Card>
</template>
