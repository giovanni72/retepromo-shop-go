<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';

import { Link } from '@inertiajs/vue3';
import { computed } from 'vue';

import ButtonLink from '../../components/ButtonLink.vue';
import Card from '../../components/Card.vue';
import AccountPage from '../../components/customer/AccountPage.vue';
import EmptyState from '../../components/EmptyState.vue';
import OrderFilters, { type OrderCounts } from '../../components/orders/OrderFilters.vue';
import OrderList, { type OrderSummary } from '../../components/orders/OrderList.vue';
import { addressLines, billingLines } from '../../composables/customerSummary';
import { useStoreLanguage } from '../../composables/storeLanguage';
import type { CustomerType } from '../../types/customer-fields';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    profile: { firstName: string; lastName: string; email: string; phone: string | null; type: CustomerType };
    orders: OrderSummary[];
    orderCounts: OrderCounts;
    address: { label: string; values: Record<string, string> } | null;
    addressCount: number;
    billing: Record<string, string> | null;
    csrfToken: string;
}>();
const { path } = useStoreLanguage();
const fullName = computed(() => [props.profile.firstName, props.profile.lastName].filter(Boolean).join(' '));
const title = computed(() =>
    props.profile.firstName ? tr('Hello :value0', { value0: props.profile.firstName }) : tr('My account'),
);
const action = 'text-sm font-medium whitespace-nowrap text-brand-800 hover:underline';
</script>

<template>
    <AccountPage
        section="overview"
        :title="title"
        :description="tr('Your orders and details, all in one place.')"
        :csrf-token="csrfToken"
    >
        <OrderFilters :counts="orderCounts" />
        <Card :title="tr('Recent orders')" icon="box">
            <template v-if="orders.length" #actions>
                <Link :href="path('/account/orders')" :class="action">{{ tr('View all') }}</Link>
            </template>
            <OrderList v-if="orders.length" :orders="orders" />
            <EmptyState
                v-else
                icon="cart"
                :title="tr('You haven’t placed any orders yet.')"
                :description="tr('Once you order, you’ll find them here.')"
            >
                <ButtonLink :href="path('/products')">{{ tr('Browse the catalog') }}</ButtonLink>
            </EmptyState>
        </Card>
        <div class="grid gap-6 md:grid-cols-2">
            <Card :title="tr('My details')" icon="users" class="md:col-span-2">
                <template #actions>
                    <Link :href="path('/account/profile')" :class="action" :aria-label="tr('Edit my details')">{{
                        tr('Edit')
                    }}</Link>
                </template>
                <dl class="grid gap-4 text-sm sm:grid-cols-2">
                    <div v-if="fullName">
                        <dt class="text-zinc-600">{{ tr('Full name') }}</dt>
                        <dd class="font-medium wrap-anywhere text-zinc-900">{{ fullName }}</dd>
                    </div>
                    <div>
                        <dt class="text-zinc-600">{{ tr('Email', 'Email') }}</dt>
                        <dd class="font-medium wrap-anywhere text-zinc-900">{{ profile.email }}</dd>
                    </div>
                    <div v-if="profile.phone">
                        <dt class="text-zinc-600">{{ tr('Phone') }}</dt>
                        <dd class="font-medium text-zinc-900">{{ profile.phone }}</dd>
                    </div>
                    <div>
                        <dt class="text-zinc-600">{{ tr('Customer type') }}</dt>
                        <dd class="font-medium text-zinc-900">
                            {{ profile.type === 'business' ? tr('Business') : tr('Individual') }}
                        </dd>
                    </div>
                </dl>
            </Card>
            <Card :title="tr('Shipping address')" icon="home">
                <template v-if="address" #actions>
                    <Link :href="path('/account/addresses')" :class="action">{{
                        addressCount > 1 ? tr('View all (:value0)', { value0: addressCount }) : tr('Manage')
                    }}</Link>
                </template>
                <div v-if="address" class="grid gap-0.5 text-sm">
                    <p class="font-semibold wrap-anywhere text-zinc-900">{{ address.label }}</p>
                    <p v-for="line in addressLines(address.values)" :key="line" class="wrap-anywhere">{{ line }}</p>
                </div>
                <template v-else>
                    <p class="text-sm text-zinc-600">
                        {{ tr('Save an address to check out faster next time.') }}
                    </p>
                    <ButtonLink :href="path('/account/addresses/create')" variant="secondary" class="w-fit">{{
                        tr('Add address')
                    }}</ButtonLink>
                </template>
            </Card>
            <Card :title="tr('Billing')" icon="document">
                <template v-if="billing" #actions>
                    <Link :href="path('/account/billing')" :class="action" :aria-label="tr('Edit billing details')">{{
                        tr('Edit')
                    }}</Link>
                </template>
                <div v-if="billing" class="grid gap-0.5 text-sm">
                    <p
                        v-for="(line, index) in billingLines(billing)"
                        :key="line"
                        class="wrap-anywhere"
                        :class="{ 'font-semibold text-zinc-900': !index }"
                    >
                        {{ line }}
                    </p>
                </div>
                <template v-else>
                    <p class="text-sm text-zinc-600">
                        {{ tr('Add your billing details and we’ll use them for future orders.') }}
                    </p>
                    <ButtonLink :href="path('/account/billing')" variant="secondary" class="w-fit">{{
                        tr('Add details')
                    }}</ButtonLink>
                </template>
            </Card>
        </div>
    </AccountPage>
</template>
