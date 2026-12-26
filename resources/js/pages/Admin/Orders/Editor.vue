<script setup lang="ts">
import { useRegionalFormat } from '../../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminOrders.json';

import {
    type Line,
    type LineLook,
    type Item,
    type Customer,
    lookup,
    useDraftSearch,
} from '../../../composables/draftSearch';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head, useForm, usePage } from '@inertiajs/vue3';
import Alert from '../../../components/Alert.vue';
import ButtonLink from '../../../components/ButtonLink.vue';
import PageHeader from '../../../components/PageHeader.vue';
import { computed, onMounted, ref, watch } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import Tabs from '../../../components/Tabs.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import CheckoutBillingFields from '../../../components/customer/CheckoutBillingFields.vue';
import CustomerFields from '../../../components/customer/CustomerFields.vue';
import type { CheckoutDetails, DetailsFields } from '../../../components/customer/CheckoutDetailsForm.vue';
import DraftConfigurator from '../../../components/orders/DraftConfigurator.vue';
import OrderItems from '../../../components/orders/OrderItems.vue';
import OrderParties from '../../../components/orders/OrderParties.vue';
import ProductThumbnail from '../../../components/ProductThumbnail.vue';
import Badge from '../../../components/Badge.vue';
import EmptyState from '../../../components/EmptyState.vue';
import EditorLayout from '../../../components/EditorLayout.vue';
import Icon from '../../../components/Icon.vue';
import BankCoordinates from '../../../components/orders/BankCoordinates.vue';
import OrderTotals from '../../../components/orders/OrderTotals.vue';
import type { TabItem } from '../../../components/tabs';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { useStoreMoney } from '../../../composables/storeMoney';
import { freeShippingKind, shippingKinds } from '../../../types/cart';
import type { OrderSnapshot } from '../../../types/orders';

const tr = useInterfaceLanguage(messagesIT);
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
    locale?: StoreLocale;
};
import { useRegistry, type StoreLocale } from '../../../composables/storeLanguage';
const formats = useRegionalFormat();

const { languageNames } = useRegistry();
type Method = { id: number; name: string; kind: string; active: boolean; countries: string[] | null };

const { money, currency } = useStoreMoney();

const allowed = useAdminPermissions();

const props = defineProps<{
    storeCodes: StoreLocale[];
    lineLooks: LineLook[];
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
                  label: props.draft.order_id ? tr('Order language') : tr('Default email language'),
              },
          ]),
    { value: 'it', label: tr('Italiano', 'Italian') },
    { value: 'en', label: 'English' },
    ...[...new Set([...props.storeCodes, ...(props.draft.details.locale ? [props.draft.details.locale] : [])])]
        .filter((code) => code !== 'it' && code !== 'en')
        .map((code) => ({ value: code, label: languageNames[code] })),
]);
const title = props.draft.order_id
    ? tr('Revisione ordine', 'Order revision') + ' #' + props.draft.order_id
    : tr('Bozza ordine', 'Draft order') + ' #' + props.draft.id;
const path = '/admin/orders/drafts/' + props.draft.id;
const enhanced = ref(false);
onMounted(() => {
    enhanced.value = true;
});
const page = usePage();
const configureItem = ref<Item>();
const canConfigure = computed(() => {
    const version = page.props.configuratorViews?.version;
    if (!version) return false;
    const [major = 0, minor = 0] = version.split('.').map(Number);
    return major > 4 || (major === 4 && minor >= 8);
});
const section = ref(props.section || 'items');
const { searches, searchResults, searchDone, loading, lookupError, search } = useDraftSearch(props);
const currencySymbol = computed(
    () =>
        new Intl.NumberFormat(formats.locale.value, { style: 'currency', currency: currency.value })
            .formatToParts(0)
            .find((part) => part.type === 'currency')?.value ?? currency.value,
);
const looks = ref(new Map<string, LineLook>());
const lookKey = (line: { product_id: number; variant_id: number }) => line.product_id + ':' + line.variant_id;
watch(
    () => props.lineLooks,
    (rows) => rows.forEach((row) => looks.value.set(lookKey(row), row)),
    { immediate: true },
);
// Variants of one product stay together; the index still addresses the submitted line.
const lineGroups = computed(() => {
    const groups = new Map<string, { line: Line; index: number }[]>();
    form.details.lines.forEach((line, index) => {
        const key = line.configuration_id || 'product-' + line.product_id;
        groups.set(key, [...(groups.get(key) ?? []), { line, index }]);
    });
    return Array.from(groups, ([key, members]) => ({
        key,
        members,
        prints: members[0]!.line.prints ?? [],
        name: members[0]!.line.name,
        pieces: members.reduce((sum, { line }) => sum + (line.quantity ?? 0), 0),
    }));
});
const pieces = computed(() => lineGroups.value.reduce((sum, group) => sum + group.pieces, 0));

