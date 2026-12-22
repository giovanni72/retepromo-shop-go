<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { usePage } from '@inertiajs/vue3';

import { useAdminPermissions } from '../../composables/adminPermissions';
import Button from '../Button.vue';
import Tooltip from '../Tooltip.vue';

const tr = useInterfaceLanguage(messagesIT);
defineProps<{ id: number; iconOnly?: boolean }>();
const page = usePage();
const allowed = useAdminPermissions();
</script>

<template>
    <form
        v-if="allowed('customers.impersonate') && page.props.adminCsrfToken"
        :action="`/admin/catalog/customers/${id}/impersonate`"
        method="post"
        target="_blank"
        rel="noopener"
    >
        <input type="hidden" name="_token" :value="page.props.adminCsrfToken" />
        <Tooltip v-if="iconOnly" v-slot="{ describedBy }" :text="tr('Sign in as customer')" align="end">
            <Button
                type="submit"
                variant="secondary"
                size="sm"
                icon="login"
                :aria-label="tr('Sign in as customer')"
                :aria-describedby="describedBy"
            />
        </Tooltip>
        <Button
            v-else
            type="submit"
            icon="login"
            class="whitespace-nowrap"
            :title="tr('Opens the store in a new tab and replaces the customer session in this browser.')"
        >
            {{ tr('Sign in as customer') }}
        </Button>
    </form>
</template>
