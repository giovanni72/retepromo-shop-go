<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import {
    applyEstimate,
    colorEndpoint,
    isHex,
    useRemoColors,
    type Proposal,
    type Scope,
} from '../../composables/remoColors';
import { jsonRequest } from '../../types/requests';
import Alert from '../Alert.vue';
import Button from '../Button.vue';

const props = defineProps<{ brand: number; search: string; scope: Scope; palette: string }>();
const emit = defineEmits<{
    back: [];
    busy: [value: boolean];
    applied: [ids: number[]];
    review: [rows: Proposal[]];
    close: [];
}>();
const tr = useInterfaceLanguage({});
const controller = new AbortController();
const { signal } = controller;
const { snapshot, preview, analyze, aiFailure } = useRemoColors(props.brand, props.search, signal);
const phase = ref<'preparing' | 'ready' | 'running' | 'paused' | 'done'>('preparing');
const pausing = ref(false);
const error = ref('');
const ids = ref<number[]>([]);
const completed = ref(0);
const analyzing = ref(0);
const saved = ref(0);
const uncertain = ref<Proposal[]>([]);
const skipped = computed(() => completed.value - saved.value - uncertain.value.length);
const total = computed(() => ids.value.length);

onMounted(async () => {
    try {
        ids.value = await snapshot(props.scope);
    } catch (e) {
        error.value = (e as Error).message;
    } finally {
        phase.value = 'ready';
    }
});
onBeforeUnmount(() => controller.abort());

type Choice = { id: number; hex_codes: string[]; proof?: string };
async function processGroup(group: number[]) {
    const batch = await preview(props.scope, { ids: group });
    const choices: Choice[] = [];
    const candidates = batch.rows.filter((row) => row.source !== 'palette' && row.source !== 'pattern');
    if (candidates.length !== batch.ai_count) throw new Error();
    for (const row of batch.rows) {
        if (row.source === 'palette' && !row.review_only && row.hex_codes.length && row.hex_codes.every(isHex))
            choices.push({ id: row.id, hex_codes: row.hex_codes });
    }
    let offset = 0;
    while (offset < candidates.length) {
        const result = await analyze(batch.token, offset).catch(async (e: Error) => {
            if (![429, 502, 503, 504].includes(Number(e.cause))) throw e;
            await new Promise((resolve) => setTimeout(resolve, e.cause === 429 ? 60000 : 1500));
            signal.throwIfAborted();
            return analyze(batch.token, offset);
        });
        for (const estimate of result.rows) {
            const row = candidates[offset++];
            if (!row || estimate.id !== row.id) throw new Error();
            const eligible = !row.review_only && row.source !== 'photo';
            applyEstimate(row, estimate);
            if (eligible && row.source === 'ai' && estimate.proof)
                choices.push({ id: row.id, hex_codes: row.hex_codes, proof: estimate.proof });
        }
        analyzing.value = offset;
    }
    signal.throwIfAborted();
    if (choices.length) {
        const result = await jsonRequest<{ count: number }>(
            colorEndpoint,
            'put',
            { token: batch.token, confirm: true, automatic: true, selected: choices },
            signal,
        );
        if (result.count !== choices.length) throw new Error();
    }
    const applied = new Set(choices.map((c) => c.id));
    uncertain.value.push(...batch.rows.filter((row) => !applied.has(row.id)));
    saved.value += applied.size;
    completed.value += group.length;
    return [...applied];
}

async function run() {
    if (!['ready', 'paused'].includes(phase.value) || !total.value) return;
    phase.value = 'running';
    emit('busy', true);
    pausing.value = false;
    error.value = '';
    const changed: number[] = [];
    try {
        while (completed.value < total.value && !pausing.value && !signal.aborted) {
            const group = ids.value.slice(completed.value, completed.value + 50);
            analyzing.value = 0;
            changed.push(...(await processGroup(group)));
        }
        phase.value = completed.value === total.value ? 'done' : 'paused';
    } catch (e) {
        const { cause, message } = e as Error;
        error.value =
            cause === 412 || cause === 426
                ? aiFailure(cause)
                : tr(
                      'Elaborazione sospesa. I colori già salvati restano attivi. Riprendi per ricontrollare il lotto corrente.',
                      'Processing paused. Saved colours remain active. Resume to check the current batch again.',
                  ) +
                  ' ' +
                  message;
        phase.value = 'paused';
    } finally {
        analyzing.value = 0;
        emit('busy', false);
        if (changed.length) emit('applied', changed);
    }
}
</script>

