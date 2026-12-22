<script setup lang="ts">
import { useForm } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import { useStoreLanguage } from '../../composables/storeLanguage';
import { useRegionalDate } from '../../composables/regionalDate';
import Button from '../Button.vue';
import Card from '../Card.vue';
import type { CustomerStatus } from './customerStatus';

export type CustomerEvent = { at: string; it: string; en: string; production?: boolean };
export type Proof = {
    events?: CustomerEvent[];
    version: number;
    files: { id: number; filename: string; caption: string; version: number }[] | null;
    answered_at?: string;
    expires_at?: string;
    notes?: string;
};
const props = defineProps<{
    proof: Proof;
    state: CustomerStatus['customer_proof'];
    endpoint: string;
    revision: number;
}>();
const { text } = useStoreLanguage();
const date = useRegionalDate();
const changes = ref(false);
const form = useForm({
    version: props.proof.version,
    revision: props.revision,
    decision: '',
    notes: '',
    confirm: false,
});
const versions = computed(() => [...new Set(props.proof.files?.map((f) => f.version))]);
const active = computed(() => props.state === 'awaiting_confirmation' && versions.value[0] === props.proof.version);
function submit() {
    if (!active.value || form.processing) return;
    form.decision = changes.value ? 'revision' : 'confirmed';
    form.post(props.endpoint, { preserveScroll: true });
}
</script>
<template>
    <Card id="proof" :title="text('Bozza grafica', 'Artwork proof')" class="scroll-mt-36">
        <div class="grid gap-4 text-sm">
            <p v-if="proof.answered_at">{{ text('Approvata il', 'Approved on') }} {{ date(proof.answered_at) }}</p>
            <p v-if="proof.notes" class="whitespace-pre-line wrap-anywhere">
                {{ text('Modifiche richieste', 'Requested changes') }} · {{ proof.notes }}
            </p>
            <p v-if="active && proof.expires_at">
                {{ text('Verifica tutti i file entro il', 'Review all files by') }} {{ date(proof.expires_at) }}
            </p>
            <details
                v-for="(version, i) in versions"
                :key="version"
                :open="i === 0 && (active || state === 'confirmed')"
                class="rounded-lg border border-zinc-200 p-3"
            >
                <summary class="cursor-pointer font-semibold">
                    {{ text('Versione', 'Version') }} {{ version }} ·
                    {{
                        i === 0 && (active || state === 'confirmed')
                            ? text('Corrente', 'Current')
                            : text('Archivio', 'Archive')
                    }}
                </summary>
                <div
                    v-for="file in proof.files?.filter((f) => f.version === version)"
                    :key="file.id"
                    class="mt-3 flex flex-wrap items-center gap-3 border-t border-zinc-100 pt-3"
                >
                    <div class="min-w-0 grow wrap-anywhere">
                        <p>{{ file.filename }}</p>
                        <p class="text-zinc-600">{{ file.caption }}</p>
                    </div>
                    <a
                        :href="endpoint + '/' + file.id + '?preview=1'"
                        target="_blank"
                        rel="noopener noreferrer"
                        class="font-semibold text-brand-800 underline"
                        >{{ text('Anteprima', 'Preview') }} ↗</a
                    >
                    <a :href="endpoint + '/' + file.id" download class="font-semibold text-brand-800 underline">{{
                        text('Scarica', 'Download')
                    }}</a>
                </div>
            </details>
            <form v-if="active" class="grid gap-3 print:hidden" @submit.prevent="submit">
                <label v-if="changes" class="grid gap-2"
                    >{{ text('Descrivi le modifiche richieste', 'Describe the requested changes')
                    }}<textarea
                        v-model="form.notes"
                        required
                        maxlength="2000"
                        rows="4"
                        class="rounded-lg border border-zinc-300 p-3"
                    />
                </label>
                <label v-else class="flex items-start gap-2"
                    ><input v-model="form.confirm" type="checkbox" required class="mt-1" />{{
                        text(
                            'Ho verificato la bozza e autorizzo la produzione.',
                            'I have checked the proof and authorize production.',
                        )
                    }}</label
                >
                <p v-for="error in form.errors" :key="error" role="alert" class="text-red-700">{{ error }}</p>
                <div class="flex flex-wrap gap-3">
                    <Button
                        type="submit"
                        :disabled="form.processing || (changes ? !form.notes.trim() : !form.confirm)"
                        >{{
                            changes ? text('Invia richiesta', 'Send request') : text('Approva bozza', 'Approve proof')
                        }}</Button
                    >
                    <Button
                        variant="secondary"
                        :disabled="form.processing"
                        @click="
                            changes = !changes;
                            form.confirm = false;
                            form.clearErrors();
                        "
                        >{{
                            changes ? text('Annulla', 'Cancel') : text('Richiedi modifiche', 'Request changes')
                        }}</Button
                    >
                </div>
            </form>
        </div>
    </Card>
</template>
