<script setup lang="ts">
import returnTexts from '../../../translations/ui/returns.json';

import { computed, ref, watch } from 'vue';
import { Link } from '@inertiajs/vue3';
import { useAdminPermissions } from '../../composables/adminPermissions';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import { useRegionalFormat } from '../../composables/regionalFormat';
import messagesIT from '../../../translations/ui/adminPanel.json';
import type { PurchaseCheck, Finding, Options } from '../../types/purchases';
import { jsonRequest } from '../../types/requests';
import Alert from '../Alert.vue';
import Button from '../Button.vue';
import PurchaseStatus from '../dashboard/PurchaseStatus.vue';
import CartSimulator from './CartSimulator.vue';
const rt = useInterfaceLanguage(returnTexts);
const tr = useInterfaceLanguage(messagesIT);
const can = useAdminPermissions();
const props = defineProps<{ check: PurchaseCheck; options?: Options }>();
const report = ref(props.check);
watch(
    () => props.check,
    (value) => (report.value = value),
);
const details = computed(() => report.value.details);
const busy = ref(false);
const failed = ref(false);
async function run() {
    if (busy.value) return;
    busy.value = true;
    failed.value = false;
    try {
        report.value = await jsonRequest<PurchaseCheck>('/admin/diagnostics/purchases', 'post', {});
    } catch {
        failed.value = true;
    } finally {
        busy.value = false;
    }
}
const links = {
    information: can('pages.read') && '/admin/content/pages',
    returns: can('returns.settings') && '/admin/settings?section=returns',
    general: can('settings.read') && '/admin/settings?section=general',
    products: can('products.read') && '/admin/catalog/products',
    taxes: can('taxes.read') && '/admin/settings/taxes',
    fiscal: can('taxes.read') && '/admin/settings?section=taxes',
    checkout: can('settings.read') && '/admin/settings?section=checkout',
    shipping: can('shipping.read') && '/admin/settings/shipping',
    payments: can('payment_methods.read') && '/admin/settings/payments',
    smtp: can('email.read') && '/admin/settings/email?view=transport',
    mail: can('email.read') && '/admin/settings/email',
    log: can('email.read') && '/admin/settings/email?view=log',
    groups: can('groups.read') && '/admin/catalog/customer-groups',
    fields: can('registration.read') && '/admin/settings/customer-fields',
};
const titles = [
    tr('Storefront and business information'),
    tr('Catalogue and availability'),
    tr('Prices and VAT'),
    tr('Shipping and payments'),
    tr('Customers and checkout'),
    tr('Email and communications'),
];
const labels: Record<string, { group: number; link: keyof typeof links; title: string; fix?: string }> = {
    information: { group: 0, link: 'information', title: tr('Essential information'), fix: tr('Store pages') },
    access: {
        group: 0,
        link: 'general',
        title: tr('Public storefront'),
        fix: tr('Maintenance closes the store to customers. Disable it when ready.'),
    },
    returns: {
        group: 4,
        link: 'returns',
        title: rt('Return instructions'),
        fix: 'Completa indirizzo e istruzioni di rientro nelle impostazioni del post-vendita.',
    },
    identity: {
        group: 0,
        link: 'general',
        title: tr('Store name, legal name and contact email'),
        fix: tr('Complete the business details so customers can identify and contact you.'),
    },
    phone: {
        group: 0,
        link: 'general',
        title: tr('Contact phone'),
        fix: tr('Add a phone number for customers who need assistance.'),
    },
    origin: {
        group: 0,
        link: 'general',
        title: tr('Public store URL'),
        fix: tr('Ask the administrator to fix the public URL for email and payment links.'),
    },
    language: {
        group: 0,
        link: 'general',
        title: tr('Main storefront language'),
        fix: tr('Enable the main language for visitors.'),
    },
    logo: { group: 0, link: 'general', title: tr('You can add a store logo.') },
    visible: {
        group: 1,
        link: 'products',
        title: tr('Visible / published products'),
        fix: tr('Check categories, brands, active variants and tax classes for hidden products.'),
    },
    stock: {
        group: 1,
        link: 'products',
        title: tr('Purchasable / visible products'),
        fix: tr('Publish a product or check stock against minimums and pack sizes, including variants.'),
    },
    taxes: {
        group: 2,
        link: 'taxes',
        title: tr('Active classes with valid rates'),
        fix: tr('Enable a class and its rate to make products visible.'),
    },
    currency: {
        group: 2,
        link: 'fiscal',
        title: tr('Currency and price entry'),
        fix: tr('Check the currency and how VAT is entered.'),
    },
    fees: {
        group: 2,
        link: 'fiscal',
        title: tr('Methods with missing or inactive tax classes'),
        fix: tr('Assign valid tax classes to shipping and payment fees to make them available.'),
    },
    pricing: { group: 2, link: 'groups', title: tr('Groups with quantity pricing / products on promotion') },
    coverage: {
        group: 3,
        link: 'checkout',
        title: tr('Countries with both methods / enabled'),
        fix: tr('Enable a country with both delivery and payment.'),
    },
    shipping: {
        group: 3,
        link: 'shipping',
        title: tr('Delivery coverage'),
        fix: tr('Orders to these countries need a carrier or pickup.'),
    },
    payments: {
        group: 3,
        link: 'payments',
        title: tr('Payment coverage'),
        fix: tr('Enable a compatible payment for these destinations.'),
    },
    bank: {
        group: 3,
        link: 'payments',
        title: tr('Transfers with invalid bank details'),
        fix: tr('Fix the beneficiary and IBAN to offer bank transfers.'),
    },
    gateway: {
        group: 3,
        link: 'payments',
        title: tr('Unavailable online methods'),
        fix: tr('Check provider availability, currency and return URL.'),
    },
    guest: { group: 4, link: 'checkout', title: tr('Guest checkout enabled') },
    account: { group: 4, link: 'checkout', title: tr('Guests need an account to order.') },
    registration: { group: 4, link: 'fields', title: tr('Registration mode') },
    confirmation: {
        group: 4,
        link: 'smtp',
        title: tr('Registration mode'),
        fix: tr('New accounts cannot confirm their email. Check SMTP and the public URL.'),
    },
    newCustomers: {
        group: 4,
        link: 'smtp',
        title: tr('Registration mode'),
        fix: tr('Only existing accounts can buy. Fix confirmation emails or allow guests.'),
    },
    private: { group: 4, link: 'fields', title: tr('Required fields for individuals') },
    business: { group: 4, link: 'fields', title: tr('Required fields for businesses') },
    transport: {
        group: 5,
        link: 'smtp',
        title: tr('Sender and SMTP transport'),
        fix: tr('Enable SMTP and verify the sender before relying on order emails.'),
    },
    test: {
        group: 5,
        link: 'smtp',
        title: tr('Test accepted for the current configuration'),
        fix: tr('Send a test from email settings and check the inbox.'),
    },
    receipt: {
        group: 5,
        link: 'mail',
        title: tr('Order confirmation to the customer'),
        fix: tr('Enable receipts to send the order summary to customers.'),
    },
    staff: { group: 5, link: 'mail', title: tr('Staff alerts') },
    paymentMail: { group: 5, link: 'mail', title: tr('Payment notifications') },
    shipment: { group: 5, link: 'mail', title: tr('Shipment or pickup ready') },
    delivery: { group: 5, link: 'mail', title: tr('Delivery or collection') },
    paused: {
        group: 5,
        link: 'smtp',
        title: tr('Email delivery paused'),
        fix: tr('Enable SMTP and verify the sender before relying on order emails.'),
    },
    queue: {
        group: 5,
        link: 'log',
        title: tr('Pending / failed messages'),
        fix: tr('Check paused or failed sends in the email log.'),
    },
    samples: {
        group: 3,
        link: 'payments',
        title: tr('Purchasable carts / tested'),
        fix: tr('Some sample carts cannot be ordered. Compare delivery costs and payment minimums below.'),
    },
    partial: { group: 3, link: 'checkout', title: tr('Test limit reached. Use the simulator for other cases.') },
};
const failures = {
    shipping: tr('Choose a compatible delivery method.'),
    item: tr('Check quantity and availability.'),
    payment: tr('Check payment minimums and compatibility with this cart.'),
};
const severity = { blocked: 0, limited: 1, info: 2, ok: 3 };
const groups = computed(() =>
    titles
        .map((title, i) => {
            const items = (details.value?.findings ?? [])
                .filter((f) => labels[f.code]?.group === i)
                .map((f) => ({ ...f, ...labels[f.code], href: links[labels[f.code].link] }))
                .sort((a, b) => severity[a.level] - severity[b.level]);
            return {
                title,
                items,
                issues: items.filter((f) => severity[f.level] < 2).length,
                rank: severity[items[0]?.level ?? 'ok'],
            };
        })
        .sort((a, b) => a.rank - b.rank),
);
const modes: Record<string, string> = {
    immediate: tr('Immediate access'),
    session: tr('Session'),
    confirmation: tr('Email confirmation'),
};
function detail(f: Finding) {
    if (f.code === 'currency')
        return [details.value?.currency, f.detail === 'inclusive' ? tr('VAT included') : tr('VAT excluded')].join(
            ' · ',
        );
    if (f.code === 'registration') return modes[f.detail ?? ''];
    return f.detail;
}
const probes = {
    zero: tr('Zero goods value'),
    shipping: tr('Goods including VAT'),
    minimum: tr('Goods plus shipping'),
    gateway: tr('Provider total'),
};
const formats = useRegionalFormat();
const money = (value: string) => formats.money(value, details.value?.currency);
</script>
<template>
    <div class="grid min-w-0 gap-4 text-sm">
        <PurchaseStatus :check="report">
            <Button icon="refresh" :disabled="busy" @click="run">{{
                busy ? tr('Check in progress…') : report.checked_at ? tr('Repeat controls') : tr('Run full check')
            }}</Button>
        </PurchaseStatus>
        <Alert v-if="failed" tone="error">{{
            tr('Unsuccessful verification. The results of the last completed verification are visible.')
        }}</Alert>
        <Alert v-if="report.stale && report.checked_at" tone="warning">{{
            tr('The last report is incomplete or out of date. Run the check again.')
        }}</Alert>
        <p class="text-zinc-600">
            {{ tr('Check real products and simulate checkout without orders, charges or emails.') }}
        </p>
        <div :key="report.checked_at ?? 'initial'" class="surface-frame min-w-0 divide-y divide-zinc-100">
            <details v-for="group in groups" :key="group.title" :open="group.issues > 0" class="px-5">
                <summary class="cursor-pointer py-3.5 font-semibold">
                    <span
                        class="float-right rounded-md px-2 py-0.5 text-xs"
                        :class="
                            group.rank === 0
                                ? 'bg-red-100 text-red-800'
                                : group.issues
                                  ? 'bg-sabbia-200 text-sabbia-900'
                                  : group.items.length
                                    ? 'bg-mare-500/10 text-mare-800'
                                    : 'text-zinc-500'
                        "
                    >
                        {{ group.issues ? group.issues + ' · ' + tr('To review') : group.items.length ? 'OK' : '—' }}
                    </span>
                    {{ group.title }}
                </summary>
                <ul v-if="group.items.length" class="mb-3 divide-y divide-zinc-100">
                    <li v-for="f in group.items" :key="f.code" class="flex flex-wrap items-baseline gap-2 py-3">
                        <span
                            class="rounded px-2 py-0.5 text-xs font-medium"
                            :class="
                                f.level === 'blocked'
                                    ? 'bg-red-100 text-red-800'
                                    : f.level === 'limited'
                                      ? 'bg-sabbia-200 text-sabbia-900'
                                      : f.level === 'ok'
                                        ? 'text-mare-800'
                                        : 'text-zinc-500'
                            "
                            >{{
                                f.level === 'ok'
                                    ? 'OK'
                                    : f.level === 'info'
                                      ? group.title === titles[5]
                                          ? tr('Off')
                                          : tr('Suggestions')
                                      : f.level === 'blocked'
                                        ? tr('Sales blocked')
                                        : tr('To review')
                            }}</span
                        >
                        <div class="min-w-40 flex-1">
                            <p class="font-medium">
                                {{ f.title }}
                                <span v-if="detail(f)" class="ml-1 font-normal text-zinc-600">{{ detail(f) }}</span>
                            </p>
                            <p v-if="severity[f.level] < 2" class="mt-1 text-zinc-600">{{ f.fix }}</p>
                        </div>
                        <Link
                            v-if="f.href && f.level !== 'ok'"
                            :href="f.href"
                            class="text-xs font-semibold text-mare-800 hover:underline"
                            >{{ tr('Open settings') }}<span class="sr-only"> {{ f.title }}</span></Link
                        >
                    </li>
                </ul>
                <p v-else class="pb-4 text-zinc-600">{{ tr('No checks yet') }}</p>
            </details>
        </div>
        <details
            v-if="details?.samples?.length"
            class="surface-frame min-w-0 p-5"
            :open="details.samples.some((row) => !row.total)"
        >
            <summary class="cursor-pointer font-semibold">
                {{ tr('Sample carts') }} · {{ details.samples.length }}
            </summary>
            <p class="my-3 text-zinc-600">
                {{
                    tr(
                        'Real catalogue prices. One row per delivery option. The total uses the first available payment.',
                    )
                }}
            </p>
            <div class="overflow-x-auto">
                <table class="w-full text-left text-xs tabular-nums">
                    <thead>
                        <tr>
                            <th
                                v-for="label in [
                                    tr('Country'),
                                    tr('Product'),
                                    tr('Goods including VAT'),
                                    tr('Shipping'),
                                    tr('Available payments'),
                                    tr('Total'),
                                ]"
                                :key="label"
                                class="px-2 py-3"
                            >
                                {{ label }}
                            </th>
                        </tr>
                    </thead>
                    <tbody>
                        <tr
                            v-for="(row, i) in details.samples"
                            :key="i"
                            class="border-t border-zinc-100"
                            :class="!row.total && 'bg-sabbia-200/30'"
                        >
                            <td>{{ row.country }}</td>
                            <td class="px-2 py-3">
                                {{ row.quantity }} × {{ row.code }}
                                <span v-if="row.variant"> · {{ tr('Variant') }}</span
                                ><span v-if="row.promotion"> · {{ tr('Promotion') }}</span>
                            </td>
                            <td>{{ money(row.goods) }}</td>
                            <td class="px-2">{{ row.shipping ? row.shipping + ' · ' + money(row.fee) : '—' }}</td>
                            <td>{{ row.payments?.join(', ') || '—' }}</td>
                            <td class="px-2 font-semibold">
                                {{
                                    row.total
                                        ? money(row.total.gross)
                                        : row.failure
                                          ? failures[row.failure]
                                          : tr('Purchase unavailable')
                                }}
                            </td>
                        </tr>
                    </tbody>
                </table>
            </div>
        </details>
        <details v-if="details?.probes?.length" class="surface-frame min-w-0 p-5">
            <summary class="cursor-pointer font-semibold">
                {{ tr('Threshold tests') }} · {{ details.probes.length }}
            </summary>
            <p class="my-3 text-zinc-600">
                {{ tr('Synthetic amounts are separate from real carts. A refusal below a minimum is expected.') }}
            </p>
            <div class="overflow-x-auto">
                <table class="w-full text-left text-xs tabular-nums">
                    <thead>
                        <tr>
                            <th
                                v-for="label in [
                                    tr('Country'),
                                    tr('Method tested'),
                                    tr('Test basis'),
                                    tr('Fee including VAT'),
                                    tr('Result'),
                                ]"
                                :key="label"
                                class="py-2"
                            >
                                {{ label }}
                            </th>
                        </tr>
                    </thead>
                    <tbody>
                        <tr v-for="(row, i) in details.probes" :key="i" class="border-t border-zinc-100">
                            <td>{{ row.country }}</td>
                            <td class="py-2 pr-3">{{ row.method }}</td>
                            <td class="pr-3">{{ probes[row.kind] }} · {{ money(row.amount) }}</td>
                            <td>
                                {{
                                    row.kind === 'gateway' || (!row.allowed && row.kind !== 'zero')
                                        ? '—'
                                        : money(row.fee)
                                }}
                            </td>
                            <td>{{ row.allowed ? 'OK' : tr('Not applicable') }}</td>
                        </tr>
                    </tbody>
                </table>
            </div>
        </details>
        <CartSimulator v-if="options" :options="options" />
        <p class="text-xs text-zinc-500">{{ tr('No provider is charged. Prices and methods are checked locally.') }}</p>
    </div>
</template>
