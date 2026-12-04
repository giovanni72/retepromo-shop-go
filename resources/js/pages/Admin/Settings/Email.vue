<script setup lang="ts">
import { Head, Link, router, setLayoutProps, useForm } from '@inertiajs/vue3';
import { ref, watch } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormField from '../../../components/FormField.vue';
import FormSelect from '../../../components/FormSelect.vue';
import Tabs from '../../../components/Tabs.vue';
import SMTPTransport, { type SMTPSettings } from '../../../components/admin/SMTPTransport.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { useRegionalDate } from '../../../composables/regionalDate';
import type { Page } from '../../../types/catalog';

const customerNotices = [
    { field: 'order_receipt_enabled', label: 'Riepilogo ordine' },
    { field: 'payment_notice_enabled', label: 'Pagamento ricevuto' },
    { field: 'shipment_notice_enabled', label: 'Ordine spedito' },
    { field: 'delivery_notice_enabled', label: 'Ordine consegnato' },
    { field: 'tracking_notice_enabled', label: 'Tracciamento aggiornato' },
    { field: 'order_cancel_notice_enabled', label: 'Ordine annullato' },
    { field: 'order_refund_notice_enabled', label: 'Rimborso confermato' },
] as const;
const staffNotices = [
    { field: 'order_staff_notice_enabled', label: 'Nuovo ordine' },
    { field: 'cancel_staff_notice_enabled', label: 'Ordine annullato' },
] as const;
type NoticeSetting = (typeof customerNotices | typeof staffNotices)[number]['field'];
type Settings = Record<NoticeSetting, boolean> & { revision: number; locale: string; recipients: string[] };
type State = 'accepted' | 'obsolete' | 'sending' | 'failed' | 'queued';
type Outcome = Exclude<State, 'queued'> | 'unknown' | 'paused' | 'permanent' | 'transient' | 'timeout' | 'invalid';
type LogEntry = {
    id: number;
    order_id: number | null;
    kind: string;
    recipient: string;
    state: State;
    last_outcome: Outcome | null;
    locale: string;
    attempts: number;
    created_at: string | null;
    sent_at: string | null;
};
type Attempt = { number: number; started_at: string; finished_at: string | null; outcome: Outcome };
const props = defineProps<{
    settings: Settings;
    transport: SMTPSettings;
    testKey: string;
    csrfToken: string;
    log: Page<LogEntry>;
    attempts: Attempt[] | null;
    selected: number;
    order: number;
    view: string;
    templates: { kind: string; label: string }[];
    preview: { kind: string; locale: string; subject: string; text: string; html: string };
}>();

setLayoutProps({ title: 'Email' });
const path = '/admin/settings/email';
const can = useAdminPermissions();
const regionalDate = useRegionalDate();
const tabs = [
    { id: 'settings', label: 'Notifiche' },
    { id: 'transport', label: 'Trasporto SMTP' },
    { id: 'preview', label: 'Anteprime' },
    { id: 'log', label: 'Registro invii' },
];
const languages = [
    { value: 'it', label: 'Italiano' },
    { value: 'en', label: 'Inglese' },
];
const labels: Record<State | Outcome, string> = {
    accepted: 'Accettata dal server',
    obsolete: 'Superata',
    sending: 'In invio',
    failed: 'Invio non riuscito',
    queued: 'In coda',
    unknown: 'Esito sconosciuto',
    paused: 'Invio sospeso',
    permanent: 'Rifiuto definitivo del server',
    transient: 'Errore temporaneo',
    timeout: 'Tempo di attesa superato',
    invalid: 'Messaggio non valido',
};
const tab = ref(props.view || 'settings');
const kind = ref(props.preview.kind);
const language = ref(props.preview.locale);
const order = ref(props.order || undefined);
watch(
    () => props.view,
    (view) => (tab.value = view || 'settings'),
);
watch(
    () => props.preview,
    (preview) => {
        kind.value = preview.kind;
        language.value = preview.locale;
    },
);
watch(
    () => props.order,
    (value) => (order.value = value || undefined),
);

function formValues(settings: Settings) {
    return { ...settings, recipients: settings.recipients.join('\n') };
}
const settings = useForm(formValues(props.settings));
const retry = useForm<{ notification?: number }>({});
const test = useForm({ key: props.testKey, recipient: '', template: kind.value, locale: language.value });

