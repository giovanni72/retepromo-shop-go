<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormInput from '../../../components/FormInput.vue';

const props = defineProps<{
    group: { id: number; name_it: string };
    form: {
        name_it: string;
        name_en: string;
        is_default: boolean;
        quantity_discounts_enabled: boolean;
        quantity_discounts_for_guests: boolean;
        tiers: { minimum_quantity: number; percentage: string }[] | null;
        revision: number | null;
    };
    isDefault: boolean;
    isGuestGroup: boolean;
    action: string;
    csrfToken: string;
    canWrite: boolean;
    deleteBlocked: string;
    notice?: string | null;
    issues?: Record<string, string[]>;
}>();
defineOptions({ layout: { title: 'Gruppi cliente' } });
const title = props.group.id ? props.group.name_it : 'Nuovo gruppo cliente';
const error = (key: string) => props.issues?.[key]?.[0];
const stale = error('revision');
</script>

<template>
    <Head :title="title" />
    <Link href="/admin/catalog/customer-groups" class="w-fit text-sm font-semibold text-brand-800 hover:underline">
        Torna ai gruppi cliente
    </Link>
    <p v-if="notice" role="status" class="rounded-lg border border-emerald-200 bg-emerald-50 p-3 text-emerald-900">
        {{ notice }}
    </p>
    <div
        v-if="stale"
        role="alert"
        class="grid gap-2 rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-900"
    >
        <p>{{ stale }}</p>
        <a :href="action" class="w-fit font-semibold underline">Riapri la scheda</a>
    </div>
    <p v-else-if="error('group')" role="alert" class="text-sm text-red-700">{{ error('group') }}</p>
    <Card :title="title" class="max-w-3xl">
        <template #actions>
            <Button v-if="canWrite" type="submit" form="customer-group-form" :disabled="!!stale">Salva gruppo</Button>
        </template>
        <form id="customer-group-form" :action="action" method="post" class="grid gap-5">
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="group[revision]" :value="form.revision" />
            <fieldset :disabled="!canWrite || !!stale" class="grid gap-4">
                <div class="grid gap-4 sm:grid-cols-2">
                    <FormInput
                        id="group-it"
                        name="group[name_it]"
                        label="Nome italiano"
                        maxlength="120"
                        :value="form.name_it"
                        :error="error('name_it')"
                        required
                    />
                    <FormInput
                        id="group-en"
                        name="group[name_en]"
                        label="Nome inglese"
                        maxlength="120"
                        :value="form.name_en"
                        :error="error('name_en')"
                        required
                    />
                </div>
                <p v-if="isDefault" class="text-sm text-zinc-700">Gruppo predefinito per i nuovi clienti.</p>
                <label v-else class="flex items-center gap-2 text-sm">
                    <input
                        type="checkbox"
                        name="group[is_default]"
                        value="true"
                        :checked="form.is_default"
                        class="accent-brand-800"
                    />
                    Assegna ai nuovi clienti per impostazione predefinita
                </label>
            </fieldset>

            <fieldset :disabled="!canWrite || !!stale" class="grid gap-4 border-t border-zinc-200 pt-4">
                <legend class="pr-3 text-sm font-semibold">Sconti per quantità</legend>
                <label class="flex items-center gap-2 text-sm">
                    <input
                        type="checkbox"
                        name="group[quantity_discounts_enabled]"
                        value="true"
                        :checked="form.quantity_discounts_enabled"
                        class="accent-brand-800"
                    />
                    Attiva gli sconti per quantità
                </label>
                <label class="flex items-center gap-2 text-sm">
                    <input
                        type="checkbox"
                        name="group[quantity_discounts_for_guests]"
                        value="true"
                        :checked="form.quantity_discounts_for_guests"
                        class="accent-brand-800"
                    />
                    Applica gli sconti anche agli ospiti
                </label>
                <p class="text-sm text-zinc-600">
                    <template v-if="!isDefault && !isGuestGroup"
                        >L’opzione ospiti si applica quando il gruppo diventa predefinito.
                    </template>
                    Per ogni prodotto si sommano le quantità delle sue varianti. Si applica la fascia più alta
                    raggiunta.
                </p>
                <p v-if="error('tiers')" role="alert" class="text-sm text-red-700">{{ error('tiers') }}</p>
                <div
                    v-for="(row, index) in form.tiers ?? []"
                    :key="index"
                    class="grid items-end gap-3 sm:grid-cols-[1fr_1fr_auto]"
                >
                    <FormInput
                        :id="'minimum-' + index"
                        :name="'group[tiers][' + index + '][minimum_quantity]'"
                        label="Quantità minima"
                        type="number"
                        min="1"
                        max="999999"
                        :value="row.minimum_quantity || ''"
                        required
                    />
                    <FormInput
                        :id="'percentage-' + index"
                        :name="'group[tiers][' + index + '][percentage]'"
                        label="Sconto (%)"
                        inputmode="decimal"
                        :value="row.percentage"
                        required
                    />
                    <Button
                        v-if="canWrite"
                        type="submit"
                        name="remove_tier"
                        :value="index"
                        variant="sabbia"
                        :aria-label="'Rimuovi fascia ' + (index + 1)"
                        formnovalidate
                    >
                        Rimuovi
                    </Button>
                </div>
                <Button
                    v-if="canWrite && (form.tiers?.length ?? 0) < 30"
                    type="submit"
                    name="add_tier"
                    value="true"
                    variant="sabbia"
                    class="w-fit"
                    formnovalidate
                >
                    Aggiungi fascia
                </Button>
            </fieldset>
        </form>
    </Card>
    <Card v-if="group.id && canWrite" title="Elimina gruppo" class="max-w-3xl">
        <p v-if="error('delete')" role="alert" class="text-sm text-red-700">{{ error('delete') }}</p>
        <p v-else-if="deleteBlocked" class="text-sm text-zinc-700">{{ deleteBlocked }}</p>
        <form v-if="!deleteBlocked && !stale" :action="action + '/delete'" method="post" class="grid gap-3">
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="revision" :value="form.revision" />
            <label class="flex items-center gap-2 text-sm">
                <input type="checkbox" name="confirm" value="true" class="accent-brand-800" required />
                Confermo l’eliminazione del gruppo
            </label>
            <Button type="submit" variant="sabbia" class="w-fit">Elimina gruppo</Button>
        </form>
    </Card>
</template>
