<script setup lang="ts">
import CartRemoveButton from './CartRemoveButton.vue';
import ConfigurationDetails from './ConfigurationDetails.vue';
import { Link, useForm, usePage } from '@inertiajs/vue3';
import { computed, ref, watch } from 'vue';

import Button from '../Button.vue';
import Card from '../Card.vue';
import ModelInput from '../catalog/ModelInput.vue';
import { useStoreLanguage } from '../../composables/storeLanguage';
import { groupCartLines, cartProductPath, type CartLine, type PendingGuestCart } from '../../types/cart';

const props = defineProps<{ cart: PendingGuestCart; country: string; csrfToken: string }>();
const { locale, path, text } = useStoreLanguage();
const groups = computed(() => groupCartLines(props.cart.lines));
const page = usePage();
const quantities = ref<Record<number, number | null>>({});
watch(
    () => props.cart.lines,
    (lines, previous) => {
        const old = new Map(previous?.map((line) => [line.id, line.quantity]));
        quantities.value = Object.fromEntries(
            lines.map((line) => [
                line.id,
                old.get(line.id) === line.quantity ? (quantities.value[line.id] ?? line.quantity) : line.quantity,
            ]),
        );
    },
    { immediate: true },
);
const item = useForm({
    quantity: null as number | null,
    revision: props.cart.revision,
    country: props.country,
});
const merger = useForm({ guest_revision: props.cart.revision, country: props.country });

function itemUrl(line: CartLine) {
    return path(`/cart/items/${line.id}?scope=guest` + (line.configuration_locked ? '&configuration=true' : ''));
}

function save(line: CartLine, remove = false) {
    item.revision = props.cart.revision;
    item.country = props.country;
    item.quantity = quantities.value[line.id] ?? null;
    merger.clearErrors();
    const url = itemUrl(line);
    if (remove) item.delete(url, { preserveScroll: true });
    else item.put(url, { preserveScroll: true });
}

function merge() {
    item.clearErrors();
    merger.guest_revision = props.cart.revision;
    merger.country = props.country;
    merger.post(path('/cart/merge'), { preserveScroll: true });
}
</script>

<template>
    <Card
        id="unione-carrelli"
        class="scroll-mt-24"
        :title="text('Articoli ospite da unire', 'Guest items waiting to be merged')"
    >
        <p class="text-sm text-zinc-700">
            {{
                text(
                    'Insieme, i carrelli superano il limite di 100 righe o 999.999 pezzi per riga. Puoi modificare entrambi i carrelli per completare l’unione.',
                    'Together, the carts exceed the limit of 100 lines or 999,999 units per line. You can edit either cart to complete the merge.',
                )
            }}
        </p>
        <p
            v-if="item.hasErrors || merger.hasErrors || page.props.errors?.merge"
            role="alert"
            class="rounded-md bg-red-50 px-3 py-2 text-sm text-red-800"
        >
            {{
                item.errors.quantity ||
                item.errors.revision ||
                item.errors.country ||
                Object.values(merger.errors)[0] ||
                page.props.errors?.merge
            }}
        </p>
        <ul v-if="cart.lines.length" class="divide-y divide-zinc-200">
            <li v-for="{ first: line, ...group } in groups" :key="line.id" class="flex flex-col gap-3 py-3">
                <div class="min-w-0">
                    <Link
                        v-if="line.slug"
                        :href="path(cartProductPath(line, country))"
                        class="break-words font-semibold text-brand-800 hover:underline"
                        >{{ locale === 'en' ? line.name_en || line.name : line.name }}</Link
                    >
                    <p v-else class="break-words font-semibold text-zinc-900">{{ line.name }}</p>
                    <p class="break-words text-sm text-zinc-600">
                        {{ group.code }} · {{ text('Qtà', 'Qty') }} {{ group.quantity }}
                    </p>

                    <p v-if="!line.configuration_id && line.issue" class="text-sm text-red-800">
                        {{ line.issue }}
                    </p>
                </div>
                <ConfigurationDetails :members="group.members" expanded v-slot="{ line: member }">
                    <div class="flex shrink-0 flex-wrap items-end gap-2">
                        <form
                            v-if="member.slug && !member.configuration_locked"
                            class="flex flex-wrap items-end gap-2"
                            method="post"
                            :action="itemUrl(member)"
                            @submit.prevent="save(member)"
                        >
                            <input type="hidden" name="_method" value="PUT" />
                            <input type="hidden" name="_token" :value="csrfToken" />
                            <input type="hidden" name="revision" :value="cart.revision" />
                            <input type="hidden" name="country" :value="country" />
                            <ModelInput
                                :id="'guest-quantity-' + member.id"
                                v-model="quantities[member.id]"
                                name="quantity"
                                :label="text('Quantità ospite', 'Guest quantity')"
                                type="number"
                                :min="member.first_quantity"
                                :step="member.packs"
                                max="999999"
                                class="w-28"
                                required
                            />
                            <Button variant="sabbia" type="submit" :disabled="item.processing || merger.processing">
                                {{ text('Aggiorna', 'Update') }}
                            </Button>
                        </form>
                        <form
                            v-if="!member.configuration_locked || member.id === line.id"
                            method="post"
                            :action="itemUrl(member)"
                            @submit.prevent="save(member, true)"
                        >
                            <input type="hidden" name="_method" value="DELETE" />
                            <input type="hidden" name="_token" :value="csrfToken" />
                            <input type="hidden" name="revision" :value="cart.revision" />
                            <input type="hidden" name="country" :value="country" />
                            <CartRemoveButton
                                type="submit"
                                :disabled="item.processing || merger.processing"
                                :label="
                                    (member.configuration_locked
                                        ? text('Rimuovi configurazione', 'Remove configuration')
                                        : text('Rimuovi', 'Remove')) +
                                    ' · ' +
                                    member.code
                                "
                            />
                        </form>
                    </div>
                </ConfigurationDetails>
            </li>
        </ul>
        <form method="post" :action="path('/cart/merge')" @submit.prevent="merge">
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="guest_revision" :value="cart.revision" />
            <input type="hidden" name="country" :value="country" />
            <Button type="submit" :disabled="item.processing || merger.processing">
                {{ text('Riprova unione', 'Retry merge') }}
            </Button>
        </form>
    </Card>
</template>
