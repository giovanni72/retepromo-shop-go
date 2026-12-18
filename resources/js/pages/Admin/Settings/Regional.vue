<script setup lang="ts">
import Alert from '../../../components/Alert.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { Head, useForm } from '@inertiajs/vue3';
import PageHeader from '../../../components/PageHeader.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import { formatRegionalDate, type RegionalDateOptions } from '../../../composables/regionalDate';

const props = defineProps<{ settings: RegionalDateOptions & { revision: number }; timeZones: string[]; now: string }>();
const form = useForm({ ...props.settings });
const zones = props.timeZones.map((value) => ({ value, label: value.replaceAll('_', ' ') }));
const dateFormats = [
    { value: 'dmy', label: 'Giorno/mese/anno' },
    { value: 'ymd', label: 'Anno-mese-giorno' },
    { value: 'mdy', label: 'Mese/giorno/anno' },
];

function save() {
    form.put('/admin/settings/regional', {
        preserveScroll: true,
        onSuccess: (page) => {
            form.defaults(page.props.settings as typeof props.settings);
            form.reset();
        },
    });
}
const allowed = useAdminPermissions();
const canWrite = () => allowed('settings.write');
</script>

<template>
    <Head title="Data e ora" />
    <PageHeader title="Data e ora" description="Fuso orario e formato delle date usati in tutto il negozio." />
    <Card title="Data e ora del negozio" icon="settings">
        <form class="grid max-w-xl gap-4" @submit.prevent="save">
            <FormSelect
                id="store-time-zone"
                v-model="form.time_zone"
                label="Fuso orario"
                :options="zones"
                :error="form.errors.time_zone"
                hint="Usato per le date degli ordini, l’andamento vendite e la scadenza dei coupon."
            />
            <FormSelect
                id="store-date-format"
                v-model="form.date_format"
                label="Formato data"
                :options="dateFormats"
                :error="form.errors.date_format"
            />
            <p class="text-sm text-zinc-700">
                Anteprima <span class="ml-1 font-semibold tabular-nums">{{ formatRegionalDate(now, form) }}</span>
            </p>
            <Alert v-if="form.errors.revision" tone="error">{{ form.errors.revision }}</Alert>
            <Button v-if="canWrite()" type="submit" class="justify-self-start" :disabled="form.processing"
                >Salva impostazioni</Button
            >
        </form>
    </Card>
</template>
