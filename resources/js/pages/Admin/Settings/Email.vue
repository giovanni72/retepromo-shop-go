<script setup lang="ts">
import FilterForm from '../../../components/admin/FilterForm.vue';
import FilterActions from '../../../components/admin/FilterActions.vue';
import { useRegistry } from '../../../composables/storeLanguage';
const { codes, languageNames } = useRegistry();
const languages = codes.map((value) => ({ value, label: languageNames[value] }));
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminSettings.json';

import Alert from '../../../components/Alert.vue';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head, Link, router, useForm } from '@inertiajs/vue3';
import PageHeader from '../../../components/PageHeader.vue';
import { ref, watch } from 'vue';

import Button from '../../../components/Button.vue';
import DataTable from '../../../components/DataTable.vue';
import Card from '../../../components/Card.vue';
import FormTextarea from '../../../components/FormTextarea.vue';
import FormSelect from '../../../components/FormSelect.vue';
import Tabs from '../../../components/Tabs.vue';
import EmailTemplate, { type Design, type TemplateSettings } from '../../../components/admin/EmailTemplate.vue';
import SMTPTransport, { type SMTPSettings } from '../../../components/admin/SMTPTransport.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { useRegionalDate } from '../../../composables/regionalDate';
import type { Page } from '../../../types/catalog';

const tr = useInterfaceLanguage(messagesIT);
const customerNotices = [
    { field: 'order_receipt_enabled', label: tr('Order summary') },
    { field: 'payment_notice_enabled', label: tr('Payment received') },
    { field: 'shipment_notice_enabled', label: tr('Order shipped') },
    { field: 'delivery_notice_enabled', label: tr('Order delivered') },
    { field: 'tracking_notice_enabled', label: tr('Updated Tracking') },
    { field: 'order_cancel_notice_enabled', label: tr('Order cancelled') },
    { field: 'order_refund_notice_enabled', label: tr('Refund confirmed') },
] as const;
const staffNotices = [
    { field: 'order_staff_notice_enabled', label: tr('New order') },
    { field: 'cancel_staff_notice_enabled', label: tr('Order cancelled') },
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
    emailTemplate: TemplateSettings;
    defaultDesign: Design;
    testKey: string;
    csrfToken: string;
    log: Page<LogEntry>;
    attempts: Attempt[] | null;
    selected: number;
    order: number;
    view: string;
    templates: { kind: string; label: string }[];
    preview: { logo_width: string; kind: string; locale: string; subject: string; text: string; html: string };
}>();

const path = '/admin/settings/email';
const can = useAdminPermissions();
const regionalDate = useRegionalDate();
const tabs = [
    { id: 'settings', label: tr('Notifications') },
    { id: 'transport', label: tr('SMTP transport') },
    { id: 'template', label: tr('Graphical Template') },
    { id: 'preview', label: tr('Previews') },
    { id: 'log', label: tr('Register sends') },
];
const labels: Record<State | Outcome, string> = {
    accepted: tr('Accettata dal server', 'Accepted by the server'),
    obsolete: tr('Superata', 'Superseded'),
    sending: 'In invio',
    failed: tr('Invio non riuscito', 'Sending failed'),
    queued: tr('In coda', 'Queued'),
    unknown: tr('Esito sconosciuto', 'Unknown outcome'),
    paused: tr('Invio sospeso', 'Sending suspended'),
    permanent: tr('Rifiuto definitivo del server', 'Permanently rejected by the server'),
    transient: tr('Errore temporaneo', 'Temporary error'),
    timeout: tr('Tempo di attesa superato', 'Timed out'),
    invalid: tr('Messaggio non valido', 'Invalid message'),
};
const tab = ref(props.view || 'settings');
const kind = ref(props.preview.kind);
const language = ref(props.preview.locale);
const order = ref<number | null>(props.order || null);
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
    () => props.log,
    () => (order.value = props.order || null),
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
    if (window.confirm(tr('Sign in for another attempt to send this email?'))) {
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
    if (value === 'test') return tr('Testing SMTP');
    if (value === 'confirmation') return tr('Customer account activation');
    return props.templates.find(({ kind }) => kind === value)?.label ?? value;
}

const listProps = ['log', 'attempts', 'selected', 'order', 'view', 'csrfToken'];
</script>

