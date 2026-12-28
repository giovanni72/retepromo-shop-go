<script setup lang="ts">
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import PayPalSettings from './PayPalSettings.vue';
import Alert from '../Alert.vue';
import { computed, ref, watch } from 'vue';
import Button from '../Button.vue';
import { logLine } from '../../composables/shopConsole';
import { jsonRequest } from '../../types/requests';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
type State = {
    modules: string[];
    revision: number;
    stripeConfigured: boolean;
    paypalConfigured?: boolean;
    paypalUnavailable?: boolean;
    paypalPackageBlocked?: boolean;
    stripeUnavailable?: boolean;
    stripePackageBlocked?: boolean;
};
type Change = {
    id: number;
    at: string;
    actor: number;
    added: string[];
    removed: string[];
    credentialsChanged: boolean;
};
const props = defineProps<{
    action: 'modules' | 'deletions';
    store: State & { url: string; domain: string; reference: string; removal?: string; status: string };
    available: string[];
    labels: Record<string, string>;
}>();
const emit = defineEmits<{ assigned: [State]; removed: [string]; close: [] }>();
const options = computed(() => [...new Set([...Object.keys(props.labels), ...props.store.modules])]);
const selected = ref([...props.store.modules]);
const add = computed(() => selected.value.filter((id) => !props.store.modules.includes(id)));
const remove = computed(() => props.store.modules.filter((id) => !selected.value.includes(id)));
function moduleStatus(id: string) {
    if (remove.value.includes(id)) return tr('To disable');
    if (add.value.includes(id)) return tr('To activate');
    const assigned = props.store.modules.includes(id);
    if (!props.available.includes(id)) return assigned ? tr('Assigned · not available') : tr('Unavailable');
    if (!assigned) return tr('Inattivo', 'Inactive');
    if (
        (id === 'stripe' && !props.store.stripeConfigured) ||
        (id === 'payment-paypal' && !props.store.paypalConfigured)
    )
        return tr('To set up');
    if (props.store.status === 'unavailable') return tr('Assegnato', 'Assigned');
    if (id === 'payment-paypal' && (props.store.paypalUnavailable || props.store.paypalPackageBlocked))
        return tr('Not operating');
    if (id === 'stripe' && props.store.stripeUnavailable) return tr('Not operating');
    return tr('Attivo', 'Active');
}
const names = (ids: string[]) => ids.map((id) => props.labels[id] ?? id).join(', ');
const assist = ref(false);
const rotate = ref(false);
const paypalSettings = ref<InstanceType<typeof PayPalSettings>>();
const paypalReady = computed(() => paypalSettings.value?.ready ?? true);
const needsPaypal = computed(() => !!paypalSettings.value?.credentials);
async function verifyPaypal() {
    if (busy.value || !paypalReady.value || !password.value) return;
    busy.value = true;
    error.value = '';
    const { domain, reference, revision } = props.store;
    try {
        await jsonRequest('/admin/shops/modules', 'post', {
            domain,
            reference,
            revision,
            password: password.value,
            verifyPaypal: true,
            paypal: paypalSettings.value?.credentials,
        });
        paypalSettings.value?.verified();
    } catch (e) {
        error.value = e instanceof Error ? e.message : tr('Unsuccessful verification.');
    } finally {
        busy.value = false;
    }
}
const needsKeys = computed(
    () =>
        assist.value &&
        props.store.status === 'assisted' &&
        selected.value.includes('stripe') &&
        (!props.store.stripeConfigured || rotate.value),
);
const emptyKeys = () => ({ account: '', secret: '', webhook: '', publishable: '' });
const keys = ref(emptyKeys());
watch(needsKeys, (needed) => {
    if (!needed) keys.value = emptyKeys();
});
const keysReady = computed(
    () =>
        !needsKeys.value ||
        (!(keys.value.secret.startsWith('sk_live_') && !props.store.url.startsWith('https://')) &&
            /^acct_[A-Za-z0-9]+$/.test(keys.value.account) &&
            /^(sk_(test|live)|rkcs_test)_[^\s]+$/.test(keys.value.secret) &&
            /^whsec_[^\s]+$/.test(keys.value.webhook)),
);
const history = ref<Change[]>([]);
const more = ref(false);
const showHistory = ref(false);
async function loadHistory(before = 0) {
    busy.value = true;
    error.value = '';
    try {
        const query = new URLSearchParams({
            domain: props.store.domain,
            reference: props.store.reference,
            before: String(before),
        });
        const rows = await jsonRequest<Change[]>('/admin/shops/modules?' + query.toString());
        history.value = before ? [...history.value, ...rows] : rows;
        more.value = rows.length === 20;
        showHistory.value = true;
    } catch (e) {
        error.value = e instanceof Error ? e.message : tr('Historic not available.');
    } finally {
        busy.value = false;
    }
}
const backup = ref('full');
const confirmation = ref('');
const password = ref('');
const error = ref('');
const busy = ref(false);
const canDelete = computed(() => !busy.value && confirmation.value === props.store.domain && !!password.value);
const choices = [
    [
        'full',
        tr('Completo', 'Full'),
        tr(
            'Database, configurazione del negozio, media privati e immagini condivise associate.',
            'Database, store configuration, private media and associated shared images.',
        ),
    ],
    [
        'database',
        tr('Solo database', 'Database only'),
        tr('Conserva i dati senza i file del sito.', 'Keeps the data without the site files.'),
    ],
    [
        'none',
        tr('Nessun backup', 'No backup'),
        tr(
            'Elimina anche tutti i backup precedenti e le copie di trasferimento su tutti i nodi. Operazione irreversibile.',
            'Also deletes all previous backups and transfer copies on every node. This cannot be undone.',
        ),
    ],
];
function close() {
    keys.value = emptyKeys();
    assist.value = false;
    rotate.value = false;
    password.value = '';
    emit('close');
}
async function submit() {
    if (props.action === 'deletions' && !canDelete.value) return;
    if (busy.value || (props.action === 'modules' && (!keysReady.value || !paypalReady.value))) return;
    busy.value = true;
    error.value = '';
    const { domain, reference, removal } = props.store;
    const base = { domain, reference, password: password.value };
    try {
        if (props.action === 'modules') {
            const response = await jsonRequest<State>('/admin/shops/modules', 'post', {
                ...base,
                modules: add.value,
                remove: remove.value,
                revision: props.store.revision,
                stripe: needsKeys.value ? keys.value : undefined,
                paypal: paypalSettings.value?.credentials,
            });
            emit('assigned', response);
            logLine(
                'ok',
                domain +
                    ': ' +
                    (props.store.status === 'unavailable'
                        ? tr('moduli assegnati, attivi al prossimo avvio', 'modules assigned, active at the next start')
                        : tr('modifiche ai moduli salvate', 'module changes saved')),
            );
        } else {
            const result = await jsonRequest<{ backup: string }>('/admin/shops/deletions', 'post', {
                ...base,
                backup: removal ? 'resume' : backup.value,
                eraseCopies: !removal && backup.value === 'none',
                confirmation: confirmation.value,
            });
            emit('removed', result.backup);
        }
        close();
    } catch (e) {
        error.value = e instanceof Error ? e.message : tr('The operation failed.');
        logLine('error', domain + ': ' + error.value);
    } finally {
        busy.value = false;
        password.value = '';
        keys.value = emptyKeys();
    }
}
</script>
<template>
    <div class="grid w-full min-w-0 gap-2 text-sm">
        <form class="grid min-w-0 gap-3" @submit.prevent="submit">
            <fieldset v-if="action === 'modules'" class="grid min-w-0 gap-3" :disabled="busy">
                <legend class="mb-2 break-all font-semibold">{{ tr('Modules of') }} {{ store.domain }}</legend>
                <p v-if="store.stripePackageBlocked" class="text-red-700">
                    {{
                        tr(
                            'The Stripe package has changed or is not verifiable. Restores the approved or complete version of the upgrade from the Modules panel of the central.',
                        )
                    }}
                </p>
                <p v-else-if="store.stripeUnavailable" class="text-red-700">
                    {{ tr('Stripe is unavailable. Check the package and credentials.') }}
                </p>
                <label
                    v-for="id in options"
                    :key="id"
                    class="flex items-center justify-between gap-2 border-b border-zinc-100 pb-2"
                >
                    <span class="flex items-center gap-2"
                        ><input
                            v-model="selected"
                            type="checkbox"
                            :value="id"
                            :disabled="!available.includes(id) && !store.modules.includes(id)"
                        />{{ labels[id] ?? id }}</span
                    >
                    <span
                        class="text-xs font-medium"
                        :class="
                            add.includes(id) || remove.includes(id)
                                ? 'text-amber-800'
                                : moduleStatus(id) === tr('Attivo', 'Active')
                                  ? 'text-green-800'
                                  : 'text-zinc-500'
                        "
                    >
                        {{ moduleStatus(id) }}
                    </span></label
                >
                <template v-if="selected.includes('stripe') || selected.includes('payment-paypal')">
                    <p class="text-sm">
                        {{
                            tr(
                                'The owner manages the links in Sales → Payments. The reassignment restores the stored credentials and can reactivate an already active method.',
                            )
                        }}
                    </p>
                    <label v-if="store.status === 'assisted'" class="flex items-center gap-2"
                        ><input type="checkbox" v-model="assist" />{{ tr('Set up during the setup') }}</label
                    >
                </template>
                <PayPalSettings
                    v-if="assist && store.status === 'assisted' && selected.includes('payment-paypal')"
                    ref="paypalSettings"
                    :store="store"
                    :busy="busy"
                    :can-verify="!!password"
                    @verify="verifyPaypal"
                />
                <div
                    v-if="assist && store.status === 'assisted' && selected.includes('stripe')"
                    class="grid min-w-0 gap-2 rounded-lg bg-zinc-50 p-3"
                >
                    <p class="text-xs">
                        {{ tr('Use an account dedicated to this store. Set up the webhook on') }}
                        <code class="select-all break-all">{{ store.url }}/api/payments/stripe/webhook</code
                        >{{ tr('. Enable the payment method in the store.') }}
                    </p>
                    <label v-if="store.stripeConfigured" class="flex items-center gap-2"
                        ><input v-model="rotate" type="checkbox" />{{
                            tr('Update the same account credentials')
                        }}</label
                    >
                    <template v-if="needsKeys">
                        <label class="grid gap-1"
                            >{{ tr('Stripe account ID')
                            }}<textarea
                                rows="1"
                                spellcheck="false"
                                autocapitalize="none"
                                v-model.trim="keys.account"
                                required
                                autocomplete="off"
                                placeholder="acct_…"
                                class="form-field"
                            />
                        </label>
                        <label class="grid gap-1"
                            >{{ tr('Secret key')
                            }}<input
                                v-model.trim="keys.secret"
                                type="password"
                                required
                                autocomplete="new-password"
                                class="form-field"
                        /></label>
                        <label class="grid gap-1"
                            >{{ tr('Secret webhook')
                            }}<input
                                v-model.trim="keys.webhook"
                                type="password"
                                required
                                autocomplete="new-password"
                                class="form-field"
                        /></label>
                        <label class="grid gap-1"
                            >{{ tr('Publishing key for Elements (optional)')
                            }}<textarea
                                rows="1"
                                spellcheck="false"
                                autocapitalize="none"
                                v-model.trim="keys.publishable"
                                autocomplete="off"
                                class="form-field"
                            />
                        </label>
                        <Alert
                            v-if="keys.secret.startsWith('sk_live_') && !store.url.startsWith('https://')"
                            tone="error"
                        >
                            {{ tr('For live keys, use HTTPS. In local use test keys.') }}
                        </Alert>
                        <p v-else-if="!keysReady" class="text-xs text-zinc-600">
                            {{ tr('To save you need ID accounts, secret key and webhook secret.') }}
                        </p>
                    </template>
                </div>
                <p class="text-xs">
                    {{
                        store.status === 'unavailable'
                            ? tr('The changes will be active at the next start.')
                            : tr('The rescue will only get this store back.')
                    }}
                    {{ tr('Deactivation keeps data and settings.') }}
                </p>
                <p v-if="remove.includes('central-catalog')" class="text-xs">
                    {{ tr('Imported products and images will remain available.') }}
                </p>
                <Button
                    size="sm"
                    variant="text"
                    class="justify-self-start"
                    @click="showHistory ? (showHistory = false) : loadHistory()"
                    >{{ showHistory ? tr('Historical Hide') : tr('Historical forms') }}</Button
                >
                <div v-if="showHistory" class="grid max-h-56 gap-2 overflow-auto text-xs">
                    <p v-if="!history.length">{{ tr('No changes recorded.') }}</p>
                    <div v-for="row in history" :key="row.id" class="border-b border-zinc-100 pb-2">
                        <p class="text-zinc-500">
                            {{
                                new Date(row.at).toLocaleString(formats.locale.value, { timeZone: formats.zone.value })
                            }}
                            ·
                            {{ row.actor ? tr('Proprietario', 'Owner') + ' #' + row.actor : tr('Initial setup') }}
                        </p>
                        <p v-if="row.added.length">{{ tr('Enable ·') }} {{ names(row.added) }}</p>
                        <p v-if="row.removed.length">{{ tr('Disable ·') }} {{ names(row.removed) }}</p>
                        <p v-if="row.credentialsChanged">{{ tr('Saved payment credentials') }}</p>
                    </div>
                    <Button v-if="more" size="sm" variant="text" @click="loadHistory(history[history.length - 1].id)">{{
                        tr('Previous [2]')
                    }}</Button>
                </div>
            </fieldset>
            <template v-else>
                <strong class="break-all text-red-800">{{ tr('Final elimination of') }} {{ store.domain }}</strong>
                <p>
                    {{ tr('The database and private files will be deleted. Shared images will remain in the center.') }}
                </p>
                <p v-if="store.removal" class="break-all">
                    {{
                        store.removal === 'purge'
                            ? tr('The final cancellation includes previous backups and copies on all nodes.')
                            : store.removal === 'none'
                              ? tr('Elimination already started without backup.')
                              : store.removal.includes('-box')
                                ? 'Storage Box · ' + store.removal
                                : tr(
                                      'Backup già creato in SHOPS_ROOT/deleted-backups/',
                                      'Backup already created in SHOPS_ROOT/deleted-backups/',
                                  ) + store.removal
                    }}
                </p>
                <fieldset v-else class="grid gap-2" :disabled="busy">
                    <legend class="mb-2 font-semibold">{{ tr('Backup before deleting') }}</legend>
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
                    >{{ tr('Type') }} {{ store.domain }} {{ tr('to confirm') }}
                    <input
                        type="text"
                        spellcheck="false"
                        autocapitalize="none"
                        v-model="confirmation"
                        required
                        autocomplete="off"
                        :disabled="busy"
                        class="form-field max-w-sm"
                    />
                </label>
            </template>
            <label class="grid gap-1"
                >{{ tr('Password of the central owner') }}
                <input
                    v-model="password"
                    required
                    type="password"
                    autocomplete="current-password"
                    :disabled="busy"
                    class="form-field"
            /></label>
            <Alert v-if="error" tone="error">{{ error }}</Alert>
            <div class="flex flex-wrap gap-2">
                <Button
                    v-if="action === 'modules'"
                    size="sm"
                    type="submit"
                    :disabled="
                        busy ||
                        !keysReady ||
                        !paypalReady ||
                        (!add.length && !remove.length && !needsKeys && !needsPaypal) ||
                        !password
                    "
                    >{{ busy ? tr('Rescue…') : tr('Save changes') }}</Button
                >
                <Button v-else type="submit" size="sm" variant="danger" :disabled="!canDelete">
                    {{
                        busy
                            ? tr('Working…')
                            : store.removal
                              ? tr('Complete deletion')
                              : backup === 'none'
                                ? tr('Delete without backup')
                                : tr('Back up and delete')
                    }}
                </Button>
                <Button size="sm" variant="secondary" :disabled="busy" @click="close">{{ tr('Cancel') }}</Button>
            </div>
        </form>
    </div>
</template>
