<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { logLine } from '../../composables/shopConsole';
import { jsonRequest } from '../../types/requests';
import type { Store } from '../../composables/shopProvisioning';
import Icon from '../Icon.vue';
import Button from '../Button.vue';
import Card from '../Card.vue';
import { router } from '@inertiajs/vue3';
const props = defineProps<{ stores: Store[]; preferred?: string }>();
const available = computed(() => props.stores.filter((s) => !s.removal && s.status !== 'unavailable'));
const reference = ref<string>();
const store = computed(() => available.value.find((s) => s.reference === reference.value));
const domain = ref('');
const archive = ref('');
const password = ref('');
const restore = ref(false);
const busy = ref(false);
const notice = ref('');
watch(
    () => props.preferred,
    (value) => {
        if (!value) return;
        restore.value = false;
        reference.value = value;
    },
    { immediate: true },
);
async function save() {
    if (busy.value || (!restore.value && !store.value)) return;
    busy.value = true;
    notice.value = '';
    try {
        const result = await jsonRequest<{ archive: string }>('/admin/shops/backups', 'post', {
            restore: restore.value,
            domain: restore.value ? domain.value : store.value?.domain,
            reference: restore.value ? undefined : store.value?.reference,
            archive: restore.value ? archive.value.split('/').pop() : undefined,
            password: password.value,
        });
        notice.value = restore.value
            ? 'Negozio ripristinato.'
            : 'Copia completata in deleted-backups/' + result.archive;
        logLine('ok', notice.value);
        if (restore.value) router.visit(window.location.pathname + window.location.search);
    } catch (e) {
        notice.value = e instanceof Error ? e.message : 'Operazione non riuscita.';
        logLine('error', 'backup: ' + notice.value);
    } finally {
        busy.value = false;
        password.value = '';
    }
}
</script>
<template>
    <Card title="Backup e ripristino manuale" icon="layers" class="min-w-0 text-sm">
        <form @submit.prevent="save">
            <fieldset :disabled="busy" class="grid min-w-0 gap-5">
                <fieldset class="grid min-w-0 grid-cols-2 gap-1 rounded-xl bg-zinc-100 p-1 sm:w-fit">
                    <legend class="sr-only">Operazione</legend>
                    <label v-for="mode in [false, true]" :key="String(mode)" class="relative cursor-pointer">
                        <input
                            type="radio"
                            name="operation"
                            class="peer sr-only"
                            v-model="restore"
                            :value="mode"
                            @change="
                                password = '';
                                notice = '';
                            "
                        />
                        <span
                            class="flex h-full items-center justify-center rounded-lg px-3 py-2 text-center font-medium text-zinc-600 peer-checked:bg-white peer-checked:text-mare-800 peer-checked:shadow-sm peer-focus-visible:ring-2 peer-focus-visible:ring-mare-600 sm:px-6"
                            >{{ mode ? 'Ripristino' : 'Backup completo' }}</span
                        >
                    </label>
                </fieldset>
                <div class="grid min-w-0 items-start gap-5 lg:grid-cols-[minmax(0,1.65fr)_minmax(0,1fr)]">
                    <div class="grid min-w-0 gap-4 sm:grid-cols-2">
                        <template v-if="restore">
                            <label class="grid min-w-0 gap-1.5 font-medium"
                                >Dominio originale<input
                                    v-model.trim="domain"
                                    required
                                    class="form-field font-normal"
                                    placeholder="negozio.esempio.it"
                            /></label>
                            <label class="grid min-w-0 gap-1.5 font-medium"
                                >Nome archivio completo in deleted-backups<input
                                    v-model.trim="archive"
                                    required
                                    class="form-field font-normal"
                            /></label>
                        </template>
                        <label v-else class="grid min-w-0 gap-1.5 font-medium"
                            >Negozio
                            <select
                                v-model="reference"
                                required
                                class="form-field min-w-0 font-normal"
                                :disabled="!available.length"
                            >
                                <option :value="undefined" disabled>
                                    {{ available.length ? 'Seleziona un negozio' : 'Nessun negozio disponibile' }}
                                </option>
                                <option v-for="s in available" :key="s.reference" :value="s.reference">
                                    {{ s.domain }}
                                </option>
                            </select>
                        </label>
                        <label class="grid min-w-0 gap-1.5 font-medium"
                            >Password amministratore centrale
                            <input
                                v-model="password"
                                type="password"
                                autocomplete="current-password"
                                required
                                class="form-field font-normal"
                            />
                        </label>
                    </div>
                    <aside class="flex min-w-0 items-start gap-3 rounded-lg bg-amber-50 p-4 text-amber-950">
                        <Icon name="warning" class="mt-0.5 shrink-0 text-amber-700" />
                        <div>
                            <strong class="font-semibold">{{
                                restore ? 'Il negozio tornerà online' : 'Breve interruzione del servizio'
                            }}</strong>
                            <p class="mt-1 text-xs leading-5">
                                {{
                                    restore
                                        ? 'Il dominio originale deve essere libero. Verifica ordini, pagamenti e operazioni in coda alla data della copia.'
                                        : 'Il negozio selezionato sarà offline durante la copia. Troverai il nome dell’archivio nello storico attività.'
                                }}
                            </p>
                        </div>
                    </aside>
                </div>
                <div class="flex flex-wrap items-center gap-3 border-t border-zinc-100 pt-4">
                    <Button type="submit" :disabled="!restore && !store">{{
                        busy ? 'Operazione in corso…' : restore ? 'Ripristina negozio' : 'Crea backup'
                    }}</Button>
                    <p v-if="notice" class="min-w-0 break-all" role="status">{{ notice }}</p>
                </div>
            </fieldset>
        </form>
    </Card>
</template>
