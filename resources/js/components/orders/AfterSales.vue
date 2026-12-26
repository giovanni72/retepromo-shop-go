<script setup lang="ts">
import returnTexts from '../../../translations/ui/returns.json';
import { useInterfaceLanguage as returnLanguage } from '@/composables/interfaceLanguage';

import { Link, useForm } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import { useStoreLanguage } from '@/composables/storeLanguage';
import { variantDescription } from '@/types/cart';
import ProductThumbnail from '../ProductThumbnail.vue';
import type { OrderSnapshot } from '@/types/orders';
import { caseNumber, kinds, stages, type ReturnPanel } from '@/types/returns';
import { minorMoney } from '@/types/catalog';
import Button from '../Button.vue';
import Card from '../Card.vue';
import ReturnTimeline from './ReturnTimeline.vue';
const rt = returnLanguage(returnTexts);
const { locale, text } = useStoreLanguage();
const props = defineProps<{ panel: ReturnPanel; snapshot: OrderSnapshot; endpoint: string; admin?: boolean }>();
const opened = ref(false);
const form = useForm({
    kind: props.panel.kinds.includes('return') ? 'return' : 'support',
    reason: '',
    message: '',
    key: '',
    revision: props.panel.revision,
    photo: null as File | null,
    lines: props.panel.available.map((_, position) => ({ position, quantity: 0, reason: '' })),
});
const choose = computed(() => !['support', 'cancel'].includes(form.kind));
function submit() {
    if (!form.key)
        form.key = Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, '0')).join(
            '',
        );
    form.transform((data) => ({ ...data, lines: choose.value ? data.lines.filter((l) => l.quantity > 0) : [] })).post(
        props.endpoint,
        {
            preserveScroll: true,
            onSuccess: () => {
                opened.value = false;
                form.reset();
            },
        },
    );
}
function open() {
    opened.value = true;
}
defineExpose({ open });
</script>
<template>
    <Card id="after-sales" :title="rt('After-sales')" icon="package" class="scroll-mt-24">
        <div class="grid gap-4 text-sm">
            <div
                v-if="panel.balance.refunded || panel.balance.reserved || admin"
                class="flex flex-wrap gap-x-6 gap-y-2 rounded-lg bg-zinc-50 p-3"
            >
                <span v-if="panel.balance.refunded"
                    >{{ rt('Refunded') }} <b>{{ minorMoney(panel.balance.refunded, snapshot.currency) }}</b></span
                >
                <span v-if="panel.balance.reserved"
                    >{{ rt('Under review') }} <b>{{ minorMoney(panel.balance.reserved, snapshot.currency) }}</b></span
                >
                <span v-if="admin"
                    >{{ rt('Refundable balance') }}
                    <b>{{ minorMoney(panel.balance.remaining, snapshot.currency) }}</b></span
                >
                <span v-if="admin && panel.balance.held" class="text-amber-800">{{
                    rt('Operation pending or under review')
                }}</span>
            </div>
            <div v-for="c in panel.cases" :key="c.id" class="grid gap-3 border-b border-zinc-200 pb-4">
                <div class="flex flex-wrap items-center justify-between gap-3">
                    <Link
                        v-if="admin"
                        :href="'/admin/returns/' + c.id"
                        class="font-semibold text-mare-800 hover:underline"
                        >{{ caseNumber(c.id) }} · {{ rt(kinds[c.kind]!) }} →</Link
                    >
                    <b v-else>{{ caseNumber(c.id) }} · {{ rt(kinds[c.kind]!) }}</b>
                    <span class="rounded-full bg-zinc-100 px-3 py-1 text-xs font-medium">{{
                        rt(stages[c.stage]!)
                    }}</span>
                </div>
                <p v-for="line in c.items" :key="line.position">
                    {{ line.name }} · {{ line.code }} · {{ rt('Requested') }} {{ line.requested
                    }}<span v-if="line.approved">
                        · {{ rt('Approved') }} {{ line.approved }} · {{ rt('Received') }} {{ line.received }}</span
                    >
                </p>
                <details v-if="!admin">
                    <summary class="mb-3 cursor-pointer font-medium text-mare-800">
                        {{ rt('History and messages') }}
                    </summary>
                    <ReturnTimeline
                        :entry="c"
                        :events="panel.events.filter((e) => e.return_id === c.id)"
                        :endpoint="endpoint"
                        :photos="panel.photos"
                        write
                    />
                </details>
            </div>
            <Button v-if="panel.canOpen && !opened" class="w-fit" variant="secondary" @click="open">{{
                admin ? rt('Open after-sales case') : rt('Request support or a return')
            }}</Button>
            <form v-if="opened" class="grid gap-4" @submit.prevent="submit">
                <div class="grid gap-3 sm:grid-cols-2">
                    <label
                        >{{ rt('Request type')
                        }}<select v-model="form.kind" class="form-field">
                            <option v-for="kind in panel.kinds" :key="kind" :value="kind">
                                {{ rt(kinds[kind]!) }}
                            </option>
                        </select></label
                    >
                    <label
                        >{{ rt('Reason')
                        }}<input
                            v-model="form.reason"
                            class="form-field"
                            list="return-reasons"
                            maxlength="500"
                            required
                            :placeholder="rt('Select or enter a reason')"
                    /></label>
                    <datalist id="return-reasons">
                        <option v-for="reason in panel.reasons" :key="reason" :value="reason" />
                    </datalist>
                </div>
                <template v-if="choose">
                    <p v-if="!panel.partial && form.kind === 'return'" class="text-amber-800">
                        {{ rt('Select all available items. For a partial return, request support.') }}
                    </p>
                    <div
                        v-for="(line, i) in form.lines"
                        :key="i"
                        class="grid items-center gap-3 rounded-xl border border-zinc-200 p-3 sm:grid-cols-[1fr_7rem]"
                    >
                        <div v-if="snapshot.lines[i]" class="flex items-center gap-2 wrap-anywhere">
                            <ProductThumbnail
                                v-if="snapshot.lines[i].image || snapshot.lines[i].product_image"
                                :src="snapshot.lines[i].image || snapshot.lines[i].product_image || ''"
                                :name="snapshot.lines[i].name"
                            />
                            <div>
                                <b>{{
                                    text(snapshot.lines[i].name, snapshot.lines[i].name_en || snapshot.lines[i].name)
                                }}</b>
                                <p v-if="snapshot.lines[i].variant_values?.length" class="text-xs">
                                    {{ variantDescription(snapshot.lines[i], locale) }}
                                </p>
                                <p v-for="(print, n) in snapshot.lines[i].prints" :key="n" class="text-xs">
                                    {{ [print.position, print.technique, print.format].filter(Boolean).join(' · ') }}
                                </p>
                                <p class="text-xs text-zinc-600">
                                    {{ snapshot.lines[i]?.code }} · {{ rt('Available') }} {{ panel.available[i] }}
                                    {{ rt('of') }}
                                    {{ snapshot.lines[i]?.quantity }}
                                </p>
                            </div>
                        </div>
                        <label
                            >{{ rt('Quantity')
                            }}<input
                                v-model.number="line.quantity"
                                type="number"
                                step="1"
                                min="0"
                                :max="panel.available[i]"
                                class="form-field"
                                :disabled="!panel.available[i]"
                        /></label>
                        <label v-if="line.quantity > 0" class="sm:col-span-2"
                            >{{ rt('Item reason (optional)')
                            }}<input v-model="line.reason" class="form-field" maxlength="500" list="return-reasons"
                        /></label>
                    </div>
                </template>
                <label
                    >{{ rt('Message') }}<textarea v-model="form.message" class="form-field" maxlength="4000" rows="3" />
                </label>
                <label v-if="panel.photos"
                    >{{ rt('Attach photo · JPG or PNG, up to 3 MB')
                    }}<input
                        class="form-field"
                        type="file"
                        accept="image/jpeg,image/png"
                        @change="form.photo = ($event.target as HTMLInputElement).files?.[0] ?? null"
                /></label>
                <p v-for="e in form.errors" :key="e" role="alert" class="text-red-700">{{ e }}</p>
                <div class="flex flex-wrap gap-3">
                    <Button type="submit" :disabled="form.processing">{{
                        admin ? rt('Create case') : rt('Submit request')
                    }}</Button
                    ><Button
                        variant="secondary"
                        @click="
                            opened = false;
                            form.reset();
                        "
                        >{{ rt('Cancel') }}</Button
                    >
                </div>
            </form>
        </div>
    </Card>
</template>
