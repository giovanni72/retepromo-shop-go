import { computed, ref, watch, type ComputedRef } from 'vue';
import {
    type Proposal,
    type Proposals,
    productDetail,
    proposalCosts,
    selectedProposal,
    mostPieces,
} from '../types/remo';
import { useInterfaceLanguage } from './interfaceLanguage';
import { useRegionalFormat } from './regionalFormat';
import { useStoreMoney } from './storeMoney';
import messages from '../../translations/ui/shop.json';

export function useProposalGuide(result: ComputedRef<Proposals | undefined>) {
    const tr = useInterfaceLanguage(messages);
    const { money } = useRegionalFormat();
    const { currency } = useStoreMoney();
    const price = (amount: number) => money(amount, currency.value);
    const picked = ref<string[]>([]);
    const comparing = ref(false);
    const chosen = ref<Record<string, number>>({});
    watch(
        result,
        () => {
            picked.value = [];
            comparing.value = false;
            chosen.value = {};
        },
        { flush: 'sync' },
    );
    const selected = computed(() => result.value?.items.map((c) => selectedProposal(c, chosen.value[c.slug])) ?? []);
    const visible = computed(() => {
        const all = selected.value;
        return comparing.value && picked.value.length >= 2 ? all.filter((c) => picked.value.includes(c.slug)) : all;
    });
    const costs = computed(() => result.value && proposalCosts(result.value, visible.value));
    const basis = computed(() => (result.value?.net_budget ? tr('+ VAT') : tr('incl. VAT')));
    const leader = computed(() =>
        result.value?.maximize ? mostPieces(visible.value, result.value.net_budget) : undefined,
    );
    function techniques(card: Proposal) {
        const row = result.value?.items.find((c) => c.slug === card.slug);
        return row ? [row.estimate, ...(row.techniques ?? [])] : [];
    }

    function balance(card: Proposal) {
        const total = result.value?.limits?.total;
        if (total == null) return '';
        const spent = result.value?.net_budget ? card.estimate.net : card.estimate.gross;
        return tr(':amount left', { amount: price(total - spent) });
    }

    function label(card: Proposal) {
        const title = card.name.split(' - ').at(-1)?.trim();
        const model = title && title.length <= 40 ? title : card.model;
        const variant = card.estimate.variant;
        return variant && variant.length <= 30 ? model + ' (' + variant + ')' : model;
    }

    function reason(card: Proposal) {
        const { family, position, combination } = card.estimate;
        const event = result.value?.occasion === 'event';
        const facts = productDetail(card.summary);
        if (/\bacciaio 304\b/i.test(facts))
            return result.value?.recipient === 'clients'
                ? tr('I’d choose the steel finish for a client gift.')
                : tr('Choose this if you prefer 304 steel to aluminium.');
        if (/\balluminio\b/i.test(facts) && /750\s*ml/i.test(facts))
            return tr('The 750 ml aluminium bottle is handy for longer outings.');
        if (/\balluminio\b/i.test(facts) && /500\s*ml/i.test(facts))
            return tr('A compact 500 ml aluminium bottle for everyday use.');
        if (/\bcotone pettinato\b/i.test(facts))
            return tr('Combed cotton is a good choice for a team polo worn regularly.');
        if (/\bcotone organico\b/i.test(facts)) return tr('Consider this if cotton sourcing matters to your team.');
        if (/\bvetro effetto ghiaccio\b/i.test(facts))
            return tr('The frosted glass gives the gift a distinctive finish.');
        if (/\b(?:supporto cellulare|portacellulare)\b/i.test(facts))
            return tr('I’d choose this for someone who keeps a phone on their desk.');
        if (/\bportascarpe\b/i.test(facts)) return tr('Best suited to a sports event or the gym.');
        if (/\bmanici lunghi\b/i.test(facts)) return tr('The long handles make it easy to carry on the shoulder.');
        if (/\bpaglia di frumento\/abs\b/i.test(facts))
            return tr('I’d choose this for its distinctive wheat straw and ABS blend.');
        if (/\b(?:plastica e sughero|fusto in sughero)\b/i.test(facts))
            return tr('Consider this if you like a cork detail.');
        if (/\bscatola singola con finestra\b/i.test(facts))
            return tr('The individual window box lets you see the gift.');
        if (/\bmoschettone in metallo\b/i.test(facts)) return tr('The metal clip is handy for carrying it on a bag.');
        if (/\bfinitura opaca\b/i.test(facts)) return tr('I’d choose this for a matt finish.');
        if (/^(penne|matite|pens|pencils)\b/i.test(family))
            return event
                ? tr('Easy to hand out at the stand and useful for taking notes.')
                : tr('A practical choice for notes and meetings.');
        if (/^(shopper|borse|sacche|bags)\b/i.test(family))
            return event
                ? tr('Visitors can carry brochures and samples around the fair.')
                : tr('Useful for carrying documents or everyday shopping.');
        if (/^(tazze|mugs)\b/i.test(family)) return tr('I’d pick this for coffee breaks at the office.');
        if (/^(borracce|bottiglie|bottles)\b/i.test(family)) return tr('A gift to use away from the desk, too.');
        if (/^(blocchi|taccuini|quaderni|notebooks)\b/i.test(family))
            return tr('Useful for collecting notes during a talk.');
        if (/^(polo|t-shirt|felpe|magliette)\b/i.test(family))
            return tr('I’d use it to give the team a coordinated look.');
        if (/^zaini\b/i.test(family)) return tr('A practical gift for the commute.');
        if (combination && position) return tr('You can place your design here · :position', { position }) + '.';
        return card.estimate.example
            ? tr('A starting point to check at your quantity.')
            : tr('Fits the quantity you requested.');
    }

    function explain(card: Proposal) {
        const c = costs.value;
        const benefit = reason(card);
        const facts = productDetail(card.summary);
        if (leader.value) return [lot(card), benefit, facts].filter(Boolean).join(' ');
        if (!c) return [label(card) + '.', benefit, facts].filter(Boolean).join(' ');
        const amount = c.amounts[visible.value.indexOf(card)];
        const total = price(amount) + ' ' + basis.value;
        const extra =
            amount > c.low
                ? tr('This costs :amount more than :model.', {
                      amount: price(amount - c.low) + ' ' + basis.value,
                      model: label(c.cheapest[0]),
                  })
                : '';
        return [label(card) + ' · ' + total + '.', benefit, extra, facts].filter(Boolean).join(' ');
    }

    function lot(card: Proposal) {
        const e = card.estimate;
        const amount = price(result.value?.net_budget ? e.net : e.gross);
        return tr(':model fits :count pieces at :amount.', {
            model: label(card),
            count: e.quantity,
            amount: amount + ' ' + basis.value,
        });
    }

    const advice = computed(() => {
        const rows = visible.value;
        if (!rows.length) return '';
        if (leader.value) {
            const pick = leader.value;
            const clientGift =
                result.value?.recipient === 'clients' &&
                rows.find((row) => row !== pick && /\bacciaio 304\b/i.test(productDetail(row.summary)));
            const other = clientGift || rows.find((row) => row !== pick && reason(row) !== reason(pick));
            const diff = pick.estimate.quantity - (other?.estimate.quantity ?? 0);
            return [
                lot(pick),
                reason(pick),
                other && diff > 0
                    ? tr('For :count fewer pieces, consider :model.', { count: diff, model: label(other) })
                    : other
                      ? label(other) + ' ·'
                      : '',
                other && reason(other),
            ]
                .filter(Boolean)
                .join(' ');
        }
        const c = costs.value;
        if (!c) return tr('These are sample quantities. Tell me how many you need to compare like for like.');
        const pick = c.cheapest[0];
        let lead = tr('I’d start with :model.', { model: label(pick) });
        if (rows.length > 1) {
            if (c.high === c.low)
                lead = tr('The totals match. Choose by use and finish.') + ' ' + rows.map(label).join(' / ') + '.';
            else if (c.cheapest.length > 1)
                lead = tr(':models tie for the lowest total.', { models: c.cheapest.map(label).join(' / ') });
            else lead = tr('I’d pick :model to keep costs down.', { model: label(pick) });
        }
        const difference =
            c.high > c.low
                ? tr('You save :amount compared with :model.', {
                      amount: price(c.high - c.low) + ' ' + basis.value,
                      model: label(rows[c.amounts.indexOf(c.high)]),
                  })
                : '';
        const margin =
            c.remaining !== undefined
                ? tr('That leaves :amount in your budget before shipping.', { amount: price(c.remaining) })
                : '';
        const benefit = c.cheapest.length === 1 ? reason(pick) : '';
        const other = rows.find((row) => reason(row) !== reason(pick));
        if (comparing.value && other && difference && other === rows[c.amounts.indexOf(c.high)]) {
            const tradeoff = tr(':model costs :amount more. :reason', {
                model: label(other),
                amount: price(c.high - c.low) + ' ' + basis.value,
                reason: reason(other),
            });
            return [lead, benefit, margin, tradeoff].filter(Boolean).join(' ');
        }
        const tradeoff = comparing.value && other ? label(other) + ' · ' + reason(other) : '';
        return [lead, benefit, margin, difference, tradeoff].filter(Boolean).join(' ');
    });

    function toggle(slug: string) {
        picked.value = picked.value.includes(slug) ? picked.value.filter((s) => s !== slug) : [...picked.value, slug];
    }

    return {
        picked,
        comparing,
        visible,
        selected,
        chosen,
        techniques,
        leader,
        balance,
        costs,
        basis,
        advice,
        reason,
        explain,
        toggle,
    };
}