function navigate(view = 'settings', query: Record<string, string | number> = {}) {
    tab.value = view;
    router.get(path, { ...query, view }, { preserveState: true, preserveScroll: true });
}
function save() {
    settings.put(path, {
        preserveScroll: true,
        onSuccess: (page) => settings.defaults(formValues(page.props.settings as Settings)).reset(),
    });
}
function retryNotice(id: number) {
    if (window.confirm('Accodare un altro tentativo di invio per questa email?')) {
        retry.post(`${path}/notifications/${id}/retry`, { preserveScroll: true });
    }
}
function sendTest() {
    test.key = props.testKey;
    test.template = props.preview.kind;
    test.locale = props.preview.locale;
    test.post(path + '/test', { preserveScroll: true, onSuccess: () => test.reset('recipient') });
}
function templateName(value: string) {
    if (value === 'test') return 'Prova SMTP';
    if (value === 'confirmation') return 'Attivazione account cliente';
    return props.templates.find(({ kind }) => kind === value)?.label ?? value;
}
</script>

<template>
    <Head title="Email" />
    <Tabs label="Email del negozio" :items="tabs" :model-value="tab" @update:model-value="navigate">
        <template #panel-settings>
            <Card title="Notifiche per evento">
                <form class="grid gap-5" @submit.prevent="save">
                    <fieldset :disabled="!can('email.write')" class="grid gap-6 lg:grid-cols-2">
                        <div class="grid content-start gap-3">
                            <h3 class="font-semibold text-zinc-900">Clienti</h3>
                            <label
                                v-for="notice in customerNotices"
                                :key="notice.field"
                                class="flex items-center gap-2 text-sm"
                            >
                                <input
                                    v-model="settings[notice.field]"
                                    type="checkbox"
                                    class="size-4 accent-brand-800"
                                />
                                {{ notice.label }}
                            </label>
                        </div>
                        <div class="grid content-start gap-3">
                            <h3 class="font-semibold text-zinc-900">Personale</h3>
                            <label
                                v-for="notice in staffNotices"
                                :key="notice.field"
                                class="flex items-center gap-2 text-sm"
                            >
                                <input
                                    v-model="settings[notice.field]"
                                    type="checkbox"
                                    class="size-4 accent-brand-800"
                                />
                                {{ notice.label }}
                            </label>
                            <FormField
                                id="mail-recipients"
                                label="Destinatari interni"
                                hint="Un indirizzo per riga."
                                :error="settings.errors.recipients"
                                v-slot="{ describedBy }"
                            >
                                <textarea
                                    id="mail-recipients"
                                    v-model="settings.recipients"
                                    rows="3"
                                    maxlength="4000"
                                    class="form-field"
                                    :aria-describedby="describedBy"
                                    :aria-invalid="!!settings.errors.recipients"
                                />
                            </FormField>
                        </div>
                        <FormSelect
                            id="mail-locale"
                            v-model="settings.locale"
                            label="Lingua delle email"
                            :options="languages"
                            :error="settings.errors.locale"
                        />
                    </fieldset>
                    <p v-if="settings.errors.revision" role="alert" class="text-sm text-red-700">
                        {{ settings.errors.revision }}
                    </p>
                    <Button
                        v-if="can('email.write')"
                        type="submit"
                        class="justify-self-start"
                        :disabled="settings.processing"
                    >
                        Salva notifiche
                    </Button>
                </form>
            </Card>
        </template>
        <template #panel-transport>
            <SMTPTransport :settings="transport" :writable="can('email.write')" />
        </template>
        <template #panel-preview>
            <Card title="Anteprima dei messaggi">
                <form
                    class="flex flex-wrap items-end gap-3"
                    @submit.prevent="navigate('preview', { template: kind, locale: language })"
                >
                    <FormSelect
                        id="mail-template"
                        v-model="kind"
                        label="Messaggio"
                        class="min-w-52"
                        :options="templates.map(({ kind, label }) => ({ value: kind, label }))"
                    />
                    <FormSelect id="preview-locale" v-model="language" label="Lingua" :options="languages" />
                    <Button type="submit">Mostra anteprima</Button>
                </form>
                <div class="mt-4 divide-y divide-zinc-200 overflow-hidden rounded-lg border border-zinc-200">
                    <div class="bg-sabbia-100 px-4 py-3">
                        <p class="text-xs font-medium text-zinc-600">Oggetto · Dati dimostrativi</p>
                        <p class="font-semibold text-zinc-900">{{ preview.subject }}</p>
                    </div>
                    <iframe
                        sandbox=""
                        :srcdoc="preview.html"
                        title="Anteprima HTML della notifica"
                        class="h-72 w-full bg-white"
                    />
                    <details class="px-4 py-3 text-sm">
                        <summary class="cursor-pointer font-semibold">Versione testo</summary>
                        <p class="mt-2 whitespace-pre-wrap">{{ preview.text }}</p>
                    </details>
                </div>
            </Card>
            <Card v-if="can('email.write') && transport.enabled" title="Invia questa anteprima">
                <form class="flex flex-wrap items-end gap-3" @submit.prevent="sendTest">
                    <ModelInput
                        id="mail-test-recipient"
                        v-model="test.recipient"
                        type="email"
                        label="Destinatario della prova"
                        maxlength="254"
                        required
                        :error="test.errors.recipient"
                    />
                    <Button type="submit" :disabled="test.processing">Accoda email di prova</Button>
                    <p
                        v-if="test.errors.key || test.errors.locale || test.errors.template"
                        role="alert"
                        class="basis-full text-sm text-red-700"
                    >
                        {{ test.errors.key || test.errors.locale || test.errors.template }}
                    </p>
                </form>
            </Card>
        </template>
        <template #panel-log>
            <Card title="Registro invii">
                <form
                    class="mb-4 flex flex-wrap items-end gap-3"
                    @submit.prevent="navigate('log', order ? { order } : {})"
                >
                    <FormField id="notice-order-id" label="Numero ordine">
                        <input id="notice-order-id" v-model.number="order" type="number" min="1" class="form-field" />
                    </FormField>
                    <Button type="submit">Filtra</Button>
                </form>
                <p v-if="!log.data.length" class="text-sm text-zinc-600">Nessun invio per questa ricerca.</p>
                <div v-else class="overflow-x-auto">
                    <table class="w-full min-w-[42rem] text-left text-sm">
                        <thead class="border-b border-zinc-200 text-zinc-600">
                            <tr>
                                <th scope="col" class="p-2">Messaggio</th>
                                <th scope="col" class="p-2">Destinatario</th>
                                <th scope="col" class="p-2">Esito</th>
                                <th scope="col" class="p-2">Data</th>
                                <th scope="col" class="p-2">Azioni</th>
                            </tr>
                        </thead>
                        <tbody class="divide-y divide-zinc-100">
                            <tr v-for="item in log.data" :key="item.id">
                                <td class="p-2">
                                    <p class="font-medium">{{ templateName(item.kind) }}</p>
                                    <Link
                                        v-if="item.order_id && can('orders.read')"
                                        :href="'/admin/orders/' + item.order_id"
                                        class="text-brand-800 hover:underline"
                                    >
                                        Ordine #{{ item.order_id }}
                                    </Link>
                                    <p v-else-if="item.order_id">Ordine #{{ item.order_id }}</p>
                                </td>
                                <td class="p-2 break-all">
                                    {{ item.recipient }} <span class="uppercase text-zinc-500">{{ item.locale }}</span>
                                </td>
                                <td class="p-2" :class="item.state === 'failed' ? 'text-red-700' : undefined">
                                    {{ labels[item.state] }}
                                    <p
                                        v-if="
                                            item.last_outcome &&
                                            item.last_outcome !== item.state &&
                                            item.state !== 'obsolete'
                                        "
                                        class="text-xs text-zinc-600"
                                    >
                                        {{ labels[item.last_outcome] }}
                                    </p>
                                </td>
                                <td class="p-2">
                                    {{
                                        item.sent_at || item.created_at
                                            ? regionalDate(item.sent_at || item.created_at!)
                                            : '—'
                                    }}
                                </td>
                                <td class="space-y-1 p-2">
                                    <Link
                                        v-if="item.attempts"
                                        :href="path"
                                        :data="{
                                            view: 'log',
                                            notification: item.id,
                                            ...(props.order ? { order: props.order } : {}),
                                            page: log.current_page,
                                        }"
                                        preserve-scroll
                                        class="block text-brand-800 hover:underline"
                                    >
                                        Tentativi ({{ item.attempts }})
                                    </Link>
                                    <form
                                        v-if="item.state === 'failed' && can('email.write')"
                                        :action="`${path}/notifications/${item.id}/retry`"
                                        method="post"
                                        @submit.prevent="retryNotice(item.id)"
                                    >
                                        <input type="hidden" name="_token" :value="csrfToken" />
                                        <Button size="sm" type="submit" :disabled="retry.processing">Riprova</Button>
                                    </form>
                                </td>
                            </tr>
                        </tbody>
                    </table>
                </div>
                <p v-if="retry.errors.notification" role="alert" class="mt-3 text-sm text-red-700">
                    {{ retry.errors.notification }}
                </p>
                <CatalogPager :page="log" label="Pagine del registro invii" />
            </Card>
            <Card v-if="selected" title="Tentativi di invio">
                <p v-if="!attempts?.length" class="text-sm text-zinc-600">Nessun dettaglio disponibile.</p>
                <ul v-else class="divide-y divide-zinc-100 text-sm">
                    <li v-for="attempt in attempts" :key="attempt.number" class="flex flex-wrap gap-x-3 py-2">
                        <span class="font-semibold">Tentativo {{ attempt.number }}</span>
                        <span>{{ labels[attempt.outcome] }}</span>
                        <span>{{ regionalDate(attempt.finished_at ?? attempt.started_at) }}</span>
                    </li>
                </ul>
            </Card>
        </template>
    </Tabs>
</template>