<template>
    <div class="space-y-4 overflow-y-auto p-4 sm:p-6">
        <p v-if="phase === 'preparing'" role="status">
            {{ tr('Cerco i colori senza campione…', 'Looking for colours without a swatch…') }}
        </p>
        <template v-else-if="phase === 'ready'">
            <template v-if="total">
                <h3 class="font-semibold">
                    {{
                        tr('Elabora :n colori in «:palette»', 'Process :n colours in “:palette”', { n: total, palette })
                    }}
                </h3>
                <p>
                    {{
                        tr(
                            'Remo attiverà in vetrina solo gli HEX affidabili della palette e dell’AI locale. I casi incerti resteranno da verificare. Nessuna immagine verrà associata.',
                            'Remo will publish only reliable hex codes from the palette and local AI. Uncertain colours will stay pending for review. No images will be attached.',
                        )
                    }}
                </p>
                <p class="text-zinc-600">
                    {{
                        tr(
                            'Lascia aperta questa scheda. Puoi mettere in pausa dopo il lotto in corso.',
                            'Keep this tab open. You can pause after the current batch.',
                        )
                    }}
                </p>
            </template>
            <p v-else-if="!error">
                {{
                    tr('Nessun colore da completare con questi filtri.', 'No colours need a swatch for these filters.')
                }}
            </p>
        </template>
        <template v-else>
            <div class="space-y-2" role="status">
                <h3 class="font-semibold">
                    {{
                        phase === 'done'
                            ? tr('Elaborazione completata', 'Processing complete')
                            : phase === 'paused'
                              ? tr('In pausa', 'Paused')
                              : tr('Elaborazione automatica', 'Automatic processing')
                    }}
                </h3>
                <p>
                    {{
                        tr('Colori elaborati · :n di :total', 'Colours processed · :n of :total', {
                            n: completed + analyzing,
                            total,
                        })
                    }}
                </p>
                <progress
                    class="block h-2 w-full accent-mare-700"
                    :value="completed + analyzing"
                    :max="total"
                    :aria-label="tr('Elaborazione automatica', 'Automatic processing')"
                ></progress>
            </div>
            <div class="grid grid-cols-2 gap-3">
                <p class="rounded-xl bg-mare-50 p-3 text-mare-900">
                    {{ tr('HEX salvati', 'Hex codes saved') }}<strong class="block text-2xl">{{ saved }}</strong>
                </p>
                <p class="rounded-xl bg-amber-50 p-3 text-amber-900">
                    {{ tr('Da verificare', 'To review') }}<strong class="block text-2xl">{{ uncertain.length }}</strong>
                </p>
            </div>
            <p v-if="skipped">
                {{
                    tr('Già aggiornati o fuori dai filtri · :n', 'Already updated or outside filters · :n', {
                        n: skipped,
                    })
                }}
            </p>
            <p v-if="phase === 'running'" class="text-zinc-600">
                {{
                    tr(
                        'Lascia aperta questa scheda. Puoi mettere in pausa dopo il lotto in corso.',
                        'Keep this tab open. You can pause after the current batch.',
                    )
                }}
            </p>
        </template>
        <Alert v-if="error" tone="error">{{ error }}</Alert>
        <div class="flex flex-wrap justify-end gap-2">
            <template v-if="phase === 'ready'">
                <Button variant="secondary" @click="emit('back')">{{ tr('Indietro', 'Back') }}</Button>
                <Button v-if="total" @click="run">{{
                    tr('Avvia e salva gli HEX affidabili', 'Start and save reliable hex codes')
                }}</Button>
            </template>
            <Button v-else-if="phase === 'running'" variant="secondary" :disabled="pausing" @click="pausing = true">{{
                pausing ? tr('Pausa a fine lotto…', 'Pausing after batch…') : tr('Pausa', 'Pause')
            }}</Button>
            <Button v-else-if="phase === 'paused'" @click="run">{{ tr('Riprendi', 'Resume') }}</Button>
            <template v-else-if="phase === 'done'">
                <Button variant="secondary" @click="emit('close')">{{ tr('Chiudi', 'Close') }}</Button>
                <Button v-if="uncertain.length" @click="emit('review', uncertain)">{{
                    tr('Verifica incerti', 'Review uncertain colours')
                }}</Button>
            </template>
        </div>
    </div>
</template>
