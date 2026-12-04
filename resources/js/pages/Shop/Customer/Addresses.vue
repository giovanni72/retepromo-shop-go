<script setup lang="ts">
import { Head, Link, usePage } from '@inertiajs/vue3';

import Badge from '../../../components/Badge.vue';
import AuthForm from '../../../components/AuthForm.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import AddressRemoval from '../../../components/customer/AddressRemoval.vue';
import { useStoreLanguage } from '../../../composables/storeLanguage';

const { path, text } = useStoreLanguage();

defineProps<{
    addresses: { id: number; revision: number; label: string; isDefault: boolean }[];
    limit: number;
    csrfToken: string;
    cartRevision: number | null;
    mergePending: boolean;
}>();
const page = usePage();
</script>

<template>
    <Head :title="text('Indirizzi di spedizione', 'Shipping addresses')" />
    <div class="flex w-full max-w-2xl flex-col gap-4">
        <Link :href="path('/account')" class="w-fit text-sm font-medium text-brand-800 hover:underline">{{
            text('Torna al mio account', 'Back to my account')
        }}</Link>
        <div class="flex flex-wrap items-center justify-between gap-3">
            <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">
                {{ text('Indirizzi di spedizione', 'Shipping addresses') }}
            </h1>
            <Link
                v-if="addresses.length < limit"
                :href="path('/account/addresses/create')"
                class="inline-flex min-h-11 items-center rounded-lg border border-brand-800 px-4 text-sm font-semibold text-brand-800 hover:bg-brand-50"
            >
                {{ text('Nuovo indirizzo', 'New address') }}
            </Link>
        </div>
        <Card>
            <p v-if="page.props.errors?.cart || page.props.errors?.address" role="alert" class="text-sm text-red-700">
                {{ page.props.errors.cart || page.props.errors.address }}
            </p>
            <Link
                v-if="mergePending"
                :href="path('/cart#unione-carrelli')"
                class="w-fit text-sm font-medium text-brand-800 hover:underline"
            >
                {{ text('Completa l’unione dei carrelli', 'Resolve the cart merge') }}
            </Link>
            <p v-if="page.props.errors?.revision" role="alert" class="text-sm text-red-700">
                {{ page.props.errors.revision }}
            </p>
            <p v-if="addresses.length === 0" class="text-sm text-zinc-600">
                {{ text('Non hai ancora salvato indirizzi.', 'You haven’t saved any addresses yet.') }}
            </p>
            <ul v-else class="divide-y divide-zinc-100">
                <li
                    v-for="address in addresses"
                    :key="address.id"
                    class="flex flex-wrap items-center justify-between gap-3 py-3"
                >
                    <div class="flex min-w-0 flex-wrap items-center gap-2">
                        <span class="break-all font-medium text-zinc-900">{{ address.label }}</span>
                        <Badge v-if="address.isDefault">{{ text('Predefinito', 'Default') }}</Badge>
                    </div>
                    <div class="grid min-w-0 justify-items-start gap-2">
                        <AuthForm
                            v-if="cartRevision !== null"
                            :action="path(`/account/addresses/${address.id}/use`)"
                            :csrf-token="csrfToken"
                            v-slot="{ processing }"
                        >
                            <input type="hidden" name="cart_revision" :value="cartRevision" />
                            <Button
                                type="submit"
                                variant="sabbia"
                                size="sm"
                                :disabled="processing"
                                :aria-label="
                                    text(`Usa ${address.label} nel checkout`, `Use ${address.label} at checkout`)
                                "
                            >
                                {{ text('Usa nel checkout', 'Use at checkout') }}
                            </Button>
                        </AuthForm>
                        <Link
                            :href="path(`/account/addresses/${address.id}/edit`)"
                            :aria-label="
                                text(`Modifica l’indirizzo ${address.label}`, `Edit the address ${address.label}`)
                            "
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
        </Card>
    </div>
</template>
