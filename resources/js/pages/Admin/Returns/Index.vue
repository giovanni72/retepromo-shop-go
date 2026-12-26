<script setup lang="ts">
import returnTexts from '../../../../translations/ui/returns.json';
import { useInterfaceLanguage as returnLanguage } from '@/composables/interfaceLanguage';

import { Head, Link, router } from '@inertiajs/vue3';
import { reactive } from 'vue';
import { type Page, minorMoney } from '@/types/catalog';
import { caseNumber, kinds, stages, type ReturnCase } from '@/types/returns';
import { useRegionalDate } from '@/composables/regionalDate';
import { useAdminPermissions } from '@/composables/adminPermissions';
import PageHeader from '@/components/PageHeader.vue';
import Button from '@/components/Button.vue';
import ButtonLink from '@/components/ButtonLink.vue';
import Card from '@/components/Card.vue';
const rt = returnLanguage(returnTexts);
type Row = ReturnCase & { customer: string; email: string; guest: boolean; reference: string; currency: string };
const props = defineProps<{
    cases: Page<Row>;
    counts: Record<string, number>;
    filters: { stage: string; kind: string; search: string; method: string; from: string; until: string };
}>();
const can = useAdminPermissions();
const date = useRegionalDate();
const query = reactive({ ...props.filters });
function search(stage = query.stage) {
    query.stage = stage;
    router.get('/admin/returns', { ...query }, { preserveScroll: true });
}
</script>
<template>
    <Head :title="rt('Returns and refunds')" />
    <PageHeader :title="rt('Returns and refunds')" :description="rt('Open a case from the order details.')">
        <template #actions
            ><ButtonLink
                v-if="can('returns.settings')"
                href="/admin/settings?section=returns"
                variant="secondary"
                icon="settings"
                >{{ rt('After-sales') }}</ButtonLink
            ><ButtonLink v-if="can('orders.read')" href="/admin/orders" icon="bag">{{
                rt('Orders')
            }}</ButtonLink></template
        ></PageHeader
    >
    <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <button
            v-for="stage in ['new', 'receiving', 'refund', 'review']"
            :key="stage"
            type="button"
            class="rounded-xl border bg-white p-4 text-left shadow-xs hover:border-mare-500"
            :class="query.stage === stage ? 'border-mare-700 ring-1 ring-mare-700' : 'border-zinc-200'"
            :aria-pressed="query.stage === stage"
            @click="search(query.stage === stage ? '' : stage)"
        >
            <span class="text-sm text-zinc-600">{{ rt(stages[stage]!) }}</span
            ><strong
                class="mt-1 block text-2xl tabular-nums"
                :class="stage === 'review' && counts[stage] ? 'text-amber-800' : ''"
                >{{ counts[stage] || 0 }}</strong
            >
        </button>
    </div>
    <Card>
        <form class="grid gap-3 text-sm sm:grid-cols-2 lg:grid-cols-4" @submit.prevent="search()">
            <label class="sm:col-span-2"
                >{{ rt('Search')
                }}<input
                    v-model="query.search"
                    type="search"
                    class="form-field"
                    :placeholder="rt('Case, order, customer, email or product code')"
            /></label>
            <label
                >{{ rt('Status')
                }}<select v-model="query.stage" class="form-field">
                    <option value="">{{ rt('All') }}</option>
                    <option v-for="(label, value) in stages" :key="value" :value="value">{{ rt(label) }}</option>
                </select></label
            >
            <label
                >{{ rt('Type')
                }}<select v-model="query.kind" class="form-field">
                    <option value="">{{ rt('All types') }}</option>
                    <option v-for="(label, value) in kinds" :key="value" :value="value">{{ rt(label) }}</option>
                </select></label
            >
            <label>{{ rt('Payment method') }}<input v-model="query.method" class="form-field" /></label>
            <label>{{ rt('From') }}<input v-model="query.from" type="date" class="form-field" /></label
            ><label>{{ rt('Until') }}<input v-model="query.until" type="date" class="form-field" /></label>
            <div class="flex flex-wrap items-end gap-3">
                <Button type="submit">{{ rt('Filter') }}</Button
                ><ButtonLink href="/admin/returns" variant="secondary">{{ rt('Reset') }}</ButtonLink>
            </div>
        </form></Card
    >
    <Card :title="rt('Cases') + ' · ' + cases.total">
        <p v-if="!cases.data.length" class="text-sm text-zinc-600">{{ rt('No cases found.') }}</p>
        <Link
            v-for="c in cases.data"
            :key="c.id"
            :href="'/admin/returns/' + c.id"
            class="grid items-center gap-3 border-b border-zinc-200 py-4 text-sm last:border-0 hover:bg-zinc-50 sm:grid-cols-2 xl:grid-cols-[1fr_1.4fr_1fr_1fr_auto]"
        >
            <div>
                <strong class="text-mare-800">{{ caseNumber(c.id) }}</strong>
                <div class="text-xs text-zinc-600">{{ date(c.created_at) }}</div>
            </div>
            <div class="wrap-anywhere">
                <b>{{ c.customer }}</b>{{ c.guest ? ' · ' + rt('Guest') : '' }}
                <p class="text-xs text-zinc-600">{{ c.email }}</p>
            </div>
            <div>
                {{ rt(kinds[c.kind]!) }}
                <p class="text-xs text-zinc-600">{{ c.reference }}</p>
            </div>
            <span v-if="c.items.length" class="tabular-nums"
                >{{
                    minorMoney(
                        c.items.reduce((v, l) => v + l.gross, 0),
                        c.currency,
                    )
                }}
                · {{ rt('Goods') }}</span
            ><span v-else>—</span>
            <span
                class="w-fit rounded-full px-3 py-1 text-xs font-medium"
                :class="c.stage === 'review' ? 'bg-amber-100 text-amber-900' : 'bg-zinc-100'"
                >{{ rt(stages[c.stage]!) }} →</span
            >
        </Link>
        <div v-if="cases.last_page > 1" class="mt-4 flex flex-wrap items-center justify-between gap-3 text-sm">
            <Link v-if="cases.prev_page_url" :href="cases.prev_page_url">← {{ rt('Previous') }}</Link
            ><span>{{ rt('Page') }} {{ cases.current_page }} {{ rt('of') }} {{ cases.last_page }}</span
            ><Link v-if="cases.next_page_url" :href="cases.next_page_url">{{ rt('Next') }} →</Link>
        </div>
    </Card>
</template>
