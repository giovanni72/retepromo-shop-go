<script setup lang="ts">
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

const props = defineProps<{
    status: OrderStatus;
    form: {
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
const title = props.status.id ? props.status.name_it : 'Nuovo stato ordine';
const italian = ref(props.form.name_it);
const color = ref(props.form.color);
const previewColor = computed(() => (/^#[0-9a-f]{6}$/i.test(color.value) ? color.value : '#64748b'));
const error = (key: string) => props.issues?.[key]?.[0];
const stale = error('revision') || error('payment_revision');
const systemStatus = props.status.role !== 'custom';
const payments = props.references.payments ?? [];
const canDelete = !systemStatus && !props.references.orders && payments.length === 0;
</script>

<template>
    <Head :title="title" />
    <PageHeader
        :title="title"
        back-href="/admin/settings/order-statuses"
        back-label="Stati ordine"
        description="Nome, colore e posizione dello stato mostrato negli ordini e ai clienti."
    />
    <PageNotices
        :notice="notice"
        :stale="stale"
        :reload-href="action"
        :read-only="canWrite ? null : 'Puoi consultare lo stato ma non modificarlo.'"
    />
    <EditorLayout>
        <form :action="action" method="post" class="grid gap-6">
            <Card title="Dati dello stato" description="Come lo stato appare nel pannello e ai clienti." icon="tag">
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="payment_revision" :value="form.payment_revision" />
                <input v-if="status.id" type="hidden" name="revision" :value="form.revision" />
                <dl class="flex flex-wrap items-start gap-x-8 gap-y-3 text-sm">
                    <div class="grid gap-1">
                        <dt class="text-zinc-600">Anteprima</dt>
                        <dd><StatusLabel :name="italian || 'Nome dello stato'" :color="previewColor" /></dd>
                    </div>
                    <div class="grid gap-1">
                        <dt class="text-zinc-600">Ruolo</dt>
                        <dd class="py-1 font-medium">{{ statusRoles[status.role] }}</dd>
                    </div>
                </dl>
                <fieldset :disabled="!canWrite || !!stale" class="grid gap-4 sm:grid-cols-2">
                    <ModelInput
                        id="status-name-it"
                        v-model="italian"
                        name="name_it"
                        label="Nome in italiano"
                        maxlength="120"
                        :error="error('name_it')"
                        required
                    />
                    <FormInput
                        id="status-name-en"
                        name="name_en"
                        label="Nome in inglese"
                        maxlength="120"
                        :value="form.name_en"
                        :error="error('name_en')"
                        required
                    />
                    <ModelInput
                        id="status-color"
                        v-model="color"
                        name="color"
                        label="Colore"
                        placeholder="#64748b"
                        maxlength="7"
                        :error="error('color')"
                        required
                    />
                    <FormInput
                        id="status-sort"
                        name="sort_order"
                        label="Posizione"
                        type="number"
                        min="0"
                        max="9999"
                        :value="form.sort_order"
                        :error="error('sort_order')"
                        required
                    />
                </fieldset>
            </Card>
            <FormActionBar
                v-if="canWrite"
                :message="stale ? 'Riapri la scheda per salvare.' : 'Salva per applicare le modifiche allo stato.'"
                cancel-href="/admin/settings/order-statuses"
            >
                <Button type="submit" icon="check" :disabled="!!stale">Salva stato</Button>
            </FormActionBar>
        </form>
        <template #aside>
            <Card
                v-if="status.id && (systemStatus || references.orders || payments.length || canWrite)"
                title="Utilizzo ed eliminazione"
                icon="trash"
                :tone="canWrite && canDelete && !stale ? 'danger' : 'default'"
            >
                <Alert v-if="error('confirm')" tone="error">{{ error('confirm') }}</Alert>
                <p v-if="systemStatus" class="text-sm text-zinc-700">
                    Lo stato è associato a un’operazione del negozio.
                </p>
                <p v-if="references.orders" class="text-sm text-zinc-700">
                    Lo stato è presente negli ordini o nella loro cronologia.
                </p>
                <div v-if="payments.length" class="grid gap-2 text-sm text-zinc-700">
                    <p>Stato iniziale per i metodi di pagamento</p>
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
                        Confermo l’eliminazione dello stato
                    </label>
                    <Button type="submit" variant="danger" icon="trash" class="w-fit">Elimina stato</Button>
                </form>
            </Card>
        </template>
    </EditorLayout>
</template>
