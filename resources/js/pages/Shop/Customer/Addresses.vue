<script setup lang="ts">
import { Link, usePage } from '@inertiajs/vue3';

import Alert from '../../../components/Alert.vue';
import Badge from '../../../components/Badge.vue';
import AuthForm from '../../../components/AuthForm.vue';
import Button from '../../../components/Button.vue';
import ButtonLink from '../../../components/ButtonLink.vue';
import AccountPage from '../../../components/customer/AccountPage.vue';
import EmptyState from '../../../components/EmptyState.vue';
import AddressRemoval from '../../../components/customer/AddressRemoval.vue';
import { addressLines } from '../../../composables/customerSummary';
import { useStoreLanguage } from '../../../composables/storeLanguage';

const { path, text } = useStoreLanguage();

defineProps<{
    addresses: { id: number; revision: number; label: string; isDefault: boolean; values: Record<string, string> }[];
    limit: number;
    csrfToken: string;
    cartRevision: number | null;
    mergePending: boolean;
}>();
const page = usePage();
</script>

<template>
    <AccountPage
        section="addresses"
        :title="text('Indirizzi di spedizione', 'Shipping addresses')"
        :description="text('Salvali una volta e sceglili nel checkout.', 'Save them once and pick them at checkout.')"
        :csrf-token="csrfToken"
    >
        <template v-if="addresses.length && addresses.length < limit" #actions>
            <ButtonLink :href="path('/account/addresses/create')" icon="plus">{{
                text('Nuovo indirizzo', 'New address')
            }}</ButtonLink>
        </template>
        <Alert
            v-if="page.props.errors?.cart || page.props.errors?.address || page.props.errors?.revision"
            tone="error"
            >{{ page.props.errors.cart || page.props.errors.address || page.props.errors.revision }}</Alert
        >
        <Alert v-if="mergePending" tone="warning">
            {{
                text(
                    'Unisci i carrelli per usare un indirizzo nel checkout.',
                    'Merge the carts to use an address at checkout.',
                )
            }}
            <Link :href="path('/cart#unione-carrelli')" class="w-fit font-semibold underline">
                {{ text('Completa l’unione dei carrelli', 'Resolve the cart merge') }}
            </Link>
        </Alert>
        <EmptyState
            v-if="!addresses.length"
            icon="home"
            :title="text('Non hai ancora salvato indirizzi.', 'You haven’t saved any addresses yet.')"
            :description="
                text(
                    'Salva un indirizzo per completare più in fretta i prossimi ordini.',
                    'Save an address to check out faster next time.',
                )
            "
        >
            <ButtonLink :href="path('/account/addresses/create')">{{
                text('Aggiungi indirizzo', 'Add address')
            }}</ButtonLink>
        </EmptyState>
        <ul v-else class="grid gap-4 md:grid-cols-2">
            <li v-for="address in addresses" :key="address.id" class="surface-frame flex flex-col gap-4 p-5">
                <div class="grid gap-0.5 text-sm">
                    <div class="mb-1 flex flex-wrap items-center gap-2">
                        <h2 class="text-base font-semibold wrap-anywhere text-zinc-900">{{ address.label }}</h2>
                        <Badge v-if="address.isDefault">{{ text('Predefinito', 'Default') }}</Badge>
                    </div>
                    <p v-for="line in addressLines(address.values)" :key="line" class="wrap-anywhere">{{ line }}</p>
                </div>
                <div class="mt-auto flex flex-wrap items-start gap-x-4 gap-y-3 border-t border-zinc-100 pt-4">
                    <AuthForm
                        v-if="cartRevision !== null"
                        :action="path(`/account/addresses/${address.id}/use`)"
                        :csrf-token="csrfToken"
                        class="w-full"
                        v-slot="{ processing }"
                    >
                        <input type="hidden" name="cart_revision" :value="cartRevision" />
                        <Button
                            type="submit"
                            variant="secondary"
                            class="w-full"
                            :disabled="processing"
                            :aria-label="text(`Usa ${address.label} nel checkout`, `Use ${address.label} at checkout`)"
                        >
                            {{ text('Usa nel checkout', 'Use at checkout') }}
                        </Button>
                    </AuthForm>
                    <Link
                        :href="path(`/account/addresses/${address.id}/edit`)"
                        :aria-label="text(`Modifica l’indirizzo ${address.label}`, `Edit the address ${address.label}`)"
                        class="text-sm font-medium text-brand-800 hover:underline"
                    >
                        {{ text('Modifica', 'Edit') }}
                    </Link>
                    <AddressRemoval
                        :action="path(`/account/addresses/${address.id}`)"
                        :csrf-token="csrfToken"
                        :label="address.label"
                        :revision="address.revision"
                    />
                </div>
            </li>
        </ul>
    </AccountPage>
</template>
