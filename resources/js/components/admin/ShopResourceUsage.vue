<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { jsonRequest } from '../../types/requests';
import type { ContractStore as Store, Contract } from '../../composables/shopProvisioning';
import type { Limit } from '../../types/subscription';
import Button from '../Button.vue';

const props = defineProps<{ store: Store; proposed?: Record<string, Limit> }>();
type Recovery = { id: number; target: Contract; step: string };
const emit = defineEmits<{ recovery: [value: Recovery | undefined] }>();
defineExpose({ refresh });
type Usage = {
    recovery?: Recovery;
    version: number;
    measured: string;
    products: number;
    admins: number;
    reserved: boolean;
    mediaBytes: number | null;
};
const data = ref<Usage>();
const loading = ref(false);
const labels = { products: 'Prodotti', admins: 'Amministratori', mediaMiB: 'Media privati (MiB)' };
const number = (n: number) => (n > 0 && n < 0.01 ? '< 0,01' : n.toLocaleString('it-IT', { maximumFractionDigits: 2 }));
const rows = computed(() => {
    const c = props.store.contract;
    return (Object.keys(labels) as (keyof typeof labels)[]).map((id) => {
        const used = !data.value
            ? null
            : id === 'mediaMiB'
              ? data.value.mediaBytes == null
                  ? null
                  : data.value.mediaBytes / 1048576
              : data.value[id];
        const original = c.subscription?.quote.limits[id] ?? {
            value: id === 'mediaMiB' && c.quotaMiB ? c.quotaMiB : null,
            blocking: id === 'mediaMiB',
            warningPercent: 90,
        };
        const proposed = props.proposed?.[id];
        const remaining = used != null && original.value != null ? original.value - used : null;
        const warning =
            used != null &&
            original.value != null &&
            original.warningPercent > 0 &&
            used * 100 >= original.value * original.warningPercent;
        const excess =
            used != null && proposed?.value != null && proposed.blocking ? Math.max(0, used - proposed.value) : 0;
        return { id, label: labels[id], used, original, remaining, warning, proposed, excess };
    });
});
async function refresh() {
    if (loading.value) return;
    loading.value = true;
    data.value = undefined;
    emit('recovery', undefined);
    try {
        const { domain, reference } = props.store;
        const result = await jsonRequest<Usage>(
            '/admin/shops/resources?' +
                new URLSearchParams({
                    domain,
                    reference,
                    node: props.store.nodeId,
                    generation: String(props.store.generation),
                }),
        );
        if (result.version === props.store.contract.version) data.value = result;
        emit('recovery', data.value?.recovery);
    } catch {
        data.value = undefined;
    } finally {
        loading.value = false;
    }
}
onMounted(refresh);
</script>
<template>
    <section
        class="col-span-full min-w-0 space-y-3 rounded-xl border border-zinc-200 p-3"
        aria-label="Consumi del negozio"
    >
        <div class="flex flex-wrap items-center justify-between gap-2">
            <strong>Consumi e limiti</strong
            ><Button size="sm" variant="secondary" :disabled="loading" @click="refresh">{{
                loading ? 'Calcolo…' : 'Aggiorna consumi'
            }}</Button>
        </div>
        <p v-if="data" class="text-xs text-zinc-600">
            Misurazione del {{ new Date(data.measured).toLocaleString('it-IT') }}
        </p>
        <p v-else-if="!loading" role="alert">Dati non disponibili. Verifica il negozio e aggiorna la scheda.</p>
        <div v-for="r in rows" :key="r.id" class="grid gap-1 border-t border-zinc-100 pt-2 sm:grid-cols-2">
            <div>
                <strong>{{ r.label }}</strong>
                <p v-if="r.used == null">Consumo non disponibile</p>
                <p v-else class="tabular-nums">
                    {{ number(r.used) }} / {{ r.original.value == null ? 'Illimitato' : number(r.original.value) }}
                    {{ r.original.value != null && !r.original.blocking ? '· Informativo' : '' }}
                </p>
                <p v-if="r.id === 'admins' && data?.reserved" class="text-xs">
                    Un posto riservato per l’invito iniziale.
                </p>
            </div>
            <div>
                <p
                    v-if="r.remaining != null"
                    :class="r.remaining <= 0 ? 'text-red-700' : r.warning ? 'text-amber-800' : 'text-zinc-700'"
                >
                    {{
                        r.remaining < 0
                            ? 'Eccedenza ' + number(-r.remaining)
                            : r.remaining === 0
                              ? 'Limite raggiunto'
                              : 'Residuo ' + number(r.remaining)
                    }}
                    <span v-if="r.warning && r.remaining > 0"> · Avviso {{ r.original.warningPercent }}%</span>
                </p>
                <p v-if="r.proposed">
                    Nuovo limite · {{ r.proposed.value == null ? 'Illimitato' : number(r.proposed.value) }}
                    {{ !r.proposed.blocking ? '(informativo)' : '' }}
                </p>
                <p v-if="r.excess > 0" class="text-red-700">Oltre il nuovo limite di {{ number(r.excess) }}</p>
            </div>
        </div>
    </section>
</template>