<template>
    <Head :title="tr('Email', 'Email')" />
    <PageHeader
        :title="tr('Email', 'Email')"
        :description="tr('Notifications sent to customers and administrators, sending servers, previews and logs.')"
    />
    <Tabs :label="tr('Email the store')" :items="tabs" :model-value="tab" @update:model-value="navigate">
        <template #panel-settings>
            <Card :title="tr('Notifications for event')" icon="envelope">
                <form class="grid gap-5" @submit.prevent="save">
                    <fieldset :disabled="!can('email.write')" class="grid gap-6 lg:grid-cols-2">
                        <div class="grid content-start gap-3">
                            <h3 class="font-semibold text-zinc-900">{{ tr('Customers') }}</h3>
                            <label
                                v-for="notice in customerNotices"
                                :key="notice.field"
                                class="flex items-center gap-2 text-sm"
                            >
                                <FormCheckbox v-model="settings[notice.field]" />
                                {{ notice.label }}
                            </label>
                        </div>
                        <div class="grid content-start gap-3">
                            <h3 class="font-semibold text-zinc-900">{{ tr('Staff') }}</h3>
                            <label
                                v-for="notice in staffNotices"
                                :key="notice.field"
                                class="flex items-center gap-2 text-sm"
                            >
                                <FormCheckbox v-model="settings[notice.field]" />
                                {{ notice.label }}
                            </label>
                            <FormTextarea
                                id="mail-recipients"
                                :label="tr('Internal addresses')"
                                :hint="tr('An address per line.')"
                                :error="settings.errors.recipients"
                                v-model="settings.recipients"
                                rows="3"
                                maxlength="4000"
                            />
                        </div>
                        <FormSelect
                            id="mail-locale"
                            v-model="settings.locale"
                            :label="tr('Language of emails')"
                            :options="languages"
                            :error="settings.errors.locale"
                        />
                    </fieldset>
                    <Alert v-if="settings.errors.revision" tone="error">
                        {{ settings.errors.revision }}
                    </Alert>
                    <Button
                        v-if="can('email.write')"
                        type="submit"
                        class="justify-self-start"
                        :disabled="settings.processing"
                    >
                        {{ tr('Save Notifications') }}
                    </Button>
                </form>
            </Card>
        </template>
        <template #panel-transport>
            <SMTPTransport :settings="transport" :writable="can('email.write')" />
        </template>
        <template #panel-template>
            <EmailTemplate
                :settings="emailTemplate"
                :defaults="defaultDesign"
                :token="csrfToken"
                :templates="templates"
                :preview="preview"
                :active="tab === 'template'"
            />
        </template>
        <template #panel-preview>
            <Card :title="tr('Preview messages')" icon="envelope">
                <form
                    class="flex flex-wrap items-end gap-3"
                    @submit.prevent="navigate('preview', { template: kind, locale: language })"
                >
                    <FormSelect
                        id="mail-template"
                        v-model="kind"
                        :label="tr('Message')"
                        class="min-w-52"
                        :options="templates.map(({ kind, label }) => ({ value: kind, label }))"
                    />
                    <FormSelect id="preview-locale" v-model="language" :label="tr('Language')" :options="languages" />
                    <Button type="submit">{{ tr('Show preview') }}</Button>
                </form>
                <div class="mt-4 divide-y divide-zinc-200 overflow-hidden rounded-lg border border-zinc-200">
                    <div class="bg-sabbia-100 px-4 py-3">
                        <p class="text-xs font-medium text-zinc-600">{{ tr('Subject · Demonstration data') }}</p>
                        <p class="font-semibold text-zinc-900">{{ preview.subject }}</p>
                    </div>
                    <iframe
                        sandbox=""
                        :srcdoc="preview.html"
                        :title="tr('HTML Preview of the notification')"
                        class="h-[65vh] w-full bg-white"
                    />
                    <details class="px-4 py-3 text-sm">
                        <summary class="cursor-pointer font-semibold">{{ tr('Text version') }}</summary>
                        <p class="mt-2 whitespace-pre-wrap">{{ preview.text }}</p>
                    </details>
                </div>
            </Card>
            <Card v-if="can('email.write') && transport.enabled" :title="tr('Send this preview')" icon="envelope">
                <form class="flex flex-wrap items-end gap-3" @submit.prevent="sendTest">
                    <ModelInput
                        id="mail-test-recipient"
                        v-model="test.recipient"
                        type="email"
                        :label="tr('Recipient of the test')"
                        maxlength="254"
                        required
                        :error="test.errors.recipient"
                    />
                    <Button type="submit" :disabled="test.processing">{{ tr('E-mail confirmation') }}</Button>
                    <Alert
                        v-if="test.errors.key || test.errors.locale || test.errors.template"
                        class="basis-full"
                        tone="error"
                    >
                        {{ test.errors.key || test.errors.locale || test.errors.template }}
                    </Alert>
                </form>
            </Card>
        </template>
        <template #panel-log>
            <Card :title="tr('Register sends')" icon="envelope">
                <FilterForm
                    class="mb-4 flex flex-wrap items-end gap-3"
                    :action="path"
                    :only="listProps"
                    :reset-href="path + '?view=log'"
                    :results="log"
                    preserve-state
                    v-slot="actions"
                >
                    <input type="hidden" name="view" value="log" />
                    <ModelInput
                        id="notice-order-id"
                        name="order"
                        v-model="order"
                        :label="tr('Order number')"
                        type="number"
                        min="1"
                    />
                    <FilterActions v-bind="actions" />
                </FilterForm>
                <p v-if="!log.data.length" class="text-sm text-zinc-600">{{ tr('No sending for this search.') }}</p>
                <DataTable
                    v-else
                    :caption="tr('Registro invii', 'Sending log')"
                    row-key="id"
                    :rows="log.data"
                    :columns="[
                        { key: 'kind', label: tr('Messaggio', 'Message') },
                        { key: 'recipient', label: tr('Destinatario', 'Recipient') },
                        { key: 'state', label: tr('Esito', 'Outcome') },
                        { key: 'created_at', label: tr('Data', 'Date') },
                    ]"
                >
                    <template #cell-kind="{ row: item }">
                        <p class="font-medium">{{ templateName(item.kind) }}</p>
                        <Link
                            v-if="item.order_id && can('orders.read')"
                            :href="'/admin/orders/' + item.order_id"
                            class="text-mare-800 hover:underline"
                        >
                            {{ tr('Order #') }}{{ item.order_id }}
                        </Link>
                        <p v-else-if="item.order_id">{{ tr('Order #') }}{{ item.order_id }}</p>
                    </template>
                    <template #cell-recipient="{ row: item }">
                        <div class="break-all">
                            {{ item.recipient }} <span class="uppercase text-zinc-500">{{ item.locale }}</span>
                        </div>
                    </template>
                    <template #cell-state="{ row: item }">
                        <div :class="item.state === 'failed' ? 'text-red-700' : undefined">
                            {{ labels[item.state] }}
                            <p
                                v-if="
                                    item.last_outcome && item.last_outcome !== item.state && item.state !== 'obsolete'
                                "
                                class="text-xs text-zinc-600"
                            >
                                {{ labels[item.last_outcome] }}
                            </p>
                        </div>
                    </template>
                    <template #cell-created_at="{ row: item }">
                        {{ item.sent_at || item.created_at ? regionalDate(item.sent_at || item.created_at!) : '—' }}
                    </template>
                    <template #actions="{ row: item }">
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
                            class="block text-mare-800 hover:underline"
                        >
                            {{ tr('Tentatives (') }}{{ item.attempts }})
                        </Link>
                        <form
                            v-if="item.state === 'failed' && can('email.write')"
                            :action="`${path}/notifications/${item.id}/retry`"
                            method="post"
                            @submit.prevent="retryNotice(item.id)"
                        >
                            <input type="hidden" name="_token" :value="csrfToken" />
                            <Button size="sm" type="submit" :disabled="retry.processing">{{ tr('Retry') }}</Button>
                        </form>
                    </template>
                </DataTable>
                <Alert v-if="retry.errors.notification" class="mt-3" tone="error">
                    {{ retry.errors.notification }}
                </Alert>
                <CatalogPager :only="listProps" :page="log" :label="tr('Register pages send')" />
            </Card>
            <Card v-if="selected" :title="tr('Sending Tents')" icon="envelope">
                <p v-if="!attempts?.length" class="text-sm text-zinc-600">{{ tr('No details available.') }}</p>
                <ul v-else class="divide-y divide-zinc-100 text-sm">
                    <li v-for="attempt in attempts" :key="attempt.number" class="flex flex-wrap gap-x-3 py-2">
                        <span class="font-semibold">{{ tr('Attempt') }} {{ attempt.number }}</span>
                        <span>{{ labels[attempt.outcome] }}</span>
                        <span>{{ regionalDate(attempt.finished_at ?? attempt.started_at) }}</span>
                    </li>
                </ul>
            </Card>
        </template>
    </Tabs>
</template>
