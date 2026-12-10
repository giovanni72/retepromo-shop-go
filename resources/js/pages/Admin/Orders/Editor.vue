<script setup lang="ts">
import { Head, Link, setLayoutProps, useForm, usePage } from '@inertiajs/vue3';
import { computed, onMounted, ref, watch } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import Tabs from '../../../components/Tabs.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import CheckoutBillingFields from '../../../components/customer/CheckoutBillingFields.vue';
import CustomerFields from '../../../components/customer/CustomerFields.vue';
import type { CheckoutDetails, DetailsFields } from '../../../components/customer/CheckoutDetailsForm.vue';
import CommercialSummary from '../../../components/orders/CommercialSummary.vue';
import { useAdminLanguage } from '../../../composables/adminLanguage';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { useStoreMoney } from '../../../composables/storeMoney';
import { freeShippingKind, shippingKinds } from '../../../types/cart';
import type { OrderSnapshot } from '../../../types/orders';

type Line = {
    configuration_id?: string;
    product_id: number;
    variant_id: number;
    name: string;
    code: string;
    quantity: number | null;
    price: string;
};
type Item = Omit<Line, 'quantity' | 'price'> & { minimum_quantity: number; packs: number; price_cents: number };
type Customer = { id: number; first_name: string; last_name: string; email: string };
type Details = {
    customer_id: number | null;
    customer: CheckoutDetails & { billing: Record<string, string>; billing_same: boolean };
    lines: Line[];
    shipping_id: number;
    payment_id: number;
    shipping_fee: string;
    payment_fee: string;
    coupon_code: string;
    price_mode: 'inclusive' | 'exclusive';
    locale?: string;
};
type Method = { id: number; name: string; kind: string; active: boolean; countries: string[] | null };
type SearchResult = Item | Customer;
const { money } = useStoreMoney();
const { t } = useAdminLanguage();
const allowed = useAdminPermissions();

const props = defineProps<{
    draft: { id: number; order_id: number | null; revision: number; details: Details };
    fields: DetailsFields;
    methods: Method[];
    previewIssues: Record<string, string[]>;
    review?: { token: string; snapshot: OrderSnapshot; cataloguePrices: Record<number, number> };
    receiptEnabled: boolean;
    csrfToken: string;
    section: string;
    stale?: boolean;
    itemSearch?: string;
    customerSearch?: string;
    itemsFound?: Item[];
    customersFound?: Customer[];
    reviewReason?: string;
}>();
const draftLanguages = computed(() => [
    ...(props.draft.details.locale
        ? []
        : [
              {
                  value: '',
                  label: props.draft.order_id
                      ? t('Lingua dell’ordine', 'Order language')
                      : t('Lingua predefinita delle email', 'Default email language'),
              },
          ]),
    { value: 'it', label: 'Italiano' },
    { value: 'en', label: 'English' },
]);
const title = props.draft.order_id ? 'Revisione ordine #' + props.draft.order_id : 'Bozza ordine #' + props.draft.id;
setLayoutProps({ title });
const path = '/admin/orders/drafts/' + props.draft.id;
const enhanced = ref(false);
onMounted(() => {
    enhanced.value = true;
});
const page = usePage();
const section = ref(props.section || 'items');
const searches = ref({ items: props.itemSearch ?? '', customers: props.customerSearch ?? '' });
const searchResults = ref({ items: props.itemsFound ?? [], customers: props.customersFound ?? [] });
const searchDone = ref({ items: !!props.itemsFound, customers: !!props.customersFound });
const loading = ref({ items: false, customers: false });
const lookupError = ref('');
const tabs = computed(() => [
    { id: 'items', label: 'Articoli', count: form.details.lines.length },
    { id: 'customer', label: 'Cliente' },
    { id: 'addresses', label: 'Indirizzi' },
    { id: 'methods', label: 'Consegna e pagamento' },
]);

