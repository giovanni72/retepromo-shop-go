<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminOrders.json';

import FormTextarea from '@/components/FormTextarea.vue';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head, Link } from '@inertiajs/vue3';
import EditorLayout from '../../../components/EditorLayout.vue';
import FormActionBar from '../../../components/FormActionBar.vue';
import PageNotices from '../../../components/PageNotices.vue';
import PageHeader from '../../../components/PageHeader.vue';

import Alert from '../../../components/Alert.vue';
import { computed, ref } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import FormInput from '../../../components/FormInput.vue';
import StatusLabel from '../../../components/orders/StatusLabel.vue';
import { statusRoles, type OrderStatus } from '../../../types/orders';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    status: OrderStatus;
    form: Pick<
        OrderStatus,
        | 'production'
        | 'lock_edits'
        | 'description'
        | 'disabled'
        | 'hidden'
        | 'is_default'
        | 'notify'
        | 'subject_it'
        | 'subject_en'
        | 'body_it'
        | 'body_en'
        | 'icon'
        | 'show_summary'
        | 'show_tracking'
    > & {
        name_it: string;
        name_en: string;
        color: string;
        sort_order: number;
        revision: number | null;
        payment_revision: number | null;
    };
    references: { payments: { id: number; name: string }[] | null; orders: boolean };
    action: string;
    csrfToken: string;
    canWrite: boolean;
    notice?: string | null;
    issues?: Record<string, string[]>;
}>();
const title = props.status.id ? props.status.name_it : tr('New order status');
const italian = ref(props.form.name_it);
const color = ref(props.form.color);
const previewColor = computed(() => (/^#[0-9a-f]{6}$/i.test(color.value) ? color.value : '#64748b'));
const error = (key: string) => props.issues?.[key]?.[0];
const stale = error('revision') || error('payment_revision');
const systemStatus = props.status.role !== 'custom';
const payments = props.references.payments ?? [];
const manual = ['custom', 'preparing', 'awaiting', 'completed'].includes(props.status.role);
const subject = ref({ it: props.form.subject_it, en: props.form.subject_en });
const body = ref({ it: props.form.body_it, en: props.form.body_en });
const languages = ['it', 'en'] as const;
const english = ref(props.form.name_en);
const preview = (s: string, lang: string) =>
    s
        .replaceAll('{ordine}', '#1025')
        .replaceAll('{cliente}', 'Mario Rossi')
        .replaceAll('{stato}', lang === 'it' ? italian.value : english.value);
const canDelete = !props.status.is_default && !systemStatus && !props.references.orders && payments.length === 0;
</script>

<template>
    <Head :title="title" />
    <PageHeader
        :title="title"
        back-href="/admin/settings/order-statuses"
        :back-label="tr('Stati ordine', 'Order statuses')"
        :description="tr('Name, color and location of the state shown in orders and customers.')"
    />
    <PageNotices
        :notice="notice"
        :stale="stale"
        :reload-href="action"
        :read-only="
            canWrite
                ? null
                : tr('Puoi consultare lo stato ma non modificarlo.', 'You can view this status but not edit it.')
        "
    />
    <EditorLayout>
        <form :action="action" method="post" class="grid gap-6">
            <Card
                :title="tr('Status data')"
                :description="tr('As the state appears in the panel and customers.')"
                icon="tag"
            >
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="payment_revision" :value="form.payment_revision" />
                <input v-if="status.id" type="hidden" name="revision" :value="form.revision" />
                <dl class="flex flex-wrap items-start gap-x-8 gap-y-3 text-sm">
                    <div class="grid gap-1">
                        <dt class="text-zinc-600">{{ tr('Preview') }}</dt>
                        <dd>
                            <StatusLabel
                                :name="italian || tr('Nome dello stato', 'Status name')"
                                :color="previewColor"
                            />
                        </dd>
                    </div>
                    <div class="grid gap-1">
                        <dt class="text-zinc-600">{{ tr('Role') }}</dt>
                        <dd class="py-1 font-medium">{{ statusRoles[status.role] }}</dd>
                    </div>
                </dl>
                <fieldset :disabled="!canWrite || !!stale" class="grid gap-4 sm:grid-cols-2">
                    <ModelInput
                        id="status-name-it"
                        v-model="italian"
                        name="name_it"
                        :label="tr('Name in Italian')"
                        maxlength="120"
                        :error="error('name_it')"
                        required
                    />
                    <ModelInput
                        id="status-name-en"
                        name="name_en"
                        :label="tr('Name in English')"
                        maxlength="120"
                        v-model="english"
                        :error="error('name_en')"
                        required
                    />
                    <ModelInput
                        id="status-color"
                        v-model="color"
                        name="color"
                        :label="tr('Colour')"
                        placeholder="#64748b"
                        maxlength="7"
                        :error="error('color')"
                        required
                    />
                    <FormInput
                        id="status-sort"
                        name="sort_order"
                        :label="tr('Position')"
                        type="number"
                        min="0"
                        max="9999"
                        :value="form.sort_order"
                        :error="error('sort_order')"
                        required
                    />
                </fieldset>
            </Card>
            <Card :title="tr('Use of the state')" icon="tag">
                <input type="hidden" name="options" value="true" />
                <fieldset :disabled="!canWrite || !!stale" class="grid gap-3 text-sm">
                    <FormTextarea
                        id="description"
                        :label="tr('Description interna')"
                        name="description"
                        :value="form.description"
                        maxlength="500"
                        :error="error('description')"
                    />
                    <label v-if="!systemStatus"
                        ><FormCheckbox name="production" value="true" :checked="form.production" />
                        {{ tr('Start production and apply store rules') }}</label
                    >
                    <label
                        ><FormCheckbox
                            :disabled="status.role === 'completed'"
                            name="lock_edits"
                            value="true"
                            :checked="form.lock_edits"
                        />
                        {{ tr('Block commercial changes') }}</label
                    >
                    <label v-if="!systemStatus"
                        ><FormCheckbox name="disabled" value="true" :checked="form.disabled" />
                        {{ tr('Disable for new status changes') }}</label
                    >
                    <label v-if="!systemStatus"
                        ><FormCheckbox name="hidden" value="true" :checked="form.hidden" />
                        {{ tr('Internal only · the customer will see In working') }}</label
                    >
                    <label v-if="manual && status.role !== 'completed'"
                        ><FormCheckbox name="is_default" value="true" :checked="form.is_default" />
                        {{ tr('Predefinite if the method does not specify an initial state') }}</label
                    >
                    <label v-if="manual"
                        ><FormCheckbox name="notify" value="true" :checked="form.notify" />
                        {{ tr('Allows notification to manual change') }}</label
                    >
                    <label v-if="manual"
                        ><FormCheckbox name="show_summary" value="true" :checked="form.show_summary" />
                        {{ tr('Include order summary') }}</label
                    >
                    <label v-if="manual"
                        ><FormCheckbox name="show_tracking" value="true" :checked="form.show_tracking" />
                        {{ tr('Include tracking links if available') }}</label
                    >
                    <Alert v-if="error('options')" tone="error">{{ error('options') }}</Alert>
                </fieldset></Card
            >
            <Card
                v-if="manual"
                :title="tr('Customer notification')"
                icon="tag"
                :description="tr('Use {client}, {order} and {state} in the texts.')"
            >
                <fieldset :disabled="!canWrite || !!stale" class="grid gap-4 text-sm">
                    <FormInput
                        id="icon"
                        :label="tr('Icon in the object (emoji)')"
                        name="icon"
                        :value="form.icon"
                        maxlength="12"
                        :error="error('icon')"
                    />
                    <div v-for="lang in languages" :key="lang" class="grid gap-3">
                        <ModelInput
                            :id="'subject_' + lang"
                            :name="'subject_' + lang"
                            :label="tr('Oggetto', 'Subject') + ' ' + lang.toUpperCase()"
                            v-model="subject[lang]"
                            maxlength="160"
                            :error="error('subject_' + lang)"
                        />
                        <FormTextarea
                            :id="'body_' + lang"
                            :name="'body_' + lang"
                            :label="tr('Messaggio', 'Message') + ' ' + lang.toUpperCase()"
                            v-model="body[lang]"
                            maxlength="3000"
                            :error="error('body_' + lang)"
                        />
                        <div class="rounded-lg bg-zinc-50 p-3 break-words">
                            <strong
                                >{{ tr('Preview ·') }}
                                {{ preview(subject[lang] || '{ordine} · {stato}', lang) }}</strong
                            >
                            <p class="whitespace-pre-line">
                                {{
                                    preview(
                                        body[lang] ||
                                            (lang === 'it' ? 'Ordine {ordine} · {stato}' : 'Order {ordine} · {stato}'),
                                        lang,
                                    )
                                }}
                            </p>
                        </div>
                    </div>
                </fieldset></Card
            >
            <FormActionBar
                v-if="canWrite"
                :message="
                    stale
                        ? tr('Riapri la scheda per salvare.', 'Reopen the form to save.')
                        : tr('Salva per applicare le modifiche allo stato.', 'Save to apply the changes to the status.')
                "
                cancel-href="/admin/settings/order-statuses"
            >
                <Button type="submit" icon="check" :disabled="!!stale">{{ tr('Save status') }}</Button>
            </FormActionBar>
        </form>
        <template #aside>
            <Card
                v-if="status.id && (systemStatus || references.orders || payments.length || canWrite)"
                :title="tr('Use and elimination')"
                icon="trash"
                :tone="canWrite && canDelete && !stale ? 'danger' : 'default'"
            >
                <Alert v-if="error('confirm')" tone="error">{{ error('confirm') }}</Alert>
                <p v-if="systemStatus" class="text-sm text-zinc-700">
                    {{ tr('The state is associated with a store operation.') }}
                </p>
                <p v-if="references.orders" class="text-sm text-zinc-700">
                    {{ tr('The state is present in the orders or in their history.') }}
                </p>
                <div v-if="payments.length" class="grid gap-2 text-sm text-zinc-700">
                    <p>{{ tr('Initial state for payment methods') }}</p>
                    <ul class="flex flex-wrap gap-3">
                        <li v-for="payment in payments" :key="payment.id">
                            <Link
                                :href="'/admin/settings/payments/' + payment.id"
                                class="font-medium text-mare-800 underline"
                            >
                                {{ payment.name }}
                            </Link>
                        </li>
                    </ul>
                </div>
                <form
                    v-if="canWrite && canDelete && !stale"
                    :action="action + '/delete'"
                    method="post"
                    class="grid gap-3"
                >
                    <input type="hidden" name="_token" :value="csrfToken" />
                    <input type="hidden" name="payment_revision" :value="form.payment_revision" />
                    <input type="hidden" name="revision" :value="form.revision" />
                    <label class="flex items-center gap-2 text-sm">
                        <FormCheckbox name="confirm" value="true" required />
                        {{ tr('I confirm the elimination of the state') }}
                    </label>
                    <Button type="submit" variant="danger" icon="trash" class="w-fit">{{ tr('Delete state') }}</Button>
                </form>
            </Card>
        </template>
    </EditorLayout>
</template>
