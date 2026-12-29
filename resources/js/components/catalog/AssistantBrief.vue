<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import type { Proposals, Supply } from '../../types/remo';
import messages from '../../../translations/ui/shop.json';

const props = defineProps<{ data: Proposals; supply: Supply; busy: boolean }>();
const emit = defineEmits<{ ask: [message: string]; edit: [message: string] }>();
const tr = useInterfaceLanguage(messages);
const { money, locale } = useRegionalFormat();
function editablePrice(cents: number) {
    return new Intl.NumberFormat(locale.value, { style: 'currency', currency: 'EUR', useGrouping: false })
        .format(cents / 100)
        .replace(/\s/g, ' ');
}
const editing = ref<'occasion' | 'quantity' | 'budget' | 'print'>();
watch(
    () => props.data,
    () => (editing.value = undefined),
);
const occasions = computed(() => ({
    event: tr('For a trade fair'),
    office: tr('For the office'),
    team: tr('For the team'),
}));
const tax = computed(() => (props.data.net_budget ? tr('+ VAT') : tr('incl. VAT')));
const quantities = [100, 200, 500];
function ask(message: string) {
    editing.value = undefined;
    emit('ask', message);
}
function edit(message: string) {
    editing.value = undefined;
    emit('edit', message);
}
</script>
<template>
    <div class="brief" :aria-label="tr('Your preferences')" role="group">
        <button
            :disabled="busy"
            :aria-expanded="editing === 'occasion'"
            @click="editing = editing === 'occasion' ? undefined : 'occasion'"
        >
            {{ data.occasion ? occasions[data.occasion] : tr('Occasion') }} <span>⌄</span>
        </button>
        <button
            :disabled="busy"
            :aria-expanded="editing === 'quantity'"
            @click="editing = editing === 'quantity' ? undefined : 'quantity'"
        >
            {{
                data.maximize
                    ? tr('Maximum quantity')
                    : data.quantity
                      ? tr(':count pieces', { count: data.quantity })
                      : tr('Quantity')
            }}
            <span>⌄</span>
        </button>
        <button
            :disabled="busy"
            :aria-expanded="editing === 'budget'"
            @click="editing = editing === 'budget' ? undefined : 'budget'"
        >
            <template v-if="data.limits?.unit != null || data.limits?.total != null">
                <template v-if="data.limits.unit != null">{{
                    tr('Up to :amount each', { amount: money(data.limits.unit) })
                }}</template>
                <template v-if="data.limits.total != null">{{
                    tr('Total budget :amount', { amount: money(data.limits.total) })
                }}</template>
                {{ tax }}
            </template>
            <template v-else>{{ tr('Budget') }}</template>
            <span>⌄</span>
        </button>
        <button
            v-if="data.printed || supply"
            :disabled="busy"
            :aria-expanded="editing === 'print'"
            @click="editing = editing === 'print' ? undefined : 'print'"
        >
            {{ data.printed ? tr('With logo') : tr('Without printing') }} <span>⌄</span>
        </button>
        <div v-if="editing" class="choices">
            <template v-if="editing === 'quantity'">
                <button
                    v-if="data.limits?.total != null && !data.maximize"
                    :disabled="busy"
                    @click="ask(tr('Maximum quantity'))"
                >
                    {{ tr('Maximum quantity') }}
                </button>
                <button
                    v-for="qty in quantities"
                    :key="qty"
                    :disabled="busy"
                    @click="ask(tr('Check :count pieces', { count: qty }))"
                >
                    {{ tr(':count pieces', { count: qty }) }}
                </button>
                <button :disabled="busy" @click="edit(tr('Check :count pieces', { count: data.quantity || 100 }))">
                    {{ tr('Other quantity') }}
                </button>
            </template>
            <template v-else-if="editing === 'budget'">
                <button
                    :disabled="busy"
                    @click="edit(tr('Up to :amount each', { amount: editablePrice(data.limits?.unit ?? 200) }))"
                >
                    {{ tr('Per piece') }}
                </button>
                <button
                    :disabled="busy"
                    @click="edit(tr('Total budget :amount', { amount: editablePrice(data.limits?.total ?? 50000) }))"
                >
                    {{ tr('Total budget') }}
                </button>
                <button v-if="data.budget" :disabled="busy" @click="ask(tr('Remove the budget'))">
                    {{ tr('Remove the budget') }}
                </button>
            </template>
            <template v-else-if="editing === 'occasion'">
                <button v-for="value in occasions" :key="value" :disabled="busy" @click="ask(value)">
                    {{ value }}
                </button>
            </template>
            <template v-else>
                <button :disabled="busy" @click="ask(tr('With logo'))">{{ tr('With logo') }}</button>
                <button :disabled="busy" @click="ask(tr('Without printing'))">{{ tr('Without printing') }}</button>
            </template>
        </div>
    </div>
</template>
<style scoped>
.brief,
.choices {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
}
.brief {
    padding: 10px 24px;
    border-top: 1px solid var(--line);
    background: #fafcfb;
}
button {
    color: #184943;
    background: #fff;
    border: 1px solid #c9ded8;
    border-radius: 16px;
    padding: 6px 12px;
    font-size: 13px;
    font-weight: 600;
    line-height: 1.35;
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 4px;
    cursor: pointer;
}
span {
    font-size: 14px;
    line-height: 1;
    color: var(--a);
}
button:focus-visible {
    outline: 2px solid var(--a);
    outline-offset: 1px;
}
button:hover,
button[aria-expanded='true'] {
    border-color: #168f80;
    background: #e6f8f2;
}
.choices {
    flex-basis: 100%;
}
.choices button {
    color: #fff;
    background: #155952;
    border-color: transparent;
}
.choices button:hover {
    background: #007066;
}
@media (max-width: 720px) {
    .brief {
        padding: 8px 12px;
        gap: 4px;
        max-height: 27dvh;
        overflow: auto;
        flex-shrink: 0;
    }
    button {
        font-size: 12px;
        padding: 6px 9px;
    }
}
</style>
