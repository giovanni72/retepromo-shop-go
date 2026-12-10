<script setup lang="ts">
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { useForm } from '@inertiajs/vue3';
import { computed, nextTick, ref, watch } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import type { TaxZone } from './zones';

type Option = { value: string; label: string };
const props = defineProps<{
    path: string;
    zones: TaxZone[];
    fiscalRevision: number;
    countryOptions: Option[];
    classOptions: Option[];
    rateOptions: Option[];
}>();
const editor = ref<HTMLElement>();
const zoneForm = useForm({
    name: '',
    description: '',
    active: true,
    revision: 0,
    fiscal_revision: props.fiscalRevision,
    countries: [] as string[],
    rules: [] as TaxZone['rules'],
});
const removal = useForm({ revision: 0, fiscal_revision: props.fiscalRevision });
const zoneID = ref<number>();
const country = ref('');
const countryLabels = computed(() => new Map(props.countryOptions.map(({ value, label }) => [value, label])));
const available = computed(() => {
    const assigned = new Set(
        props.zones
            .filter((item) => item.id !== zoneID.value)
            .flatMap((item) => item.countries)
            .concat(zoneForm.countries),
    );
    return props.countryOptions.filter(({ value }) => !assigned.has(value));
});
const baseRate = { value: '', label: 'Aliquota base' };

function edit(item?: TaxZone) {
    zoneID.value = item?.id;
    country.value = '';
    zoneForm.clearErrors();
    removal.clearErrors();
    zoneForm
        .defaults({
            name: item?.name ?? '',
            description: item?.description ?? '',
            active: item?.active ?? true,
            revision: item?.revision ?? 0,
            fiscal_revision: props.fiscalRevision,
            countries: [...(item?.countries ?? [])],
            rules: (item?.rules ?? []).map((rule) => ({ ...rule })),
        })
        .reset();
}

watch(
    () => props.fiscalRevision,
    () => {
        if (!zoneForm.isDirty && !zoneForm.processing) edit(props.zones.find((item) => item.id === zoneID.value));
    },
);

function open(item: TaxZone) {
    edit(item);
    void nextTick(() => editor.value?.querySelector('input')?.focus());
}

defineExpose({ open });

function addCountry() {
    if (!available.value.some(({ value }) => value === country.value)) return;
    zoneForm.countries.push(country.value);
    country.value = '';
}

function selectRate(classID: number, value: string | undefined) {
    zoneForm.rules = zoneForm.rules.filter((rule) => rule.class_id !== classID);
    if (value) zoneForm.rules.push({ class_id: classID, rate_id: Number(value) });
}

function save() {
    const options = { preserveScroll: true, onSuccess: () => edit() };
    if (zoneID.value) zoneForm.put(`${props.path}/zones/${zoneID.value}`, options);
    else zoneForm.post(`${props.path}/zones`, options);
}

function remove(item: TaxZone) {
    if (!window.confirm(`Eliminare la zona «${item.name}»?`)) return;
    removal.revision = item.revision;
    removal.fiscal_revision = props.fiscalRevision;
    removal.delete(`${props.path}/zones/${item.id}`, {
        preserveScroll: true,
        onSuccess: () => {
            if (zoneID.value === item.id) edit();
        },
    });
}
const allowed = useAdminPermissions();
const canWrite = () => allowed('taxes.write');
</script>