function sectionOf(field: string) {
    const name = field.replace(/^details\./, '').replace(/^customer\./, '');
    if (name.startsWith('lines')) return 'items';
    if (/^(contact\.|kind|locale|customer_id)/.test(name)) return 'customer';
    if (/^(shipping\.|billing|invoice)/.test(name)) return 'addresses';
    if (/^(shipping_|payment_|coupon)/.test(name)) return 'methods';
    return '';
}
const invalidSections = computed(
    () =>
        new Set<string>(
            [...Object.keys(form.errors), ...(form.isDirty ? [] : Object.keys(props.previewIssues))].map(sectionOf),
        ),
);
const methodName = (id: number) => props.methods.find((method) => method.id === id)?.name ?? '';
const sections = computed(() => {
    const { customer, lines, shipping_id, payment_id } = form.details;
    const { contact, shipping } = customer;
    const words = (...parts: (string | undefined)[]) => parts.filter(Boolean).join(' ');
    const list: (TabItem & { summary: string; done: boolean })[] = [
        {
            id: 'items',
            label: tr('Items'),
            icon: 'cart',
            count: lines.length,
            summary: pieces.value ? pieces.value + (pieces.value === 1 ? ' pezzo' : ' pezzi') : tr('No posts'),
            done: lines.length > 0,
        },
        {
            id: 'customer',
            label: tr('Customer'),
            icon: 'users',
            summary: words(contact.first_name, contact.last_name) || contact.email || 'Da compilare',
            done: !!contact.email,
        },
        {
            id: 'addresses',
            label: tr('Addresses'),
            icon: 'home',
            summary:
                [words(shipping.shipping_street, shipping.shipping_number), shipping.shipping_city]
                    .filter(Boolean)
                    .join(', ') || 'Da compilare',
            done: !!shipping.shipping_country && !!shipping.shipping_city,
        },
        {
            id: 'methods',
            label: tr('Shipping and payment'),
            icon: 'card',
            summary: [methodName(shipping_id), methodName(payment_id)].filter(Boolean).join(' · ') || 'Da scegliere',
            done: !!shipping_id && !!payment_id,
        },
    ];
    return list.map((item) => ({
        ...item,
        indicator: invalidSections.value.has(item.id) ? ('error' as const) : undefined,
    }));
});
const changedPrices = computed(() =>
    (props.review?.snapshot.lines ?? []).filter((line) => props.review?.cataloguePrices[line.id] !== undefined),
);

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
    { value: '0', label: tr('Select') },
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
    if (!window.confirm(tr('Eliminate this draft?'))) return;
    deletion.revision = props.draft.revision;
    deletion.confirm = true;
    deletion.delete(path);
}
function includesItem(item: Item) {
    return form.details.lines.some(
        (line) => !line.configuration_id && line.product_id === item.product_id && line.variant_id === item.variant_id,
    );
}
function lineFields(line: Line) {
    return [
        { name: 'product_id', value: line.product_id },
        { name: 'variant_id', value: line.variant_id },
        { name: 'name', value: line.name },
        { name: 'code', value: line.code },
        ...(line.configuration_id ? [{ name: 'configuration_id', value: line.configuration_id }] : []),
    ];
}
function addItem(item: Item) {
    if (includesItem(item)) return;
    looks.value.set(lookKey(item), item);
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
        lookupError.value = tr("Can't load the customer's data.");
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
    <PageHeader
        :title="title"
        back-href="/admin/orders/drafts"
        :back-label="tr('Bozze ordini', 'Order drafts')"
        :description="
            review
                ? tr('Check your quote: order and deposit are only updated with confirmation.')
                : draft.order_id
                  ? tr('The original order remains unchanged until you confirm the revision.')
                  : tr('The draft becomes an order only after verification and confirmation.')
        "
    >
        <template #badges>
            <Badge v-if="review" variant="cielo" dot>{{ tr('To be confirmed') }}</Badge>
            <Badge v-else dot>{{ form.isDirty ? tr('Changes to save') : tr('Draft') }}</Badge>
        </template>
        <template #actions>
            <ButtonLink v-if="review" :href="path + '?section=' + section" variant="secondary" icon="arrow-left">
                {{ tr('Back to the draft') }}
            </ButtonLink>
            <ButtonLink v-else-if="draft.order_id" :href="'/admin/orders/' + draft.order_id" variant="secondary">
                {{ tr('Open your order') }}
            </ButtonLink>
        </template>
    </PageHeader>
    <EditorLayout v-if="!review">
        <form
            id="order-draft"
            :action="path"
            method="post"
            class="grid min-w-0 gap-6"
            novalidate
            @submit.prevent="save(($event.submitter as HTMLButtonElement | null)?.name === 'review')"
        >
            <input type="hidden" name="_method" value="PUT" />
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="native" value="true" />
            <input type="hidden" name="revision" :value="form.revision" />
            <input type="hidden" name="section" :value="section" />
            <input type="hidden" name="details[customer_id]" :value="form.details.customer_id ?? ''" />
            <Alert v-if="lookupError" tone="error">{{ lookupError }}</Alert>
            <Alert v-if="validation.length" tone="error">
                <ul class="grid list-disc gap-1 pl-5">
                    <li v-for="message in validation" :key="message">{{ message }}</li>
                </ul>
            </Alert>
            <Tabs v-model="section" :items="sections" :label="tr('Order Sections')" :expanded="!enhanced">
                <template #panel-items>
                    <div class="grid gap-6">
                        <Card
                            :title="tr('Add to catalogue')"
                            :description="tr('Search by name, model or code of the variant.')"
                            icon="search"
                        >
                            <div class="flex items-end gap-3">
                                <div class="min-w-0 grow">
                                    <ModelInput
                                        id="draft-item-search"
                                        name="item_search"
                                        v-model="searches.items"
                                        :label="tr('Name or item code')"
                                        maxlength="100"
                                        @keydown.enter.prevent="search('items')"
                                    />
                                </div>
                                <Button
                                    :type="enhanced ? 'button' : 'submit'"
                                    variant="secondary"
                                    icon="search"
                                    name="action"
                                    value="items"
                                    :disabled="
                                        stale || (enhanced && (searches.items.trim().length < 2 || loading.items))
                                    "
                                    @click="search('items')"
                                >
                                    {{ tr('Search') }}
                                </Button>
                            </div>
                            <ul
                                v-if="searchResults.items.length"
                                :aria-label="tr('Items found')"
                                class="max-h-96 divide-y divide-zinc-100 overflow-y-auto rounded-lg border border-zinc-200"
                            >
                                <li
                                    v-for="item in searchResults.items"
                                    :key="item.product_id + ':' + item.variant_id"
                                    class="flex flex-wrap items-center gap-3 px-3 py-2 text-sm"
                                >
                                    <ProductThumbnail :src="item.image" :name="item.name + ' ' + item.code" />
                                    <div class="min-w-0 grow wrap-anywhere">
                                        <p class="font-medium text-zinc-900">{{ item.name }}</p>
                                        <p class="text-xs text-zinc-600">
                                            {{ [item.variant, item.code].filter(Boolean).join(' · ') }}
                                        </p>
                                    </div>
                                    <span class="shrink-0 tabular-nums">{{ money(item.price_cents) }}</span>
                                    <Button
                                        v-if="enhanced && canConfigure && item.variant_id"
                                        size="sm"
                                        icon="sliders"
                                        :disabled="stale || form.processing || form.details.lines.length >= 100"
                                        @click="configureItem = item"
                                        >{{ tr('Configure') }}</Button
                                    >
                                    <Button
                                        size="sm"
                                        variant="secondary"
                                        :icon="includesItem(item) ? 'check' : 'plus'"
                                        :type="enhanced ? 'button' : 'submit'"
                                        name="action"
                                        :value="'add:' + item.product_id + ':' + item.variant_id"
                                        :disabled="stale || includesItem(item) || form.details.lines.length >= 100"
                                        @click="addItem(item)"
                                    >
                                        {{ includesItem(item) ? tr('Added') : tr('Add') }}
                                    </Button>
                                </li>
                            </ul>
                            <p v-else-if="searchDone.items" class="text-sm text-zinc-600">
                                {{ tr('No article found.') }}
                            </p>
                        </Card>
                        <Card
                            :title="tr('Articles in draft')"
                            :description="
                                form.details.lines.length
                                    ? pieces + (pieces === 1 ? tr(' piece') : tr(' pieces')) + ' · prezzi ' + priceLabel
                                    : undefined
                            "
                            icon="cart"
                        >
                            <EmptyState
                                v-if="!form.details.lines.length"
                                icon="cart"
                                :title="tr('The draft is empty')"
                                :description="tr('Look for an article above and add it to your order.')"
                            />
                            <ul v-else class="grid gap-6">
                                <li v-for="group in lineGroups" :key="group.key" class="grid gap-3">
                                    <div class="flex items-center gap-3">
                                        <div class="min-w-0">
                                            <p class="font-semibold wrap-anywhere text-zinc-900">{{ group.name }}</p>
                                            <p class="text-sm text-zinc-600">{{ group.pieces }} {{ tr('pcs') }}</p>
                                            <p
                                                v-for="print in group.prints"
                                                :key="print.position"
                                                class="text-sm wrap-anywhere text-mare-800"
                                            >
                                                {{
                                                    [print.position, print.technique, print.format, print.filename]
                                                        .filter(Boolean)
                                                        .join(' · ')
                                                }}
                                            </p>
                                        </div>
                                    </div>
                                    <div class="rounded-lg border border-zinc-200 text-sm">
                                        <div
                                            class="draft-line hidden rounded-t-lg border-b border-zinc-200 bg-zinc-50 py-2 text-xs font-medium text-zinc-600 sm:grid"
                                            aria-hidden="true"
                                        >
                                            <span>{{ tr('Variant') }}</span>
                                            <span>{{ tr('Quantity') }}</span>
                                            <span>{{ tr('Unit price') }}</span>
                                        </div>
                                        <ul class="divide-y divide-zinc-100">
                                            <li
                                                v-for="{ line, index } in group.members"
                                                :key="lookKey(line)"
                                                class="draft-line grid py-2.5"
                                            >
                                                <div class="flex min-w-0 items-center gap-3 max-sm:col-span-3">
                                                    <ProductThumbnail
                                                        :src="looks.get(lookKey(line))?.image ?? ''"
                                                        :name="line.name + ' ' + line.code"
                                                    />
                                                    <div class="min-w-0 wrap-anywhere">
                                                        <input
                                                            v-for="field in lineFields(line)"
                                                            :key="field.name"
                                                            type="hidden"
                                                            :name="`details[lines][${index}][${field.name}]`"
                                                            :value="field.value"
                                                        />
                                                        <p class="font-medium text-zinc-900">
                                                            {{
                                                                looks.get(lookKey(line))?.variant || 'Articolo singolo'
                                                            }}
                                                        </p>
                                                        <p class="text-xs text-zinc-600">{{ line.code }}</p>
                                                    </div>
                                                </div>
                                                <ModelInput
                                                    :id="'draft-quantity-' + index"
                                                    :name="`details[lines][${index}][quantity]`"
                                                    v-model="line.quantity"
                                                    type="number"
                                                    :label="'Quantità ' + line.code"
                                                    hide-label
                                                    suffix="pz"
                                                    min="1"
                                                    step="1"
                                                />
                                                <ModelInput
                                                    :id="'draft-price-' + index"
                                                    :name="`details[lines][${index}][price]`"
                                                    v-model="line.price"
                                                    inputmode="decimal"
                                                    :label="'Prezzo unitario ' + line.code"
                                                    hide-label
                                                    :suffix="currencySymbol"
                                                    :placeholder="tr('From price list')"
                                                />
                                                <Button
                                                    variant="secondary"
                                                    icon="trash"
                                                    class="mt-1.5"
                                                    :aria-label="'Rimuovi ' + line.code"
                                                    :title="'Rimuovi ' + line.code"
                                                    :type="enhanced ? 'button' : 'submit'"
                                                    name="action"
                                                    :value="'remove:' + index"
                                                    :disabled="stale"
                                                    @click="form.details.lines.splice(index, 1)"
                                                />
                                            </li>
                                        </ul>
                                    </div>
                                </li>
                            </ul>
                            <p v-if="form.details.lines.length" class="flex items-start gap-2 text-sm text-zinc-600">
                                <Icon name="info" size="md" class="mt-0.5 shrink-0" />
                                {{
                                    tr(
                                        'If you leave the empty price, the current price list and group discounts apply.',
                                    )
                                }}
                            </p>
                        </Card>
                    </div>
                </template>
                <template #panel-customer>
                    <div class="grid gap-6">
                        <Card
                            v-if="!draft.order_id && (allowed('customers.read') || form.details.customer_id)"
                            :title="tr('Associate an account')"
                            :description="tr('Copy a registered customer\'s data.')"
                            icon="users"
                        >
                            <div
                                v-if="form.details.customer_id"
                                class="flex flex-wrap items-center justify-between gap-2 text-sm"
                            >
                                <p>Account #{{ form.details.customer_id }}</p>
                                <Button
                                    variant="secondary"
                                    size="sm"
                                    :type="enhanced ? 'button' : 'submit'"
                                    name="action"
                                    value="detach"
                                    :disabled="stale"
                                    @click="form.details.customer_id = null"
                                    >{{ tr('Remove association') }}</Button
                                >
                            </div>
                            <div v-if="allowed('customers.read')" class="flex items-end gap-3">
                                <div class="min-w-0 grow">
                                    <ModelInput
                                        id="draft-customer-search"
                                        name="customer_search"
                                        v-model="searches.customers"
                                        :label="tr('Customer name or email')"
                                        maxlength="100"
                                        @keydown.enter.prevent="search('customers')"
                                    />
                                </div>
                                <Button
                                    variant="secondary"
                                    icon="search"
                                    :type="enhanced ? 'button' : 'submit'"
                                    name="action"
                                    value="customers"
                                    :disabled="
                                        stale ||
                                        (enhanced && (searches.customers.trim().length < 2 || loading.customers))
                                    "
                                    @click="search('customers')"
                                >
                                    {{ tr('Search') }}
                                </Button>
                            </div>
                            <ul
                                v-if="searchResults.customers.length"
                                :aria-label="tr('Customers found')"
                                class="max-h-96 divide-y divide-zinc-100 overflow-y-auto rounded-lg border border-zinc-200"
                            >
                                <li
                                    v-for="customer in searchResults.customers"
                                    :key="customer.id"
                                    class="flex items-center justify-between gap-3 px-3 py-2 text-sm"
                                >
                                    <div class="min-w-0 wrap-anywhere">
                                        <p class="font-medium text-zinc-900">
                                            {{ customer.first_name }} {{ customer.last_name }}
                                        </p>
                                        <p class="text-xs text-zinc-600">{{ customer.email }}</p>
                                    </div>
                                    <Button
                                        size="sm"
                                        variant="secondary"
                                        :type="enhanced ? 'button' : 'submit'"
                                        name="action"
                                        :value="'customer:' + customer.id"
                                        :disabled="stale || loading.customers"
                                        @click="selectCustomer(customer)"
                                        >{{ tr('Data copy') }}</Button
                                    >
                                </li>
                            </ul>
                            <p v-else-if="searchDone.customers" class="text-sm">{{ tr('No customers found.') }}</p>
                        </Card>
                        <Card :title="tr('Contact order')" icon="users">
                            <div class="grid gap-4 sm:grid-cols-2">
                                <FormSelect
                                    id="draft-customer-kind"
                                    name="details[customer][kind]"
                                    :label="tr('Type of customer')"
                                    :model-value="form.details.customer.kind"
                                    :options="[
                                        { value: 'private', label: tr('Privato', 'Individual') },
                                        { value: 'business', label: tr('Azienda', 'Business') },
                                    ]"
                                    @update:model-value="
                                        form.details.customer.kind = $event === 'business' ? 'business' : 'private'
                                    "
                                />
                                <FormSelect
                                    id="draft-language"
                                    name="details[locale]"
                                    v-model="form.details.locale"
                                    :label="tr('Customer email language')"
                                    :options="draftLanguages"
                                    :error="form.errors['details.locale'] ?? previewIssues['details.locale']?.[0]"
                                />
                            </div>
                            <Button
                                v-if="!enhanced"
                                type="submit"
                                name="action"
                                value="refresh"
                                :disabled="stale"
                                variant="secondary"
                            >
                                {{ tr('Update customer fields') }}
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
                    <div class="grid gap-6">
                        <Card
                            :title="tr('Shipping')"
                            :description="tr('Destinatario and shipping address.')"
                            icon="home"
                        >
                            <CustomerFields
                                v-model="form.details.customer.shipping"
                                name-scope="details[customer][shipping]"
                                v-bind="fields[form.details.customer.kind].shipping"
                                :errors="errors('shipping')"
                            />
                        </Card>
                        <Card :title="tr('Billing')" icon="document">
                            <label
                                v-if="form.details.customer.kind === 'private'"
                                class="flex items-center gap-2 text-sm"
                            >
                                <FormCheckbox
                                    v-model="form.details.customer.invoice_requested"
                                    name="details[customer][invoice_requested]"
                                    value="true"
                                />
                                {{ tr('The customer requires the invoice') }}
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
                    <div class="grid gap-6">
                        <Card
                            :title="tr('Shipping')"
                            :description="'Costo ' + priceLabel + '. Se vuoto, vale quello del metodo.'"
                            icon="home"
                        >
                            <div class="grid gap-4 sm:grid-cols-2">
                                <FormSelect
                                    id="draft-shipping"
                                    name="details[shipping_id]"
                                    :label="tr('Delivery method')"
                                    :model-value="String(form.details.shipping_id)"
                                    :options="methodOptions(form.details.shipping_id, shippingKinds)"
                                    @update:model-value="changeShipping"
                                />
                                <ModelInput
                                    id="draft-shipping-fee"
                                    name="details[shipping_fee]"
                                    v-model="form.details.shipping_fee"
                                    :label="tr('Cost of delivery')"
                                    :suffix="currencySymbol"
                                    :placeholder="freeShipping ? tr('Free') : tr('From method')"
                                    :readonly="enhanced && freeShipping"
                                    inputmode="decimal"
                                />
                            </div>
                        </Card>
                        <Card
                            :title="tr('Payment')"
                            :description="'Commissione ' + priceLabel + '. Se vuota, vale quella del metodo.'"
                            icon="card"
                        >
                            <div class="grid gap-4 sm:grid-cols-2">
                                <FormSelect
                                    id="draft-payment"
                                    name="details[payment_id]"
                                    :label="tr('Method of payment')"
                                    :model-value="String(form.details.payment_id)"
                                    :options="
                                        methodOptions(form.details.payment_id, ['bank_transfer', 'cash_on_delivery'])
                                    "
                                    @update:model-value="form.details.payment_id = Number($event ?? 0)"
                                />
                                <ModelInput
                                    id="draft-payment-fee"
                                    name="details[payment_fee]"
                                    v-model="form.details.payment_fee"
                                    :label="tr('Fee')"
                                    :suffix="currencySymbol"
                                    :placeholder="tr('From method')"
                                    inputmode="decimal"
                                />
                            </div>
                        </Card>
                        <Card :title="tr('Coupons')" icon="tag">
                            <div class="max-w-xl">
                                <ModelInput
                                    id="draft-coupon"
                                    name="details[coupon_code]"
                                    v-model="form.details.coupon_code"
                                    :label="tr('Coupons')"
                                    :disabled="!!draft.order_id"
                                    :hint="draft.order_id ? tr('The order coupon cannot be changed.') : undefined"
                                    maxlength="40"
                                />
                            </div>
                        </Card>
                    </div>
                </template>
            </Tabs>
        </form>

        <template #aside>
            <Card :title="tr('Summary')" icon="checklist">
                <ul class="-mx-2 grid gap-1">
                    <li v-for="item in sections" :key="item.id">
                        <button
                            type="button"
                            :disabled="!enhanced"
                            :aria-current="section === item.id ? 'true' : undefined"
                            class="flex w-full items-start gap-3 rounded-lg px-2 py-2 text-left text-sm transition-colors enabled:hover:bg-zinc-50 focus-visible:outline-2 focus-visible:outline-mare-600 aria-[current=true]:bg-mare-500/10"
                            @click="section = item.id"
                        >
                            <span
                                class="mt-0.5 grid size-5 shrink-0 place-items-center rounded-full"
                                :class="
                                    item.indicator
                                        ? 'bg-corallo-200 text-corallo-900'
                                        : item.done
                                          ? 'bg-mare-600 text-white'
                                          : 'bg-zinc-100 text-zinc-500 ring-1 ring-zinc-300 ring-inset'
                                "
                            >
                                <Icon
                                    v-if="item.indicator || item.done"
                                    :name="item.indicator ? 'warning' : 'check'"
                                    size="sm"
                                />
                            </span>
                            <span class="grid min-w-0">
                                <span class="font-medium text-zinc-900">{{ item.label }}</span>
                                <span class="wrap-anywhere text-zinc-600">{{
                                    item.indicator ? tr('Contains errors') : item.summary
                                }}</span>
                            </span>
                        </button>
                    </li>
                </ul>
                <div class="grid gap-2 border-t border-zinc-100 pt-4">
                    <Alert v-if="stale" tone="warning">
                        {{ tr('The draft has changed.') }}
                        <a :href="path" class="font-semibold underline">{{ tr('Reopen the draft') }}</a>
                    </Alert>
                    <Button
                        form="order-draft"
                        type="submit"
                        name="review"
                        value="true"
                        :disabled="stale || form.processing"
                    >
                        {{ tr('Save and verify') }}
                    </Button>
                    <Button form="order-draft" type="submit" variant="secondary" :disabled="stale || form.processing">
                        {{ tr('Save the draft') }}
                    </Button>
                    <p class="text-xs text-zinc-600">
                        {{ tr('The verification calculates totals, discounts and availability.') }}
                    </p>
                </div>
                <Button
                    v-if="enhanced && !stale"
                    variant="danger-text"
                    class="justify-self-center"
                    :disabled="deletion.processing || form.processing"
                    @click="remove"
                >
                    {{ tr('Delete draft') }}
                </Button>
                <details v-else-if="!stale" class="grid gap-2 text-sm">
                    <summary class="cursor-pointer">{{ tr('Delete draft') }}</summary>
                    <form :action="path" method="post" class="mt-2 grid gap-2">
                        <input type="hidden" name="_method" value="DELETE" />
                        <input type="hidden" name="_token" :value="csrfToken" />
                        <input type="hidden" name="revision" :value="draft.revision" />
                        <label class="flex items-start gap-2">
                            <FormCheckbox name="confirm" value="true" required />
                            {{ tr('I confirm the elimination of the draft') }}
                        </label>
                        <Button type="submit" variant="danger">{{ tr('Delete permanently') }}</Button>
                    </form>
                </details>
                <Alert v-for="(message, field) in deletion.errors" :key="field" tone="error">
                    {{ message }}
                </Alert>
            </Card>
        </template>
    </EditorLayout>
    <EditorLayout v-else>
        <Card :title="tr('Items')" icon="cart">
            <OrderItems :snapshot="review.snapshot" :line-ids="null" />
            <OrderTotals
                :snapshot="review.snapshot"
                class="w-full border-t border-zinc-200 pt-4 sm:ml-auto sm:max-w-xs"
            />
        </Card>
        <Card
            v-if="changedPrices.length"
            :title="tr('Prices other than the price list')"
            :description="tr('Check that the differences are desired.')"
            icon="tag"
        >
            <ul class="divide-y divide-zinc-100 text-sm">
                <li
                    v-for="line in changedPrices"
                    :key="line.id"
                    class="flex flex-wrap justify-between gap-x-4 py-2 first:pt-0 last:pb-0"
                >
                    <span class="font-medium wrap-anywhere text-zinc-900">{{ line.code }}</span>
                    <span class="tabular-nums">
                        {{ money(line.unit_cents) }}
                        <span class="text-zinc-600"
                            >{{ tr('· list') }} {{ money(review.cataloguePrices[line.id]!) }}</span
                        >
                    </span>
                </li>
            </ul>
        </Card>
        <OrderParties :snapshot="review.snapshot" show-group>
            <template v-if="review.snapshot.locale" #customer>
                <p class="border-t border-zinc-100 pt-3 text-sm">
                    {{ tr('Customer email language') }} ·
                    {{ languageNames[review.snapshot.locale] }}
                </p>
            </template>
        </OrderParties>
        <Card :title="tr('Payment')" icon="card">
            <p class="text-sm font-semibold text-zinc-900">{{ review.snapshot.payment.name }}</p>
            <BankCoordinates
                v-if="review.snapshot.totals.gross !== '0' && review.snapshot.payment.bank"
                :bank="review.snapshot.payment.bank"
            />
            <p
                v-if="review.snapshot.totals.gross !== '0' && review.snapshot.payment.instructions"
                class="text-sm whitespace-pre-line"
            >
                {{ review.snapshot.payment.instructions }}
            </p>
        </Card>
        <template #aside>
            <Card :title="draft.order_id ? tr('Confirmed revision') : tr('Confirm order')" icon="check">
                <p class="flex items-baseline justify-between gap-3 text-sm">
                    <span class="text-zinc-600">{{ tr('Total') }}</span>
                    <strong class="text-xl tabular-nums">{{ money(review.snapshot.totals.gross) }}</strong>
                </p>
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
                        :label="tr('Reason or origin of the order')"
                        :hint="tr('Stay in the commercial history.')"
                        maxlength="1000"
                        required
                        :error="publicationErrors.reason"
                    />
                    <label v-if="receiptEnabled" class="flex items-center gap-2 text-sm">
                        <FormCheckbox v-model="publish.email" name="email" value="true" />
                        {{ tr('Send the summary to the customer') }}
                    </label>
                    <label class="flex items-center gap-2 text-sm">
                        <FormCheckbox v-model="publish.confirm" name="confirm" value="true" required />
                        {{ tr('I confirm the quote and update of the case') }}
                    </label>
                    <Alert v-for="(message, field) in publicationErrors" :key="field" tone="error">
                        {{ message }}
                    </Alert>
                    <Button type="submit" :disabled="publish.processing || (enhanced && !publish.confirm)">
                        {{ draft.order_id ? tr('Confirmed revision') : tr('Confirm order') }}
                    </Button>
                </form>
            </Card>
        </template>
    </EditorLayout>
    <DraftConfigurator
        v-if="configureItem && page.props.configuratorViews"
        :extension="page.props.configuratorViews"
        :path="path"
        :item="configureItem"
        :revision="form.revision"
        :details="form.details"
        :country="country"
        :csrf-token="csrfToken"
        @close="configureItem = undefined"
    />
</template>

<style scoped>
.draft-line {
    gap: 0.5rem 0.75rem;
    padding-inline: 0.75rem;
    align-items: center;
    grid-template-columns: 1fr 1fr 2.5rem;
}

@media (width >= 40rem) {
    .draft-line {
        grid-template-columns: minmax(0, 1fr) 7rem 10rem 2.5rem;
    }
}
</style>
