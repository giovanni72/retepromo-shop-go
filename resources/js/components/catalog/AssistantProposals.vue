<script setup lang="ts">
import { computed } from 'vue';
import type { useProposalGuide } from '../../composables/proposalGuide';
import { useStoreMoney } from '../../composables/storeMoney';
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import { productDetail, type Proposal, type Proposals } from '../../types/remo';
import messages from '../../../translations/ui/shop.json';
import CatalogImage from './CatalogImage.vue';

const props = defineProps<{
    data: Proposals;
    guide: ReturnType<typeof useProposalGuide>;
    hasPrevious: boolean;
    exhausted: boolean;
    name: string;
}>();
const emit = defineEmits<{ choose: [item: Proposal]; alternatives: [first: boolean] }>();
const tr = useInterfaceLanguage(messages);
const { money } = useRegionalFormat();
const { currency } = useStoreMoney();
const { visible, picked, comparing, costs, basis, advice, reason, toggle, leader, balance, techniques, chosen } =
    props.guide;
const price = (amount: number) => money(amount, currency.value);
function techniqueAdvice(card: Proposal) {
    const names = techniques(card).map((e) => e.technique?.toLowerCase() ?? '');
    if (names.some((name) => name.includes('monocolore')) && names.some((name) => name.includes('quadricromia'))) {
        return tr('For a single-colour logo I’d use one ink. For a multicolour design, consider four-colour printing.');
    }
    if (names.some((name) => name.includes('ricamo')) && names.some((name) => name.includes('stampa'))) {
        return tr('I’d choose embroidery for a textured logo or printing for a flat design.');
    }
    return '';
}
const compareLabel = computed(() =>
    picked.value.length ? tr('Compare selected (:count)', { count: picked.value.length }) : tr('Compare all'),
);
</script>
<template>
    <div class="selection" :class="{ comparing }">
        <div class="toolbar">
            <h2>{{ comparing ? tr('Comparison') : tr('Suggested products') }}</h2>
            <button v-if="comparing" class="pill" @click="comparing = false">← {{ tr('All suggestions') }}</button>
            <button v-else-if="data.total > 1" class="pill" :disabled="picked.length === 1" @click="comparing = true">
                <svg aria-hidden="true" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.6">
                    <rect x="2" y="3" width="6" height="14" rx="1.5" />
                    <rect x="12" y="3" width="6" height="14" rx="1.5" />
                </svg>
                {{ compareLabel }}
            </button>
        </div>
        <div class="advice" aria-live="polite">
            <strong>{{ tr(':name’s advice', { name }) }}</strong>
            <p>{{ advice }}</p>
        </div>
        <div class="comparison-note">
            <strong v-if="data.maximize">{{ tr('Maximum per model and technique, one variant per quote.') }}</strong>
            <strong v-if="costs && costs.high > costs.low"
                >{{ tr('Difference between totals') }} · {{ price(costs.high - costs.low) }} {{ basis }}</strong
            >
            <span>{{ tr('Estimates for the variant shown. Shipping excluded.') }}</span>
        </div>
        <div class="proposals" :style="{ '--count': visible.length }">
            <article v-for="(card, index) in visible" :key="card.slug" :class="{ picked: picked.includes(card.slug) }">
                <button class="card" @click="emit('choose', card)">
                    <span class="pic">
                        <CatalogImage
                            v-if="card.image"
                            :url="card.image"
                            :photo="card.estimate.image ? undefined : card.photo"
                            slot-size="tile"
                            :alt="card.name"
                        />
                        <span v-else>{{ card.estimate.family }}</span>
                    </span>
                    <span class="description">
                        <small class="sku"
                            >{{ card.brand_name ? card.brand_name + ' · ' : '' }}{{ card.estimate.sku }}</small
                        >
                        <b
                            >{{ card.name
                            }}<template v-if="card.estimate.variant"> · {{ card.estimate.variant }}</template></b
                        >
                        <span class="reason">{{ reason(card) }}</span>
                        <span v-if="productDetail(card.summary)" class="feature">{{
                            productDetail(card.summary)
                        }}</span>
                        <span class="spec"
                            >{{ card.estimate.example ? tr('Example') + ' · ' : '' }}{{ card.estimate.quantity }}
                            {{ tr('pcs') }} ·
                            {{ card.estimate.managed ? tr('Stock checked') : tr('Stock not tracked') }}</span
                        >
                        <span v-if="card.estimate.combination" class="spec"
                            >{{ card.estimate.technique }} · {{ card.estimate.position }}</span
                        >
                        <span v-else class="spec">{{ tr('Without printing') }}</span>
                    </span>
                    <span class="estimate">
                        <span
                            v-if="leader"
                            class="capacity"
                            :class="{ best: leader.estimate.quantity === card.estimate.quantity }"
                        >
                            {{ tr(':count pieces', { count: card.estimate.quantity }) }}
                        </span>
                        <span
                            v-if="costs && costs.high > costs.low && costs.low === costs.amounts[index]"
                            class="best"
                            >{{ tr('Lowest total') }}</span
                        >
                        <span v-else-if="comparing && costs && costs.amounts[index] > costs.low" class="delta"
                            >+ {{ price(costs.amounts[index] - costs.low) }} {{ basis }}</span
                        >
                        <span v-if="comparing" class="part"
                            >{{ tr('Goods') }} · {{ price(card.estimate.gross - card.estimate.print_gross) }}
                            {{ tr('incl. VAT') }}</span
                        >
                        <span v-if="card.estimate.combination" class="part"
                            >{{ tr('Printing incl. setup') }} · {{ price(card.estimate.print_gross) }}
                            {{ tr('incl. VAT') }}</span
                        >
                        <strong>{{ price(card.estimate.gross) }} <small>{{ tr('incl. VAT') }}</small></strong>
                        <small>{{ price(card.estimate.net) }} {{ tr('+ VAT') }}</small>
                        <b v-if="data.maximize" class="balance">{{ balance(card) }} · {{ basis }}</b>
                        <small
                            >{{ price(card.price_cents) }} {{ tr('average per piece') }} · {{ tr('incl. VAT') }}</small
                        >
                        <span class="open"
                            >{{ card.configured ? tr('Prepare quote') : tr('View item') }}
                            <span aria-hidden="true">→</span></span
                        >
                    </span>
                </button>
                <details v-if="card.techniques?.length" class="methods">
                    <summary>{{ tr('Compare printing techniques') }} ({{ card.techniques.length + 1 }})</summary>
                    <p v-if="techniqueAdvice(card)">{{ techniqueAdvice(card) }}</p>
                    <div
                        class="methods-list"
                        role="group"
                        :aria-label="tr('Compare printing techniques') + ' · ' + card.model"
                    >
                        <button
                            v-for="opt in techniques(card)"
                            :key="opt.combination"
                            type="button"
                            class="method"
                            :aria-pressed="opt.combination === card.estimate.combination"
                            @click="chosen[card.slug] = opt.combination!"
                        >
                            <span>
                                <b>{{ opt.technique }}</b>
                                <small>{{ opt.position }} · {{ opt.variant || opt.sku }}</small>
                                <small v-if="opt.tier_minimum">{{
                                    tr('Print tier from :count pieces', { count: opt.tier_minimum })
                                }}</small>
                            </span>
                            <span>
                                <b>{{ opt.quantity }} {{ tr('pcs') }}</b>
                                <small>{{ price(data.net_budget ? opt.net : opt.gross) }} {{ basis }}</small>
                            </span>
                        </button>
                    </div>
                </details>
                <button
                    v-if="data.total > 1 && !comparing"
                    class="pick"
                    :aria-pressed="picked.includes(card.slug)"
                    :aria-label="tr('Compare :model', { model: card.model })"
                    @click="toggle(card.slug)"
                >
                    <span aria-hidden="true">{{ picked.includes(card.slug) ? '✓' : '+' }}</span
                    >{{ picked.includes(card.slug) ? tr('Selected') : tr('Compare') }}
                </button>
            </article>
        </div>
        <div class="actions">
            <button v-if="!exhausted" class="pill" @click="emit('alternatives', false)">
                {{ tr('Show other models') }} →
            </button>
            <button v-if="hasPrevious" class="pill" @click="emit('alternatives', true)">
                {{ tr('First suggestions') }}
            </button>
            <button v-if="comparing" class="pill" @click="comparing = false">{{ tr('All suggestions') }}</button>
            <button v-else-if="picked.length > 1" class="pill" @click="comparing = true">{{ compareLabel }}</button>
        </div>
    </div>
