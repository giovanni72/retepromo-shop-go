<script setup lang="ts">
import { ref } from 'vue';
import { jsonRequest } from '../../types/requests';
import type { Store } from '../../composables/shopProvisioning';
import Button from '../Button.vue';
import Card from '../Card.vue';
import { router } from '@inertiajs/vue3';
defineProps<{ stores: Store[] }>();
const store = ref<Store>();
const domain = ref('');
const archive = ref('');
const password = ref('');
const restore = ref(false);
const busy = ref(false);
const notice = ref('');
async function save() {
    if (busy.value) return;
    busy.value = true;
    notice.value = '';
    try {
        const result = await jsonRequest<{ archive: string }>('/admin/shops/backups', 'post', {
            restore: restore.value,
            domain: restore.value ? domain.value : store.value?.domain,
            reference: store.value?.reference,
            archive: archive.value.split('/').pop(),
            password: password.value,
        });
        notice.value = restore.value
            ? 'Negozio ripristinato.'
            : 'Copia completata in deleted-backups/' + result.archive;
        if (restore.value) router.visit(window.location.pathname + window.location.search);
    } catch (e) {
        notice.value = e instanceof Error ? e.message : 'Operazione non riuscita.';
    } finally {
        busy.value = false;
        password.value = '';
    }
}
</script>
<template>
    <Card
        title="Backup e ripristino manuale"
        description="Copia completa di un negozio o ripristino da un archivio eliminato."
        icon="layers"
        class="text-sm"
    >
        <form @submit.prevent="save">
            <fieldset :disabled="busy" class="grid max-w-xl gap-3">
                <label
                    >Operazione<select
                        v-model="restore"
                        class="form-field"
                        @change="
                            password = '';
                            notice = '';
                        "
                    >
                        <option :value="false">Backup completo</option>
                        <option :value="true">Ripristino</option>
                    </select></label
                >
                <template v-if="restore">
                    <p>
                        Il dominio originale deve essere libero. Verifica prima ordini, pagamenti e operazioni in coda
                        alla data della copia. Il negozio tornerà online.
                    </p>
                    <label>Dominio originale<input v-model.trim="domain" required class="form-field" /></label>
                    <label
                        >Nome archivio completo in deleted-backups<input
                            v-model.trim="archive"
                            required
                            class="form-field"
                    /></label>
                </template>
                <template v-else>
                    <p>
                        Durante il backup il negozio sarà temporaneamente offline. Lo storico conserva il nome della
                        copia.
                    </p>
                    <label
                        >Negozio<select v-model="store" required class="form-field">
                            <option
                                v-for="s in stores.filter((s) => !s.removal && s.status !== 'unavailable')"
                                :key="s.reference"
                                :value="s"
                            >
                                {{ s.domain }}
                            </option>
                        </select></label
                    >
                </template>
                <label
                    >Password amministratore centrale<input
                        v-model="password"
                        type="password"
                        autocomplete="current-password"
                        required
                        class="form-field"
                /></label>
                <Button type="submit" class="justify-self-start" :disabled="!restore && !store">{{
                    busy ? 'Operazione in corso…' : restore ? 'Ripristina negozio' : 'Crea backup'
                }}</Button>
            </fieldset>
        </form>
        <p v-if="notice" class="break-all" role="status">{{ notice }}</p>
    </Card>
</template>