function customerFields(customer: CheckoutDetails): Details['customer'] {
    return {
        ...customer,
        contact: { ...customer.contact },
        shipping: { ...customer.shipping },
        billing: { ...customer.billing },
        billing_same: customer.billing_same ?? false,
    };
}
function initial() {
    return {
        revision: props.draft.revision,
        details: {
            ...props.draft.details,
            lines: (props.draft.details.lines ?? []).map((line) => ({ ...line })),
            customer: customerFields(props.draft.details.customer),
        },
        review: false,
    };
}
const form = useForm(initial());
const publish = useForm({
    token: props.review?.token ?? '',
    reason: props.reviewReason ?? '',
    confirm: false,
    email: false,
});
const publicationErrors = computed(() => ({
    ...Object.fromEntries(
        Object.entries(page.props.errors).filter(([field]) => ['review', 'reason', 'confirm'].includes(field)),
    ),
    ...publish.errors,
}));
const deletion = useForm({ revision: props.draft.revision, confirm: false });
watch(
    () => props.draft.revision,
    () => form.defaults(initial()).reset(),
);
watch(
    () => props.review?.token,
    (token) => {
        publish.token = token ?? '';
        publish.confirm = false;
    },
);
const country = computed(() => form.details.customer.shipping.shipping_country ?? '');
const freeShipping = computed(() =>
    props.methods.some((method) => method.id === form.details.shipping_id && method.kind === freeShippingKind),
);
const priceLabel = computed(() => (form.details.price_mode === 'inclusive' ? 'IVA inclusa' : 'IVA esclusa'));
const validation = computed(() => {
    const saved = form.isDirty ? {} : props.previewIssues;
    return Array.from(new Set([...Object.values(form.errors), ...Object.values(saved).flat()]));
});
const methodOptions = (id: number, kinds: string[]) => [
    { value: '0', label: 'Seleziona' },
    ...props.methods
        .filter(
            (m) =>
                kinds.includes(m.kind) &&
                ((m.active &&
                    (!enhanced.value ||
                        !country.value ||
                        !m.countries?.length ||
                        m.countries.includes(country.value))) ||
                    m.id === id),
        )
        .map((m) => ({ value: String(m.id), label: m.active ? m.name : m.name + ' · disattivato' })),
];
function changeShipping(value: string | undefined) {
    form.details.shipping_id = Number(value ?? 0);
    if (freeShipping.value) form.details.shipping_fee = '';
}
function save(review: boolean) {
    form.transform((data) => ({ ...data, review, section: section.value })).put(path, { preserveScroll: true });
}
function remove() {
    if (!window.confirm('Eliminare questa bozza?')) return;
    deletion.revision = props.draft.revision;
    deletion.confirm = true;
    deletion.delete(path);
}
async function lookup<T>(path: string): Promise<T> {
    const response = await fetch(path, { headers: { Accept: 'application/json' } });
    if (!response.ok) throw new Error('Richiesta non riuscita.');
    return response.json();
}
async function search(kind: 'items' | 'customers') {
    const term = searches.value[kind].trim();
    if (term.length < 2 || loading.value[kind]) return;
    lookupError.value = '';
    loading.value[kind] = true;
    try {
        const found = await lookup<SearchResult[]>(
            '/admin/orders/drafts/' + kind + '?' + new URLSearchParams({ q: term }),
        );
        if (kind === 'items') searchResults.value.items = found as Item[];
        else searchResults.value.customers = found as Customer[];
        searchDone.value[kind] = true;
    } catch {
        lookupError.value = 'La ricerca non è disponibile. Riprova.';
    } finally {
        loading.value[kind] = false;
    }
}
function includesItem(item: Item) {
    return form.details.lines.some(
        (line) => !line.configuration_id && line.product_id === item.product_id && line.variant_id === item.variant_id,
    );
}
function addItem(item: Item) {
    if (includesItem(item)) return;
    form.details.lines.push({
        product_id: item.product_id,
        variant_id: item.variant_id,
        name: item.name,
        code: item.code,
        quantity: Math.ceil(item.minimum_quantity / item.packs) * item.packs,
        price: '',
    });
}
async function selectCustomer(customer: Customer) {
    if (loading.value.customers) return;
    loading.value.customers = true;
    lookupError.value = '';
    try {
        const details = await lookup<CheckoutDetails>('/admin/orders/drafts/customers/' + customer.id);
        form.details.customer = customerFields(details);
        form.details.customer_id = customer.id;
        searchResults.value.customers = [];
        searchDone.value.customers = false;
    } catch {
        lookupError.value = 'Impossibile caricare i dati del cliente.';
    } finally {
        loading.value.customers = false;
    }
}
function errors(scope: 'contact' | 'shipping' | 'billing') {
    const prefixes = ['details.customer.' + scope + '.', scope + '.'];
    const invalid: Record<string, string> = {};
    for (const [field, error] of Object.entries(form.errors)) {
        const prefix = prefixes.find((candidate) => field.startsWith(candidate));
        if (prefix) invalid[field.slice(prefix.length)] = error;
    }
    if (!form.isDirty) {
        for (const [field, messages] of Object.entries(props.previewIssues)) {
            const prefix = prefixes.find((candidate) => field.startsWith(candidate));
            if (prefix && messages[0]) invalid[field.slice(prefix.length)] = messages[0];
        }
    }
    return invalid;
}
</script>