</template>
<style scoped>
.selection {
    container-type: inline-size;
    display: flex;
    flex-direction: column;
    gap: 12px;
    line-height: 1.4;
}
button {
    color: inherit;
    cursor: pointer;
    background: none;
    font: inherit;
    border: 0;
    padding: 0;
}
button:disabled {
    opacity: 0.5;
    cursor: default;
}
button:focus-visible {
    outline: 3px solid #169a8d;
    outline-offset: 2px;
}
.toolbar,
.actions,
.pill,
.pick,
.comparison-note {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
}
.toolbar {
    justify-content: space-between;
}
h2 {
    font-size: clamp(20px, 3cqw, 26px);
    letter-spacing: -0.04em;
    font-weight: 700;
    line-height: 1.15;
}
.pill,
.pick {
    border-radius: 16px;
    border: 1px solid #c5dbd8;
    font-size: 13px;
    font-weight: 600;
    min-height: 36px;
    padding: 6px 12px;
    color: #085d54;
    background: white;
}
.pill svg {
    width: 16px;
}
.pill:enabled:hover,
.pick:enabled:hover,
.pick[aria-pressed='true'] {
    background: var(--p);
    border-color: #008871;
}
.advice {
    background: #edf8f4;
    border-inline-start: 3px solid var(--a);
    border-radius: 0 12px 12px 0;
    padding: 10px 14px;
    font-size: 14px;
    overflow-wrap: anywhere;
}
.advice strong {
    font-size: 13px;
    color: var(--a);
}
.advice p {
    margin: 2px 0 0;
}
.comparison-note {
    font-size: 12px;
    gap: 4px 14px;
    color: #4c646a;
}
.proposals {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 12px;
}
article {
    position: relative;
    display: flex;
    flex-direction: column;
    border: 1px solid var(--line);
    border-radius: 16px;
    background: white;
    transition:
        border-color 0.15s,
        box-shadow 0.15s;
}
article:focus-within,
article:hover {
    box-shadow: 0 4px 16px #113f3c0d;
    border-color: #82b5ad;
}
article.picked {
    border-color: var(--a);
    box-shadow: 0 0 0 1px var(--a);
}
.balance,
.capacity {
    color: #116056;
    font-size: 12px;
}
.methods {
    margin: 0 14px 12px;
    color: #15574f;
    font-size: 13px;
}
.methods summary {
    cursor: pointer;
    font-weight: 600;
    padding: 8px 0;
}
.methods p {
    margin: 0 0 8px;
    font-size: 12px;
}
.methods-list {
    display: grid;
    gap: 6px;
}
.methods .method {
    display: flex;
    justify-content: space-between;
    gap: 10px;
    text-align: left;
    font-size: 12px;
    border: 1px solid var(--line);
    padding: 9px;
    border-radius: 10px;
    overflow-wrap: anywhere;
    align-items: center;
}
.method span {
    display: grid;
    gap: 3px;
    min-width: 0;
}
.method span:last-child {
    text-align: right;
    flex: 0 0 34%;
}
.method[aria-pressed='true'] {
    background: #eaf6f3;
    border-color: var(--a);
}
.method[aria-pressed='true'] span:first-child b::before {
    content: '✓ ';
}
.card {
    display: grid;
    flex: 1;
    align-items: center;
    grid-template-columns: 18% 1fr 27%;
    gap: 16px;
    padding: 14px;
    text-align: left;
    overflow-wrap: anywhere;
    font-size: 13px;
}
.pic {
    height: 124px;
    display: grid;
    place-items: center;
    overflow: hidden;
    border-radius: 10px;
    background: #f6f7f5;
    min-width: 0;
    color: #627373;
}
.pic img {
    width: 100%;
    height: 100%;
    object-fit: contain;
    min-height: 0;
    mix-blend-mode: multiply;
}
.description,
.estimate {
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 0;
}
.description b {
    line-height: 1.18;
    font-size: 15px;
    letter-spacing: -0.02em;
}
.reason {
    font-weight: 600;
    color: #145850;
}
.feature,
.spec,
.part,
small {
    font-size: 12px;
    color: #52666e;
}
.feature::first-letter {
    text-transform: uppercase;
}
.estimate {
    align-items: flex-start;
    font-variant-numeric: tabular-nums;
    gap: 2px;
}
.estimate strong {
    font-size: 19px;
    line-height: 1.3;
}
.estimate strong small {
    font-weight: 500;
}
.best,
.delta {
    font-size: 11px;
    font-weight: 700;
    line-height: 1.4;
    background: var(--p);
    padding: 3px 7px;
    border-radius: 6px;
    color: #056256;
}
.delta {
    background: #f4f2ec;
    color: #78450e;
}
.open {
    display: flex;
    align-items: center;
    justify-content: space-between;
    align-self: stretch;
    gap: 4px;
    font-weight: 600;
    padding: 9px 12px;
    background: var(--a);
    color: white;
    margin-top: 8px;
    border-radius: 10px;
}
.card:hover .open {
    background: #034c47;
}
.pick {
    font-size: 12px;
    font-weight: 600;
    gap: 5px;
    align-self: flex-start;
    border-radius: 9px;
    min-height: 32px;
    padding: 4px 9px;
    margin: 0 14px 12px;
}
.pick span {
    font-size: 16px;
    line-height: 1;
}
.comparing .proposals {
    grid-template-columns: repeat(var(--count), minmax(0, 1fr));
}
.comparing .card {
    display: flex;
    align-items: stretch;
    flex-direction: column;
    gap: 10px;
}
.comparing .estimate {
    margin-top: auto;
}
@container (min-width:690px) {
    article:has(.pick) .methods {
        margin-left: calc(18% + 28px);
    }
    article:has(.pick) .pic {
        align-self: start;
        margin-bottom: 42px;
    }
    .pick {
        position: absolute;
        bottom: 0;
        left: 0;
        justify-content: center;
        width: calc(18% - 5px);
    }
}
@container (max-width:689px) {
    .proposals,
    .comparing .proposals {
        grid-template-columns: minmax(0, 1fr);
    }
    .card,
    .comparing .card {
        display: grid;
        grid-template-columns: 29% 1fr;
        gap: 10px;
        align-items: start;
        padding: 12px;
    }
    .pic {
        height: 108px;
    }
    .estimate {
        grid-column: 1/-1;
        display: grid;
        grid-template-columns: 1fr 1fr;
        align-items: center;
        gap: 4px 10px;
        border-top: 1px solid var(--line);
        padding-top: 8px;
    }
    .estimate .part,
    .estimate .best,
    .estimate .delta,
    .estimate .open {
        grid-column: 1/-1;
    }
    .best,
    .delta {
        justify-self: start;
    }
    .estimate strong {
        grid-column: 1/-1;
    }
    .open {
        margin-top: 5px;
    }
    .pick {
        margin: 0 12px 10px;
        align-self: stretch;
        justify-content: center;
    }
}
</style>
