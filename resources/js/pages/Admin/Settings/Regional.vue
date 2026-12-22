<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminSettings.json';

import Alert from '../../../components/Alert.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { Head, useForm } from '@inertiajs/vue3';
import PageHeader from '../../../components/PageHeader.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import { formatRegionalDate, type RegionalDateOptions } from '../../../composables/regionalDate';

import { useRegionalFormat } from '../../../composables/regionalFormat';
const formats = useRegionalFormat();
const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{ settings: RegionalDateOptions & { revision: number }; timeZones: string[]; now: string }>();
const form = useForm({ ...props.settings });
const zones = props.timeZones.map((value) => ({ value, label: value.replaceAll('_', ' ') }));
const dateFormats = [
    { value: 'dmy', label: tr('Day/month/year') },
    { value: 'ymd', label: tr('Year-month-day') },
    { value: 'mdy', label: tr('Month/day/year') },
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
    <Head :title="tr('Date and time')" />
    <PageHeader
        :title="tr('Date and time')"
        :description="tr('Time zone and date format used throughout the store.')"
    />
    <Card :title="tr('Shop date and time')" icon="settings">
        <form class="grid max-w-xl gap-4" @submit.prevent="save">
            <FormSelect
                id="store-time-zone"
                v-model="form.time_zone"
                :label="tr('Time zone')"
                :options="zones"
                :error="form.errors.time_zone"
                :hint="tr('Used for order dates, sales performance and coupon expiration.')"
            />
            <FormSelect
                id="store-date-format"
                v-model="form.date_format"
                :label="tr('Date format')"
                :options="dateFormats"
                :error="form.errors.date_format"
            />
            <p class="text-sm text-zinc-700">
                {{ tr('Preview') }}
                <span class="ml-1 font-semibold tabular-nums">{{
                    formatRegionalDate(now, form, true, formats.locale.value)
                }}</span>
            </p>
            <Alert v-if="form.errors.revision" tone="error">{{ form.errors.revision }}</Alert>
            <Button v-if="canWrite()" type="submit" class="justify-self-start" :disabled="form.processing">{{
                tr('Save Settings')
            }}</Button>
        </form>
    </Card>
</template>
