<script setup lang="ts">
import { computed, ref } from 'vue';
import { router } from '@inertiajs/vue3';
import { logLine } from '../../composables/shopConsole';
import { jsonRequest } from '../../types/requests';
import type { Store } from '../../composables/shopProvisioning';
import Button from '../Button.vue';
import FormCheckbox from '../FormCheckbox.vue';
const props = defineProps<{ store: Store; labels: Record<string, string>; plans: string[] }>();
const form = ref({ ...props.store.contract, included: [...(props.store.contract.included ?? [])] });
const password = ref('');
const error = ref('');
const busy = ref(false);
const bytes = ref<number>();
const limit = computed(() => props.store.contract.quotaMiB * 1048576);
const renew = ref(false);
async function usage() {
    bytes.value = undefined;
    busy.value = true;
    error.value = '';
    try {
        const q = new URLSearchParams({ domain: props.store.domain, reference: props.store.reference });
        bytes.value = (await jsonRequest<{ bytes: number }>('/admin/shops/usage?' + q)).bytes;
    } catch {
        error.value = 'Spazio non disponibile.';
    } finally {
        busy.value = false;
    }
}
async function save() {
    if (busy.value) return;
    busy.value = true;
    error.value = '';
    try {
        const { reference, domain } = props.store;
        await jsonRequest('/admin/shops/contracts', 'post', {
            reference,
            domain,
            password: password.value,
            contract: form.value,
            renew: renew.value,
        });
        logLine('ok', domain + ': contratto salvato');
        router.visit(window.location.pathname + window.location.search, { preserveScroll: true });
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Salvataggio non riuscito.';
        logLine('error', props.store.domain + ': ' + error.value);
    } finally {
        password.value = '';
        busy.value = false;
    }
}
</script>
<template>
    <div class="grid gap-3">
        <p class="font-medium text-zinc-900">
            {{ store.contract.plan || 'Nessun piano' }} · {{ store.commercial || 'Da assegnare' }}
            {{ store.contract.ends }}
        </p>
        <p class="text-xs text-zinc-600">
            Creato il {{ new Date(store.createdAt).toLocaleDateString('it-IT') }}
            <span v-if="store.deliveredAt"
                >· Fine allestimento rilevata il {{ new Date(store.deliveredAt).toLocaleDateString('it-IT') }}</span
            >
        </p>
        <form @submit.prevent="save">
            <fieldset :disabled="busy" class="grid gap-3 md:grid-cols-3">
                <label
                    >Cliente o ragione sociale<input
                        v-model.trim="form.customer"
                        maxlength="160"
                        class="form-field"
                        required
                /></label>
                <label>Codice cliente<input v-model.trim="form.code" maxlength="160" class="form-field" /></label>
                <label
                    >Email commerciale<input v-model.trim="form.contact" type="email" required class="form-field"
                /></label>
                <label
                    >Piano<input
                        v-model.trim="form.plan"
                        :list="'plans-' + store.reference"
                        maxlength="160"
                        required
                        class="form-field"
                /></label>
                <datalist :id="'plans-' + store.reference">
                    <option v-for="name in new Set(plans)" :key="name" :value="name" />
                </datalist>
                <label
                    >Attivazione<input v-model="form.starts" type="date" required :readonly="renew" class="form-field"
                /></label>
                <label
                    >Scadenza inclusa<input
                        v-model="form.ends"
                        type="date"
                        :required="form.trial || renew"
                        :min="form.starts"
                        class="form-field"
                /></label>
                <label><FormCheckbox v-model="form.trial" /> Periodo di prova</label>
                <label v-if="store.contract.ends"
                    ><FormCheckbox v-model="renew" @change="form.starts = store.contract.starts" /> Registra rinnovo con
                    nuova scadenza</label
                >
                <div class="col-span-full flex flex-wrap gap-3">
                    <span>Moduli inclusi nel piano</span>
                    <label v-for="(label, id) in labels" :key="id"
                        ><FormCheckbox v-model="form.included" :value="id" /> {{ label }}</label
                    >
                </div>
                <p class="col-span-full text-xs">
                    Assegnazione tecnica dei moduli e sospensione restano manuali. Le scadenze sono calcolate in UTC.
                </p>
                <label
                    >Quota media in MiB (0 senza limite)<input
                        v-model.number="form.quotaMiB"
                        type="number"
                        min="0"
                        max="100000000"
                        required
                        class="form-field"
                /></label>
                <div class="self-end">
                    <Button size="sm" variant="secondary" @click="usage">Calcola spazio media</Button>
                    <p v-if="bytes !== undefined">
                        {{ (bytes / 1048576).toLocaleString('it-IT', { maximumFractionDigits: 2 }) }} MiB occupati
                        <template v-if="limit">
                            su {{ store.contract.quotaMiB }} MiB
                            <strong v-if="bytes >= limit" class="block text-red-700">
                                {{ bytes > limit ? 'Quota superata' : 'Quota esaurita' }}. Svuota il cestino o aumenta
                                la quota.
                            </strong>
                            <strong v-else-if="bytes >= limit * 0.9" class="block text-amber-700"
                                >Resta al massimo il 10% dello spazio.</strong
                            >
                        </template>
                        <span v-else> · Nessun limite</span>
                    </p>
                </div>
                <p class="col-span-full text-xs">
                    La quota salvata blocca le operazioni che superano lo spazio disponibile. Comprende originali,
                    copie, formati generati e cestino. Le foto condivise del catalogo centrale sono escluse. Ridurla
                    conserva i file esistenti.
                </p>
                <label
                    >Password centrale<input
                        v-model="password"
                        class="form-field"
                        type="password"
                        autocomplete="current-password"
                        required
                /></label>
                <div class="col-span-full">
                    <Button type="submit">{{ renew ? 'Registra rinnovo' : 'Salva scheda' }}</Button>
                </div>
            </fieldset>
            <p v-if="error" role="alert">{{ error }}</p>
        </form>
    </div>
</template>
