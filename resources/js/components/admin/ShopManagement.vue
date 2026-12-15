<script setup lang="ts">
import { computed, ref } from 'vue';
import Button from '../Button.vue';
import { jsonRequest } from '../../types/requests';

const props = defineProps<{
    store: { domain: string; reference: string; modules: string[]; removal?: string; status: string };
    available: string[];
    labels: Record<string, string>;
}>();
const emit = defineEmits<{ assigned: [string[]]; removed: [string] }>();
const options = computed(() => props.available.filter((id) => !props.store.modules.includes(id)));
const action = ref<'modules' | 'deletions'>();
const selected = ref<string[]>([]);
const backup = ref('full');
const confirmation = ref('');
const password = ref('');
const error = ref('');
const busy = ref(false);
const notice = ref('');
const choices = [
    ['full', 'Completo', 'Database, configurazione del negozio, media privati e immagini condivise associate.'],
    ['database', 'Solo database', 'Conserva i dati senza i file del sito.'],
    ['none', 'Nessun backup', 'Elimina definitivamente il negozio senza creare una copia.'],
];
function close() {
    action.value = undefined;
    selected.value = [];
    backup.value = 'full';
    confirmation.value = '';
    password.value = '';
    error.value = '';
}
async function submit() {
    if (!action.value || busy.value) return;
    busy.value = true;
    error.value = '';
    notice.value = '';
    const { domain, reference, removal } = props.store;
    const base = { domain, reference, password: password.value };
    try {
        if (action.value === 'modules') {
            const response = await jsonRequest<{ modules: string[] }>('/admin/shops/modules', 'post', {
                ...base,
                modules: selected.value,
            });
            emit('assigned', response.modules);
            notice.value =
                props.store.status === 'unavailable'
                    ? 'Moduli assegnati. Saranno attivi al prossimo avvio del negozio.'
                    : 'Moduli attivati.';
        } else {
            const result = await jsonRequest<{ backup: string }>('/admin/shops/deletions', 'post', {
                ...base,
                backup: removal ? 'resume' : backup.value,
                confirmation: confirmation.value,
            });
            emit('removed', result.backup);
        }
        close();
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Operazione non riuscita.';
    } finally {
        busy.value = false;
        password.value = '';
    }
}
</script>
<template>
    <div class="grid w-full min-w-0 gap-2 text-sm">
        <p v-if="notice && !action" role="status" class="text-green-800">{{ notice }}</p>
        <div v-if="!action" class="flex flex-wrap items-center gap-3">
            <Button
                v-if="!store.removal"
                size="sm"
                variant="secondary"
                :disabled="!options.length"
                @click="action = 'modules'"
                >{{ options.length ? 'Attiva moduli' : 'Nessun altro modulo disponibile' }}</Button
            >
            <Button size="sm" variant="danger-text" @click="action = 'deletions'">{{
                store.removal ? 'Completa eliminazione' : 'Elimina negozio'
            }}</Button>
        </div>
        <form
            v-else
            class="grid min-w-0 gap-3 rounded-xl border p-4"
            :class="action === 'deletions' ? 'border-red-200 bg-red-50' : 'border-zinc-200'"
            @submit.prevent="submit"
        >
            <fieldset v-if="action === 'modules'" class="grid gap-2" :disabled="busy">
                <legend class="mb-2 font-semibold">Moduli da aggiungere a {{ store.domain }}</legend>
                <label v-for="id in options" :key="id" class="flex items-center gap-2"
                    ><input v-model="selected" type="checkbox" :value="id" />{{ labels[id] ?? id }}</label
                >
                <p class="text-xs">
                    {{
                        store.status === 'unavailable'
                            ? 'I moduli saranno attivi al prossimo avvio.'
                            : 'Il negozio si riavvierà per applicare le modifiche.'
                    }}
                </p>
            </fieldset>
            <template v-else>
                <strong class="break-all text-red-800">Eliminazione definitiva di {{ store.domain }}</strong>
                <p>Verranno cancellati il database e i file privati. Le immagini condivise resteranno nel centrale.</p>
                <p v-if="store.removal" class="break-all">
                    {{
                        store.removal === 'none'
                            ? 'Eliminazione già avviata senza backup.'
                            : 'Backup già creato in SHOPS_ROOT/deleted-backups/' + store.removal
                    }}
                </p>
                <fieldset v-else class="grid gap-2" :disabled="busy">
                    <legend class="mb-2 font-semibold">Backup prima di eliminare</legend>
                    <label v-for="[value, title, description] in choices" :key="value" class="flex items-start gap-2">
                        <input
                            v-model="backup"
                            type="radio"
                            :name="'backup-' + store.reference"
                            :value="value"
                            class="mt-1"
                        />
                        <span><strong>{{ title }}</strong><span class="block text-xs">{{ description }}</span></span>
                    </label>
                </fieldset>
                <label class="grid gap-1 break-all"
                    >Digita {{ store.domain }} per confermare
                    <textarea
                        rows="1"
                        spellcheck="false"
                        autocapitalize="none"
                        v-model="confirmation"
                        required
                        autocomplete="off"
                        :disabled="busy"
                        class="min-w-0 rounded-lg border border-zinc-300 bg-white px-3 py-2"
                    />
                </label>
            </template>
            <label class="grid gap-1"
                >Password del proprietario centrale
                <input
                    v-model="password"
                    required
                    type="password"
                    autocomplete="current-password"
                    :disabled="busy"
                    class="min-w-0 rounded-lg border border-zinc-300 bg-white px-3 py-2"
            /></label>
            <p v-if="error" role="alert" class="text-red-700">{{ error }}</p>
            <div class="flex flex-wrap gap-2">
                <Button
                    v-if="action === 'modules'"
                    size="sm"
                    type="submit"
                    :disabled="busy || !selected.length || !password"
                    >{{ busy ? 'Attivazione…' : 'Attiva selezionati' }}</Button
                >
                <button
                    v-else
                    type="submit"
                    class="rounded-lg bg-red-700 px-3 py-2 text-xs font-semibold text-white disabled:opacity-50"
                    :disabled="busy || confirmation !== store.domain || !password"
                >
                    {{
                        busy
                            ? 'Operazione in corso…'
                            : store.removal
                              ? 'Completa eliminazione'
                              : backup === 'none'
                                ? 'Elimina senza backup'
                                : 'Crea backup ed elimina'
                    }}
                </button>
                <Button size="sm" variant="secondary" :disabled="busy" @click="close">Annulla</Button>
            </div>
        </form>
    </div>
</template>