<template>
    <div class="grid items-start gap-4 lg:grid-cols-[minmax(0,1.15fr)_minmax(0,1fr)]">
        <Card title="Zone fiscali">
            <p v-if="!zones.length" class="text-sm text-zinc-600">Nessuna zona fiscale.</p>
            <ul class="divide-y divide-zinc-100">
                <li v-for="item in zones" :key="item.id" class="flex flex-wrap justify-between gap-3 py-3 text-sm">
                    <div class="min-w-0 flex-1 basis-48">
                        <div class="flex flex-wrap items-center gap-2">
                            <span class="font-medium break-words">{{ item.name }}</span>
                            <Badge v-if="!item.active" variant="sabbia">Disattivata</Badge>
                        </div>
                        <p class="mt-1 break-words text-zinc-600">
                            {{ item.countries.map((code) => countryLabels.get(code) ?? code).join(', ') }}
                        </p>
                    </div>
                    <div class="flex items-start gap-2">
                        <Button v-if="canWrite()" size="sm" variant="sabbia" @click="open(item)">Modifica</Button>
                        <Button
                            v-if="canWrite()"
                            size="sm"
                            variant="sabbia"
                            :disabled="removal.processing"
                            @click="remove(item)"
                        >
                            Elimina
                        </Button>
                    </div>
                </li>
            </ul>
            <p v-if="removal.errors.revision" role="alert" class="text-sm text-red-700">
                {{ removal.errors.revision }}
            </p>
        </Card>
        <Card :title="zoneID ? 'Modifica zona fiscale' : 'Nuova zona fiscale'">
            <form ref="editor" class="grid gap-4" @submit.prevent="save">
                <ModelInput
                    id="tax-zone-name"
                    v-model="zoneForm.name"
                    label="Nome"
                    :error="zoneForm.errors.name"
                    maxlength="80"
                    required
                />
                <ModelInput
                    id="tax-zone-description"
                    v-model="zoneForm.description"
                    label="Descrizione"
                    :error="zoneForm.errors.description"
                    maxlength="1000"
                />
                <label class="flex items-center gap-2 text-sm">
                    <FormCheckbox v-model="zoneForm.active" /> Zona attiva
                </label>
                <fieldset class="grid min-w-0 gap-2">
                    <legend class="mb-1 text-sm font-semibold">Paesi della zona</legend>
                    <div class="flex flex-wrap items-end gap-2">
                        <FormSelect
                            id="tax-zone-country"
                            v-model="country"
                            class="min-w-0 flex-1"
                            label="Paese da aggiungere"
                            :options="[{ value: '', label: 'Seleziona un paese' }, ...available]"
                            :error="zoneForm.errors.countries"
                        />
                        <Button variant="sabbia" :disabled="!country" @click="addCountry">Aggiungi paese</Button>
                    </div>
                    <ul v-if="zoneForm.countries.length" class="flex flex-wrap gap-2" aria-label="Paesi selezionati">
                        <li v-for="code in zoneForm.countries" :key="code">
                            <Button
                                size="sm"
                                variant="sabbia"
                                :aria-label="`Rimuovi ${countryLabels.get(code) ?? code}`"
                                @click="zoneForm.countries = zoneForm.countries.filter((value) => value !== code)"
                                >{{ countryLabels.get(code) ?? code }} ×</Button
                            >
                        </li>
                    </ul>
                </fieldset>
                <fieldset class="grid min-w-0 gap-3">
                    <legend class="mb-1 text-sm font-semibold">Aliquote per classe fiscale</legend>
                    <p v-if="!classOptions.length" class="text-sm text-zinc-600">Nessuna classe fiscale attiva.</p>
                    <FormSelect
                        v-for="item in classOptions"
                        :id="`tax-zone-class-${item.value}`"
                        :key="item.value"
                        :label="item.label"
                        :options="[baseRate, ...rateOptions]"
                        :model-value="
                            String(zoneForm.rules.find((rule) => rule.class_id === Number(item.value))?.rate_id ?? '')
                        "
                        @update:model-value="selectRate(Number(item.value), $event)"
                    />
                    <p v-if="zoneForm.errors.rules" role="alert" class="text-sm text-red-700">
                        {{ zoneForm.errors.rules }}
                    </p>
                </fieldset>
                <p v-if="zoneForm.errors.revision" role="alert" class="text-sm text-red-700">
                    {{ zoneForm.errors.revision }}
                </p>
                <div class="flex flex-wrap gap-2">
                    <Button v-if="canWrite()" type="submit" :disabled="zoneForm.processing">Salva zona</Button>
                    <Button v-if="zoneID" variant="sabbia" @click="edit()">Annulla</Button>
                </div>
            </form>
        </Card>
    </div>
</template>
