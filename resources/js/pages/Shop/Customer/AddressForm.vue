<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/shop.json';

import { Link } from '@inertiajs/vue3';
import { computed } from 'vue';

import AccountPage from '../../../components/customer/AccountPage.vue';
import AddressEditor from '../../../components/customer/AddressEditor.vue';
import Icon from '../../../components/Icon.vue';
import type { CustomerFieldSettings } from '../../../types/customer-fields';
import { recipientFirst } from '../../../composables/customerSummary';
import { useStoreLanguage } from '../../../composables/storeLanguage';

const tr = useInterfaceLanguage(messagesIT);
const { path } = useStoreLanguage();

const props = defineProps<{
    address: { id: number; revision: number; label: string; isDefault: boolean };
    values: Record<string, string>;
    fieldSettings: CustomerFieldSettings;
    fromCheckout: boolean;
    csrfToken: string;
    draft: { revision: number | null; label: string; isDefault: boolean };
}>();
const title = computed(() => (props.address.id ? tr('Edit address') : tr('New address')));
</script>

<template>
    <AccountPage section="addresses" :title="title" :csrf-token="csrfToken">
        <template #actions>
            <Link
                :href="path(fromCheckout ? '/checkout' : '/account/addresses')"
                class="flex w-fit items-center gap-1.5 text-sm font-medium text-brand-800 hover:underline"
            >
                <Icon name="arrow-left" size="sm" />
                {{ fromCheckout ? tr('Back to checkout') : tr('Back to addresses') }}
            </Link>
        </template>
        <AddressEditor
            class="w-full max-w-2xl"
            v-bind="{ address, values, csrfToken, draft }"
            :field-settings="recipientFirst(fieldSettings)"
            :base-path="path(fromCheckout ? '/account/addresses?checkout=1' : '/account/addresses')"
        />
    </AccountPage>
</template>
