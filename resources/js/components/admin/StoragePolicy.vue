<script setup lang="ts">
import { ref } from 'vue';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';
import { jsonRequest } from '../../types/requests';
import Alert from '../Alert.vue';
import Card from '../Card.vue';
import Button from '../Button.vue';

const tr = useInterfaceLanguage(messagesIT);
const fields = [
    ['registry', tr('Registro SaaS', 'SaaS registry'), 5, 1440, 'min'],
    ['database', 'Database', 5, 1440, 'min'],
    ['media', tr('File dei negozi', 'Store files'), 5, 1440, 'min'],
    ['centralMedia', tr('Media centrali', 'Central media'), 5, 1440, 'min'],
    ['startUTC', tr('Ora di avvio', 'Start hour'), 0, 23, 'UTC'],
    ['window', tr('Finestra completi', 'Full backup window'), 1, 24, 'h'],
    ['bandwidth', tr('Banda per nodo (0 libera)', 'Node bandwidth (0 unlimited)'), 0, 1048576, 'KiB/s'],
    ['hourly', tr('Copie orarie', 'Hourly copies'), 1, 720, ''],
    ['daily', tr('Copie giornaliere', 'Daily copies'), 1, 365, ''],
    ['weekly', tr('Copie settimanali', 'Weekly copies'), 1, 104, ''],
    ['monthly', tr('Copie mensili', 'Monthly copies'), 1, 120, ''],
] as const;
export type Policy = Record<(typeof fields)[number][0], number> & { rotate: boolean };
const props = defineProps<{ policy: Policy; invalid: boolean }>();
const draft = ref({ ...props.policy });
const password = ref('');
const notice = ref('');
const busy = ref(false);
const damaged = ref(props.invalid);
async function save() {
    if (busy.value) return;
    busy.value = true;
    notice.value = '';
    try {
        draft.value = await jsonRequest<Policy>('/admin/shops/backup-policy', 'put', {
            policy: draft.value,
            password: password.value,
        });
        damaged.value = false;
        notice.value = tr(
            'Strategia salvata. Invio ai nodi al prossimo controllo.',
            'Policy saved. Nodes will receive it at the next check.',
        );
    } catch (e) {
        notice.value = e instanceof Error ? e.message : tr('The operation failed.');
    } finally {
        password.value = '';
        busy.value = false;
    }
}
</script>
<template>
    <Card icon="layers" :title="tr('Strategia globale', 'Global policy') + ' · Storage Box'">
        <Alert v-if="damaged" tone="error" class="mb-3">
            {{
                tr(
                    'Strategia non valida. Sono mostrati i valori iniziali.',
                    'Invalid policy. Default values are shown.',
                )
            }}
        </Alert>
        <form @submit.prevent="save">
            <fieldset :disabled="busy" class="grid gap-4 text-sm">
                <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
                    <label v-for="[key, label, min, max, unit] in fields" :key="key" class="grid gap-1 font-medium">
                        <span>{{ label }} <small class="text-zinc-500">{{ unit }}</small></span>
                        <input
                            v-model.number="draft[key]"
                            type="number"
                            required
                            :min="min"
                            :max="max"
                            class="form-field tabular-nums"
                        />
                    </label>
                </div>
                <label class="flex items-start gap-2 rounded-lg bg-amber-50 p-3 text-amber-950">
                    <input type="checkbox" class="mt-1" v-model="draft.rotate" />
                    {{
                        tr(
                            'Elimina le copie scadute su tutti i nodi. Conserva almeno la più recente per gruppo.',
                            'Delete expired copies on all nodes. Keep at least the latest per group.',
                        )
                    }}
                </label>
                <div class="flex flex-wrap items-end gap-3">
                    <label class="grid gap-1"
                        >{{ tr('Password central administrator')
                        }}<input
                            type="password"
                            required
                            autocomplete="current-password"
                            class="form-field"
                            v-model="password"
                    /></label>
                    <Button type="submit">{{ tr('Salva strategia', 'Save policy') }}</Button>
                    <p role="status">{{ notice }}</p>
                </div>
            </fieldset>
        </form>
    </Card>
</template>