<template>
    <Head :title="title" />
    <h1 v-if="!enhanced" class="text-lg font-semibold">{{ title }}</h1>
    <Link href="/admin/orders/drafts" class="w-fit text-sm font-medium text-brand-800 hover:underline"
        >← Bozze ordini</Link
    >
    <div v-if="!review" class="grid items-start gap-4 xl:grid-cols-[minmax(0,1fr)_18rem]">
        <form
            id="order-draft"
            :action="path"
            method="post"
            class="grid min-w-0 gap-4"
            novalidate
            @submit.prevent="save(($event.submitter as HTMLButtonElement | null)?.name === 'review')"
        >
            <input type="hidden" name="_method" value="PUT" />
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="native" value="true" />
            <input type="hidden" name="revision" :value="form.revision" />
            <input type="hidden" name="section" :value="section" />
            <input type="hidden" name="details[customer_id]" :value="form.details.customer_id ?? ''" />
            <p v-if="lookupError" role="alert" class="text-sm text-red-700">{{ lookupError }}</p>
            <ul v-if="validation.length" role="alert" class="grid list-disc gap-1 pl-5 text-sm text-red-700">
                <li v-for="message in validation" :key="message">{{ message }}</li>
            </ul>
            <Tabs v-model="section" :items="tabs" label="Sezioni dell’ordine" :expanded="!enhanced">
                <template #panel-items>
                    <div class="grid gap-4">
                        <Card title="Aggiungi dal catalogo">
                            <div class="flex flex-wrap items-end gap-3">
                                <ModelInput
                                    id="draft-item-search"
                                    name="item_search"
                                    v-model="searches.items"
                                    label="Nome o codice articolo"
                                    maxlength="100"
                                    class="grow"
                                    @keydown.enter.prevent="search('items')"
                                />
                                <Button
                                    :type="enhanced ? 'button' : 'submit'"
                                    name="action"
                                    value="items"
                                    :disabled="
                                        stale || (enhanced && (searches.items.trim().length < 2 || loading.items))
                                    "
                                    @click="search('items')"
                                >
                                    Cerca articoli
                                </Button>
                            </div>
                            <ul v-if="searchResults.items.length" class="divide-y divide-zinc-100">
                                <li
                                    v-for="item in searchResults.items"
                                    :key="item.product_id + ':' + item.variant_id"
                                    class="flex items-center justify-between gap-2 py-2 text-sm"
                                >
                                    <span>{{ item.name }} · {{ item.code }} · {{ money(item.price_cents) }}</span>
                                    <Button
                                        size="sm"
                                        :type="enhanced ? 'button' : 'submit'"
                                        name="action"
                                        :value="'add:' + item.product_id + ':' + item.variant_id"
                                        :disabled="stale || includesItem(item) || form.details.lines.length >= 100"
                                        @click="addItem(item)"
                                    >
                                        {{ includesItem(item) ? 'Aggiunto' : 'Aggiungi' }}
                                    </Button>
                                </li>
                            </ul>
                            <p v-else-if="searchDone.items" class="text-sm">Nessun articolo trovato.</p>
                        </Card>
                        <Card title="Articoli in bozza">
                            <p v-if="!form.details.lines.length" class="text-sm">La bozza è vuota.</p>
                            <ul v-else class="divide-y divide-zinc-100">
                                <li
                                    v-for="(line, index) in form.details.lines"
                                    :key="line.product_id + ':' + line.variant_id + ':' + (line.configuration_id ?? '')"
                                    class="grid items-end gap-3 py-3 sm:grid-cols-[1fr_6rem_10rem_auto]"
                                >
                                    <div class="text-sm">
                                        <input
                                            type="hidden"
                                            :name="`details[lines][${index}][product_id]`"
                                            :value="line.product_id"
                                        />
                                        <input
                                            type="hidden"
                                            :name="`details[lines][${index}][variant_id]`"
                                            :value="line.variant_id"
                                        />
                                        <input
                                            type="hidden"
                                            :name="`details[lines][${index}][name]`"
                                            :value="line.name"
                                        />
                                        <input
                                            type="hidden"
                                            :name="`details[lines][${index}][code]`"
                                            :value="line.code"
                                        />
                                        <input
                                            v-if="line.configuration_id"
                                            type="hidden"
                                            :name="`details[lines][${index}][configuration_id]`"
                                            :value="line.configuration_id"
                                        />
                                        <p class="font-semibold">{{ line.name }}</p>
                                        <p>{{ line.code }}</p>
                                    </div>
                                    <ModelInput
                                        :id="'draft-quantity-' + index"
                                        :name="`details[lines][${index}][quantity]`"
                                        v-model="line.quantity"
                                        type="number"
                                        label="Quantità"
                                        min="1"
                                        step="1"
                                    />
                                    <ModelInput
                                        :id="'draft-price-' + index"
                                        :name="`details[lines][${index}][price]`"
                                        v-model="line.price"
                                        inputmode="decimal"
                                        label="Prezzo unitario"
                                        placeholder="Da catalogo"
                                    />
                                    <Button
                                        size="sm"
                                        variant="sabbia"
                                        :type="enhanced ? 'button' : 'submit'"
                                        name="action"
                                        :value="'remove:' + index"
                                        :disabled="stale"
                                        @click="form.details.lines.splice(index, 1)"
                                        >Rimuovi</Button
                                    >
                                </li>
                            </ul>
                            <p v-if="form.details.lines.length" class="text-sm text-zinc-600">
                                {{ priceLabel }}. Se lasci il prezzo vuoto, si applicano il listino attuale e gli sconti
                                di gruppo.
                            </p>
                        </Card>
                    </div>
                </template>
                <template #panel-customer>
                    <div class="grid gap-4">
                        <Card
                            v-if="!draft.order_id && (allowed('customers.read') || form.details.customer_id)"
                            title="Associa un account"
                        >
                            <div
                                v-if="form.details.customer_id"
                                class="flex flex-wrap items-center justify-between gap-2 text-sm"
                            >
                                <p>Account #{{ form.details.customer_id }}</p>
                                <Button
                                    variant="sabbia"
                                    size="sm"
                                    :type="enhanced ? 'button' : 'submit'"
                                    name="action"
                                    value="detach"
                                    :disabled="stale"
                                    @click="form.details.customer_id = null"
                                    >Rimuovi associazione</Button
                                >
                            </div>
                            <div v-if="allowed('customers.read')" class="flex flex-wrap items-end gap-3">
                                <ModelInput
                                    id="draft-customer-search"
                                    name="customer_search"
                                    v-model="searches.customers"
                                    label="Nome o email del cliente"
                                    maxlength="100"
                                    class="grow"
                                    @keydown.enter.prevent="search('customers')"
                                />
                                <Button
                                    :type="enhanced ? 'button' : 'submit'"
                                    name="action"
                                    value="customers"
                                    :disabled="
                                        stale ||
                                        (enhanced && (searches.customers.trim().length < 2 || loading.customers))
                                    "
                                    @click="search('customers')"
                                >
                                    Cerca clienti
                                </Button>
                            </div>
                            <ul v-if="searchResults.customers.length" class="divide-y divide-zinc-100">
                                <li
                                    v-for="customer in searchResults.customers"
                                    :key="customer.id"
                                    class="flex items-center justify-between gap-2 py-2 text-sm"
                                >
                                    <span
                                        >{{ customer.first_name }} {{ customer.last_name }} · {{ customer.email }}</span
                                    >
                                    <Button
                                        size="sm"
                                        :type="enhanced ? 'button' : 'submit'"
                                        name="action"
                                        :value="'customer:' + customer.id"
                                        :disabled="stale || loading.customers"
                                        @click="selectCustomer(customer)"
                                        >Copia dati</Button
                                    >
                                </li>
                            </ul>
                            <p v-else-if="searchDone.customers" class="text-sm">Nessun cliente trovato.</p>
                        </Card>
                        <Card title="Contatto ordine">
                            <FormSelect
                                id="draft-customer-kind"
                                name="details[customer][kind]"
                                label="Tipologia cliente"
                                :model-value="form.details.customer.kind"
                                :options="[
                                    { value: 'private', label: 'Privato' },
                                    { value: 'business', label: 'Azienda' },
                                ]"
                                @update:model-value="
                                    form.details.customer.kind = $event === 'business' ? 'business' : 'private'
                                "
                            />
                            <FormSelect
                                id="draft-language"
                                name="details[locale]"
                                v-model="form.details.locale"
                                :label="t('Lingua delle email al cliente', 'Customer email language')"
                                :options="draftLanguages"
                                :error="form.errors['details.locale'] ?? previewIssues['details.locale']?.[0]"
                            />
                            <Button
                                v-if="!enhanced"
                                type="submit"
                                name="action"
                                value="refresh"
                                :disabled="stale"
                                variant="sabbia"
                            >
                                Aggiorna i campi cliente
                            </Button>
                            <CustomerFields
                                v-model="form.details.customer.contact"
                                name-scope="details[customer][contact]"
                                v-bind="fields[form.details.customer.kind].contact"
                                :errors="errors('contact')"
                            />
                        </Card>
                    </div>
                </template>
                <template #panel-addresses>
                    <div class="grid gap-4">
                        <Card title="Consegna">
                            <CustomerFields
                                v-model="form.details.customer.shipping"
                                name-scope="details[customer][shipping]"
                                v-bind="fields[form.details.customer.kind].shipping"
                                :errors="errors('shipping')"
                            />
                        </Card>
                        <Card title="Fatturazione">
                            <label
                                v-if="form.details.customer.kind === 'private'"
                                class="flex items-center gap-2 text-sm"
                            >
                                <input
                                    v-model="form.details.customer.invoice_requested"
                                    name="details[customer][invoice_requested]"
                                    value="true"
                                    type="checkbox"
                                    class="accent-brand-800"
                                />
                                Il cliente richiede la fattura
                            </label>
                            <CheckoutBillingFields
                                v-if="
                                    !enhanced ||
                                    form.details.customer.invoice_requested ||
                                    form.details.customer.kind === 'business'
                                "
                                v-model="form.details.customer.billing"
                                v-model:same="form.details.customer.billing_same"
                                name-scope="details[customer][billing]"
                                same-name="details[customer][billing_same]"
                                :show-postal="!enhanced"
                                :settings="fields[form.details.customer.kind].billing"
                                :shipping="form.details.customer.shipping"
                                :shipping-modes="fields[form.details.customer.kind].shipping.modes"
                                :errors="errors('billing')"
                            />
                        </Card>
                    </div>
                </template>
                <template #panel-methods>
                    <Card title="Metodi e costi">
                        <div class="grid gap-3 sm:grid-cols-2">
                            <FormSelect
                                id="draft-shipping"
                                name="details[shipping_id]"
                                label="Metodo di consegna"
                                :model-value="String(form.details.shipping_id)"
                                :options="methodOptions(form.details.shipping_id, shippingKinds)"
                                @update:model-value="changeShipping"
                            />
                            <ModelInput
                                id="draft-shipping-fee"
                                name="details[shipping_fee]"
                                v-model="form.details.shipping_fee"
                                :label="'Consegna · ' + priceLabel"
                                :placeholder="freeShipping ? 'Gratuita' : 'Da metodo'"
                                :readonly="enhanced && freeShipping"
                                inputmode="decimal"
                            />
                            <FormSelect
                                id="draft-payment"
                                name="details[payment_id]"
                                label="Metodo di pagamento"
                                :model-value="String(form.details.payment_id)"
                                :options="methodOptions(form.details.payment_id, ['bank_transfer', 'cash_on_delivery'])"
                                @update:model-value="form.details.payment_id = Number($event ?? 0)"
                            />
                            <ModelInput
                                id="draft-payment-fee"
                                name="details[payment_fee]"
                                v-model="form.details.payment_fee"
                                :label="'Commissione · ' + priceLabel"
                                placeholder="Da metodo"
                                inputmode="decimal"
                            />
                            <ModelInput
                                id="draft-coupon"
                                name="details[coupon_code]"
                                v-model="form.details.coupon_code"
                                label="Coupon"
                                :disabled="!!draft.order_id"
                                maxlength="40"
                            />
                        </div>
                    </Card>
                </template>
            </Tabs>
        </form>

        <aside class="xl:sticky xl:top-20">
            <Card title="Bozza">
                <Button form="order-draft" type="submit" variant="cielo" :disabled="stale || form.processing">
                    Salva bozza
                </Button>
                <Button
                    form="order-draft"
                    type="submit"
                    name="review"
                    value="true"
                    :disabled="stale || form.processing"
                >
                    Salva e verifica
                </Button>
                <Link v-if="stale" :href="path" class="text-sm font-semibold text-brand-800 hover:underline"
                    >Riapri la bozza</Link
                >
                <Button
                    v-else-if="enhanced"
                    variant="sabbia"
                    :disabled="deletion.processing || form.processing"
                    @click="remove"
                >
                    Elimina bozza
                </Button>
                <details v-else class="grid gap-2 text-sm">
                    <summary class="cursor-pointer">Elimina bozza</summary>
                    <form :action="path" method="post" class="mt-2 grid gap-2">
                        <input type="hidden" name="_method" value="DELETE" />
                        <input type="hidden" name="_token" :value="csrfToken" />
                        <input type="hidden" name="revision" :value="draft.revision" />
                        <label class="flex items-start gap-2">
                            <input name="confirm" value="true" type="checkbox" required class="accent-brand-800" />
                            Confermo l’eliminazione della bozza
                        </label>
                        <Button type="submit" variant="sabbia">Elimina definitivamente</Button>
                    </form>
                </details>
                <p v-for="(message, field) in deletion.errors" :key="field" role="alert" class="text-sm text-red-700">
                    {{ message }}
                </p>
            </Card>
        </aside>
    </div>
    <section v-else class="grid items-start gap-4 xl:grid-cols-[minmax(0,1fr)_18rem]" aria-label="Preventivo">
        <div class="grid min-w-0 gap-4">
            <Link :href="path + '?section=' + section" class="w-fit text-sm font-medium text-brand-800 hover:underline">
                ← Torna alla bozza
            </Link>
            <h2 class="text-lg font-semibold">Preventivo da confermare</h2>
            <p class="text-sm">{{ review.snapshot.name }} · {{ review.snapshot.email }}</p>
            <p v-if="review.snapshot.locale" class="text-sm">
                {{ t('Lingua delle email al cliente', 'Customer email language') }} ·
                {{ review.snapshot.locale === 'en' ? 'English' : 'Italiano' }}
            </p>
            <ul v-if="Object.keys(review.cataloguePrices).length" class="grid gap-1 text-sm text-zinc-700">
                <template v-for="line in review.snapshot.lines" :key="line.id">
                    <li v-if="review.cataloguePrices[line.id] !== undefined">
                        {{ line.code }} · Prezzo unitario {{ money(line.unit_cents) }} · Listino
                        {{ money(review.cataloguePrices[line.id]!) }}
                    </li>
                </template>
            </ul>
            <CommercialSummary :snapshot="review.snapshot" />
        </div>
        <Card title="Conferma ordine" class="xl:sticky xl:top-20">
            <form
                :action="path + '/publication'"
                method="post"
                class="grid gap-3"
                @submit.prevent="publish.post(path + '/publication', { preserveScroll: true })"
            >
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="token" :value="review.token" />
                <ModelInput
                    id="draft-reason"
                    name="reason"
                    v-model="publish.reason"
                    label="Motivo o origine dell’ordine"
                    maxlength="1000"
                    required
                    :error="publicationErrors.reason"
                />
                <label v-if="receiptEnabled" class="flex items-center gap-2 text-sm">
                    <input v-model="publish.email" name="email" value="true" type="checkbox" class="accent-brand-800" />
                    Invia il riepilogo al cliente
                </label>
                <label class="flex items-center gap-2 text-sm">
                    <input
                        v-model="publish.confirm"
                        name="confirm"
                        value="true"
                        type="checkbox"
                        class="accent-brand-800"
                        required
                    />
                    Confermo il preventivo e l’aggiornamento della giacenza
                </label>
                <p v-for="(message, field) in publicationErrors" :key="field" role="alert" class="text-sm text-red-700">
                    {{ message }}
                </p>
                <Button
                    type="submit"
                    class="justify-self-start"
                    :disabled="publish.processing || (enhanced && !publish.confirm)"
                >
                    {{ draft.order_id ? 'Conferma revisione' : 'Conferma ordine' }}
                </Button>
            </form>
        </Card>
    </section>
</template>
