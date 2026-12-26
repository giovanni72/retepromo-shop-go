<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue';
import { Link } from '@inertiajs/vue3';
import { useAdminPermissions } from '../../composables/adminPermissions';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import { useRegionalFormat } from '../../composables/regionalFormat';
import shopLabels from '../../../translations/ui/shop.json';
import messagesIT from '../../../translations/ui/adminPanel.json';
import type { Choice, Options, Preview } from '../../types/purchases';
import { countryOptions } from '../../types/checkout-methods';
import { jsonRequest } from '../../types/requests';
import Alert from '../Alert.vue';
import Button from '../Button.vue';
import Card from '../Card.vue';

const tr = useInterfaceLanguage(messagesIT);
const fieldLabel = useInterfaceLanguage(shopLabels);
const requiredLabel = (name: string) => fieldLabel(('field.' + name) as keyof typeof shopLabels);
const can = useAdminPermissions();
const formats = useRegionalFormat();
const props = defineProps<{ options: Options }>();
const form = reactive({
    country: props.options.countries?.includes(props.options.country)
        ? props.options.country
        : (props.options.countries?.[0] ?? ''),
    kind: 'private',
    account: 'guest',
    group_id: 0,
    coupon: '',
    shipping_id: 0,
    payment_id: 0,
    items: [] as (Choice & { quantity: number })[],
});
const search = ref('');
const choices = ref<Choice[]>([]);
const searched = ref(false);
const searching = ref(false);
const busy = ref(false);
const error = ref('');
const result = ref<Preview>();
const key = (p: Choice) => p.product_id + '-' + p.variant_id;
const money = (n: string) => formats.money(n, result.value?.currency);
const methods = computed(() =>
    (props.options.methods ?? []).filter(
        (m) => m.countries?.includes(form.country) || (!m.shipping && !m.countries?.length),
    ),
);
const available = computed(() => choices.value.filter((p) => !form.items.some((line) => key(line) === key(p))));
let controller: AbortController | undefined;
async function find() {
    controller?.abort();
    const request = new AbortController();
    controller = request;
    error.value = '';
    searching.value = true;
    searched.value = false;
    choices.value = [];
    try {
        const list = await jsonRequest<Choice[]>(
            '/admin/diagnostics/products?q=' + encodeURIComponent(search.value.trim()),
            'get',
            undefined,
            request.signal,
        );
        if (request.signal.aborted) return;
        choices.value = list ?? [];
        searched.value = true;
    } catch (e) {
        if (!request.signal.aborted && e instanceof Error) error.value = e.message;
    } finally {
        if (!request.signal.aborted) searching.value = false;
    }
}
onBeforeUnmount(() => controller?.abort());
watch(search, () => {
    controller?.abort();
    searched.value = false;
    searching.value = false;
    choices.value = [];
});
watch(
    () => form.country,
    () => {
        form.shipping_id = 0;
        form.payment_id = 0;
    },
);
watch(
    () => form.account,
    () => (form.group_id = 0),
);
watch(form, () => {
    result.value = undefined;
    error.value = '';
});
async function simulate() {
    if (busy.value) return;
    busy.value = true;
    result.value = undefined;
    error.value = '';
    try {
        const items = form.items.map(({ product_id, variant_id, quantity }) => ({ product_id, variant_id, quantity }));
        result.value = await jsonRequest<Preview>('/admin/diagnostics/preview', 'post', { ...form, items });
    } catch (e) {
        if (e instanceof Error) error.value = e.message;
    } finally {
        busy.value = false;
    }
}
const checkout = can('settings.read') && '/admin/settings?section=checkout';
const reasons: Record<string, [string, string | false]> = {
    country: [tr('Select a destination in checkout settings first.'), checkout],
    guest: [tr('Guests need an account to order.'), checkout],
    confirmation: [
        tr('New accounts cannot confirm their email. Check SMTP and the public URL.'),
        can('email.read') && '/admin/settings/email?view=transport',
    ],
    item: [tr('Check quantity and availability.'), '/admin/catalog/products'],
    coupon: [tr('Check the coupon or remove it.'), can('promotions.read') && '/admin/settings/coupons'],
    shipping: [tr('Choose a compatible delivery method.'), '/admin/settings/shipping'],
    payment: [tr('Check payment minimums and compatibility with this cart.'), '/admin/settings/payments'],
};
const why = computed(() => reasons[result.value?.reason ?? '']);
const unavailable: Record<string, string> = {
    minimum: tr('Below the payment minimum'),
    gateway: tr('Check the provider, currency and amount limits.'),
    fee: tr('Assign valid tax classes to shipping and payment fees to make them available.'),
    zero: tr('No payment due'),
    bank: tr('Fix the beneficiary and IBAN to offer bank transfers.'),
    shipping: tr('Choose a compatible delivery method.'),
};
</script>
<template>
    <Card icon="cart" :title="tr('Simulate a cart')">
        <Alert v-if="!options.countries?.length" tone="warning"
            >{{ reasons.country[0] }}
            <Link v-if="checkout" :href="checkout" class="underline">{{ tr('Open settings') }}</Link></Alert
        >
        <fieldset v-else :disabled="busy" class="grid min-w-0 gap-4">
            <form class="flex flex-wrap items-end gap-2" @submit.prevent="find">
                <label class="grid min-w-48 grow gap-1 font-medium"
                    >{{ tr('Search by name, code or SKU') }}
                    <input class="form-field" v-model="search" type="search" maxlength="120" />
                </label>
                <Button type="submit" variant="secondary" :disabled="searching">{{ tr('Search') }}</Button>
            </form>
            <p v-if="searched && !available.length">{{ tr('No matching products') }}</p>
            <div
                v-if="available.length"
                class="max-h-56 divide-y divide-zinc-100 overflow-y-auto rounded-lg border border-zinc-200"
            >
                <button
                    v-for="p in available"
                    :key="key(p)"
                    type="button"
                    class="flex w-full items-center justify-between gap-3 p-3 text-left hover:bg-mare-500/5 disabled:opacity-50"
                    :disabled="form.items.length >= 10"
                    @click="form.items.push({ ...p, quantity: p.minimum })"
                >
                    <span
                        >{{ p.name }} · {{ p.code
                        }}<small class="block text-zinc-500"
                            >{{ tr('Minimum / pack / stock') }} · {{ p.minimum }} / {{ p.packs }} /
                            {{ p.stock ?? '∞' }}</small
                        ></span
                    ><span class="font-semibold text-mare-800">{{ tr('Add') }}</span>
                </button>
            </div>
            <form class="grid gap-4" @submit.prevent="simulate">
                <div
                    v-for="(p, i) in form.items"
                    :key="key(p)"
                    class="flex flex-wrap items-center gap-3 border-b border-zinc-100 pb-3"
                >
                    <div class="min-w-36 flex-1">
                        <strong>{{ p.code }}</strong> · {{ p.name }}
                        <div class="text-xs text-zinc-600">
                            {{ tr('Minimum / pack / stock') }} · {{ p.minimum }} / {{ p.packs }} / {{ p.stock ?? '∞' }}
                        </div>
                    </div>
                    <label class="grid w-28 gap-1"
                        >{{ tr('Quantity')
                        }}<input
                            v-model.number="p.quantity"
                            type="number"
                            min="1"
                            max="999999"
                            required
                            class="form-field"
                    /></label>
                    <Button variant="secondary" size="sm" @click="form.items.splice(i, 1)">{{ tr('Remove') }}</Button>
                </div>
                <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                    <label class="grid gap-1"
                        >{{ tr('Country')
                        }}<select v-model="form.country" class="form-field">
                            <option v-for="c in countryOptions(options.countries)" :key="c.value" :value="c.value">
                                {{ c.label }}
                            </option>
                        </select></label
                    >
                    <label class="grid gap-1"
                        >{{ tr('Customer profile')
                        }}<select v-model="form.account" class="form-field">
                            <option value="guest">{{ tr('Guest') }}</option>
                            <option value="registered">{{ tr('Active customer') }}</option>
                            <option value="new">{{ tr('New registration') }}</option>
                        </select></label
                    >
                    <label class="grid gap-1"
                        >{{ tr('Customer type')
                        }}<select v-model="form.kind" class="form-field">
                            <option value="private">{{ tr('Individual') }}</option>
                            <option value="business">{{ tr('Business') }}</option>
                        </select></label
                    >
                    <label v-if="form.account === 'registered' && options.groups?.length" class="grid gap-1"
                        >{{ tr('Customer group')
                        }}<select v-model="form.group_id" class="form-field">
                            <option :value="0">{{ tr('Default') }}</option>
                            <option v-for="g in options.groups" :key="g.id" :value="g.id">{{ g.name_it }}</option>
                        </select></label
                    >
                    <label v-if="can('promotions.read')" class="grid gap-1"
                        >{{ tr('Coupon code')
                        }}<input class="form-field" v-model.trim="form.coupon" maxlength="100" autocomplete="off"
                    /></label>
                    <label class="grid gap-1"
                        >{{ tr('Delivery method')
                        }}<select v-model="form.shipping_id" class="form-field">
                            <option :value="0">{{ tr('Automatic') }}</option>
                            <option v-for="m in methods.filter((x) => x.shipping)" :key="m.id" :value="m.id">
                                {{ m.name }}
                            </option>
                        </select></label
                    >
                    <label class="grid gap-1"
                        >{{ tr('Payment method')
                        }}<select v-model="form.payment_id" class="form-field">
                            <option :value="0">{{ tr('Automatic') }}</option>
                            <option v-for="m in methods.filter((x) => !x.shipping)" :key="m.id" :value="m.id">
                                {{ m.name }}
                            </option>
                        </select></label
                    >
                </div>
                <div class="flex flex-wrap items-center gap-3">
                    <Button type="submit" :disabled="!form.items.length || busy">{{
                        busy ? tr('Check in progress…') : tr('Run simulation')
                    }}</Button>
                    <span v-if="!form.items.length" class="text-xs text-zinc-500">{{
                        tr('Choose a product or variant')
                    }}</span>
                </div>
            </form>
        </fieldset>
        <Alert v-if="error" tone="error">{{ error }}</Alert>
        <div v-if="result" class="grid min-w-0 gap-3" aria-live="polite">
            <Alert :tone="result.total && !result.closed ? 'success' : 'warning'">
                <strong>{{
                    result.total && !result.closed ? tr('Purchase possible') : tr('Purchase unavailable')
                }}</strong>
                <p v-if="result.closed">
                    {{ tr('Maintenance closes the store to customers. Disable it when ready.') }}
                </p>
                <p v-if="result.issue">{{ result.issue }}</p>
                <p v-if="why">
                    {{ why[0] }} <Link v-if="why[1]" :href="why[1]" class="underline">{{ tr('Open settings') }}</Link>
                </p>
            </Alert>
            <div v-if="result.lines?.length" class="grid gap-4 rounded-lg bg-zinc-50 p-4 lg:grid-cols-2">
                <div class="grid content-start gap-2">
                    <p class="text-xs font-medium text-zinc-600">
                        {{ tr('Unit price') }} ·
                        {{ result.mode === 'inclusive' ? tr('VAT included') : tr('VAT excluded') }}
                    </p>
                    <p v-for="(line, i) in result.lines" :key="i">
                        {{ line.code }} · {{ line.quantity }} × {{ money(line.price) }} · {{ tr('VAT') }}
                        {{ line.rate / 100 }}%
                        <span v-if="line.promo !== '0'"> · {{ tr('Promotion per unit') }} {{ money(line.promo) }}</span
                        ><strong class="block text-red-700">{{ line.issue }}</strong>
                    </p>
                    <p v-if="result.group !== '0'">
                        {{ tr('Group adjustment including VAT') }} {{ money((-BigInt(result.group)).toString()) }}
                    </p>
                    <p v-if="result.discount !== '0'">{{ tr('Coupon discount') }} −{{ money(result.discount) }}</p>
                </div>
                <dl
                    v-if="result.reason !== 'item'"
                    class="grid grid-cols-[1fr_auto] content-start gap-x-3 gap-y-2 tabular-nums"
                >
                    <dt>{{ tr('Goods including VAT') }}</dt>
                    <dd class="text-right">{{ money(result.goods.gross) }}</dd>
                    <template v-for="method in result.methods?.filter((m) => m.selected && m.fee)" :key="method.id"
                        ><dt>{{ method.name }}</dt>
                        <dd class="text-right">{{ money(method.fee!.gross) }}</dd></template
                    >
                    <template v-if="result.total"
                        ><dt>{{ tr('Net amount') }}</dt>
                        <dd class="text-right">{{ money(result.total.net) }}</dd>
                        <dt>{{ tr('VAT') }}</dt>
                        <dd class="text-right">{{ money(result.total.tax) }}</dd>
                        <dt class="font-bold">{{ tr('Total') }}</dt>
                        <dd class="text-right font-bold">{{ money(result.total.gross) }}</dd></template
                    >
                </dl>
            </div>
            <ul class="divide-y divide-zinc-100">
                <li v-for="method in result.methods" :key="method.id" class="flex flex-wrap justify-between gap-2 py-2">
                    <span :class="method.selected && 'font-semibold'"
                        >{{ method.name }}
                        <small v-if="method.threshold !== '0'">
                            · {{ tr('Threshold') }} {{ money(method.threshold) }}</small
                        ></span
                    >
                    <span>{{ method.fee ? money(method.fee.gross) : unavailable[method.reason ?? ''] }}</span>
                </li>
            </ul>
            <details v-if="result.required?.length" class="text-xs text-zinc-600">
                <summary class="cursor-pointer font-semibold">{{ tr('Required customer details') }}</summary>
                {{ result.required.map(requiredLabel).join(' · ') }}
            </details>
        </div>
    </Card>
</template>
