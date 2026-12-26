<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { Head, router } from '@inertiajs/vue3';
import PurchaseChecks from '../../components/admin/PurchaseChecks.vue';
import Tabs from '../../components/Tabs.vue';
import type { PurchaseCheck, Options } from '../../types/purchases';
import Alert from '../../components/Alert.vue';
import PageHeader from '../../components/PageHeader.vue';
import { computed, ref } from 'vue';

import Badge from '../../components/Badge.vue';
import Button from '../../components/Button.vue';
import Card from '../../components/Card.vue';
import { useRegionalDate } from '../../composables/regionalDate';

const tr = useInterfaceLanguage(messagesIT);
type Check = { label: string; status: 'ok' | 'attention' | 'error'; message: string };

const props = defineProps<{
    purchaseCheck?: PurchaseCheck;
    simulation?: Options;
    report: { infrastructure: Check[]; commerce: Check[]; checked_at: string };
}>();

const tab = ref(props.purchaseCheck ? 'purchases' : 'infrastructure');
const tabs = computed(() => [
    ...(props.purchaseCheck ? [{ id: 'purchases', label: tr('Purchase check') }] : []),
    { id: 'infrastructure', label: tr('Infrastructure') },
]);
const refreshing = ref(false);
const refreshFailed = ref(false);
const regionalDate = useRegionalDate();
const sections = computed(() => [
    { title: tr('Infrastructure'), checks: props.report.infrastructure },
    { title: tr('Configuration of sale'), checks: props.report.commerce },
]);
const outcomes = {
    ok: { text: 'OK', variant: 'cielo' },
    attention: { text: tr('Da verificare', 'To check'), variant: 'sabbia' },
    error: { text: tr('Errore', 'Error'), variant: 'secondary' },
} as const;

function refresh() {
    if (refreshing.value) return;
    refreshing.value = true;
    refreshFailed.value = false;
    const showFailure = () => {
        refreshFailed.value = true;
        return false;
    };
    router.reload({
        only: ['report', 'storeRegional'],
        onNetworkError: showFailure,
        onHttpException: showFailure,
        onFinish: () => (refreshing.value = false),
    });
}
</script>

<template>
    <Head :title="tr('Diagnostics')" />

    <div class="grid gap-4" :aria-busy="refreshing">
        <PageHeader :title="tr('Diagnostics')">
            <template #description>
                {{ tr('State of database, image archive and sales settings.') }}
                <span v-if="tab === 'infrastructure'" role="status" class="block">
                    {{ tr('Last Verification') }}
                    <time :datetime="report.checked_at">{{ regionalDate(report.checked_at) }}</time>
                </span>
            </template>
            <template #actions>
                <Button
                    v-if="tab === 'infrastructure'"
                    variant="secondary"
                    icon="refresh"
                    :disabled="refreshing"
                    @click="refresh"
                >
                    {{ refreshing ? tr('Check in progress…') : tr('Repeat controls') }}
                </Button>
            </template>
        </PageHeader>

        <Tabs v-model="tab" :label="tr('Diagnostics')" :items="tabs">
            <template #panel-purchases>
                <PurchaseChecks v-if="purchaseCheck" :check="purchaseCheck" :options="simulation" />
            </template>
            <template #panel-infrastructure>
                <div class="grid gap-4">
                    <Alert v-if="refreshFailed" tone="error">
                        {{
                            tr('Unsuccessful verification. The results of the last completed verification are visible.')
                        }}
                    </Alert>

                    <Card v-for="section in sections" :key="section.title" :title="section.title" icon="check">
                        <p v-if="!section.checks.length" class="text-sm text-zinc-600">
                            {{ tr('Repeat the controls after restoring database and schema.') }}
                        </p>
                        <dl v-else class="divide-y divide-zinc-100">
                            <div
                                v-for="check in section.checks"
                                :key="check.label"
                                class="grid grid-cols-[minmax(0,1fr)_auto] items-baseline gap-x-4 gap-y-1 py-3 first:pt-0 last:pb-0 sm:grid-cols-[minmax(10rem,1fr)_minmax(0,3fr)_auto]"
                            >
                                <dt class="text-sm font-semibold text-zinc-900">{{ check.label }}</dt>
                                <dd
                                    class="col-span-2 row-start-2 text-sm text-zinc-600 sm:col-span-1 sm:row-start-auto"
                                >
                                    {{ check.message }}
                                </dd>
                                <dd class="col-start-2 row-start-1 sm:col-start-3">
                                    <Badge :variant="outcomes[check.status].variant" dot>{{
                                        outcomes[check.status].text
                                    }}</Badge>
                                </dd>
                            </div>
                        </dl>
                        <p
                            v-if="section.checks === report.commerce && section.checks.length"
                            class="text-xs text-zinc-500"
                        >
                            {{
                                tr('Checkout checks thresholds, costs and limits of providers on the individual cart.')
                            }}
                        </p>
                    </Card>
                </div></template
            ></Tabs
        >
    </div>
</template>
