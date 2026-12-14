<script setup lang="ts">
import { computed, ref } from 'vue';
import { Link } from '@inertiajs/vue3';
import Button from '../components/Button.vue';
import Badge from '../components/Badge.vue';
import Card from '../components/Card.vue';
import { states, type Report } from './types';
const props = defineProps<{ report: Report }>();
const query = ref('');
const shops = computed(() =>
    (props.report.Shops ?? []).filter((s) => s.Domain.includes(query.value.trim().toLowerCase())),
);
function requestID() {
    return crypto.randomUUID().replaceAll('-', '');
}
</script>
<template>
    <div class="flex flex-wrap items-center justify-between gap-3">
        <input
            v-model="query"
            type="search"
            class="form-field sm:max-w-sm"
            aria-label="Cerca negozio"
            placeholder="Cerca per dominio"
        />
        <Link href="/catalog" class="font-semibold text-mare-800 hover:underline">Apri catalogo centrale →</Link>
    </div>
    <details class="surface-frame p-5">
        <summary class="cursor-pointer font-semibold">Prepara o riprendi un negozio</summary>
        <form method="post" class="mt-4 flex flex-wrap items-center gap-4">
            <input type="hidden" name="request" :value="requestID()" /><input
                name="domain"
                required
                class="form-field sm:max-w-sm"
                placeholder="negozio.example.it"
                aria-label="Dominio negozio"
            /><label><input required type="checkbox" name="confirm" value="yes" /> Confermo il dominio</label
            ><Button icon="plus" name="operation" value="create" type="submit">Prepara negozio</Button>
        </form>
    </details>
    <p v-if="!shops.length">Nessun negozio trovato.</p>
    <Card v-for="s in shops" :key="s.Domain" :title="s.Domain">
        <template #actions
            ><Badge :variant="s.State === 'active' ? 'primary' : 'sabbia'" dot>{{ states[s.State] }}</Badge></template
        >
        <div class="flex flex-wrap gap-x-5 gap-y-2 text-zinc-600">
            <strong>{{ s.Plan || 'Piano da assegnare' }}</strong><span v-if="s.Until">Scadenza {{ s.Until }}</span
            ><span>Configuratore {{ s.Configurator ? 'attivo' : 'disattivato' }}</span>
            <span>Backup registrati {{ s.Backups }} {{ s.LastBackup }}</span><span>Rev. {{ s.Revision }}</span>
        </div>
        <p v-if="s.State !== 'active'" class="wrap-anywhere">
            Record TXT per _retepromo.{{ s.Domain }} <code>{{ s.Challenge }}</code>. Verifica HTTPS prima di attivare.
        </p>
        <div v-if="s.Resources" class="rounded-lg bg-zinc-50 p-3">
            {{ s.Resources }}
            <p v-for="supplier in s.Suppliers" :key="supplier">{{ supplier }}</p>
            <p v-if="!s.Suppliers?.length">Nessun catalogo collegato</p>
        </div>
        <form method="post" class="flex flex-wrap items-center gap-4">
            <input type="hidden" name="domain" :value="s.Domain" /><input
                type="hidden"
                name="revision"
                :value="s.Revision"
            /><input type="hidden" name="request" :value="requestID()" />
            <select class="form-field sm:max-w-xs" name="operation" aria-label="Operazione">
                <option value="inspect">Risorse e sincronizzazione</option>
                <template v-if="s.State === 'active'"
                    ><option value="invite">Genera invito proprietario</option>
                    <option value="reconcile">Sincronizza una pagina</option></template
                >
                <option v-else value="activate">Verifica dominio e attiva</option>
                <template v-if="s.State !== 'preparing'"
                    ><option value="suspend">Sospendi</option>
                    <option value="maintenance">Metti in manutenzione</option></template
                >
                <template v-if="s.State === 'maintenance'"
                    ><option value="backup">Crea backup</option>
                    <option value="migrate">Aggiorna schema</option></template
                >
            </select>
            <label><input required type="checkbox" name="confirm" value="yes" /> Confermo per {{ s.Domain }}</label>
            <Button type="submit">Esegui</Button>
        </form>
        <p v-if="s.Managed">Abbonamento gestito dall’area negozi.</p>
        <details v-else class="border-t border-zinc-100 pt-3">
            <summary class="cursor-pointer font-medium text-mare-800">Abbonamento manuale e moduli</summary>
            <p class="my-3 text-xs">
                Scadenza informativa. Per modificare i moduli usa la preparazione o la manutenzione.
            </p>
            <form method="post" class="flex flex-wrap items-end gap-3">
                <input type="hidden" name="request" :value="requestID()" /><input
                    type="hidden"
                    name="domain"
                    :value="s.Domain"
                /><input type="hidden" name="revision" :value="s.Revision" /><input
                    type="hidden"
                    name="plan_revision"
                    :value="s.PlanRevision"
                />
                <label>Piano<input class="form-field" name="plan" required maxlength="60" :value="s.Plan" /></label>
                <label>Pagato fino al<input class="form-field" type="date" name="until" :value="s.Until" /></label>
                <label
                    ><input type="checkbox" name="configurator" value="yes" :checked="s.Configurator" />
                    Configuratore</label
                >
                <label><input required type="checkbox" name="confirm" value="yes" /> Confermo per {{ s.Domain }}</label>
                <Button type="submit" name="operation" value="plan">Salva</Button>
            </form>
        </details>
    </Card>
    <Card title="Ultime operazioni · UTC"
        ><p v-for="(log, index) in report.Actions" :key="index" class="text-xs">{{ log }}</p></Card
    >
</template>
