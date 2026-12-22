<script setup lang="ts">
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { computed, ref } from 'vue';
import { Link, router } from '@inertiajs/vue3';
import { useAdminPermissions } from '../../composables/adminPermissions';
import Button from '../Button.vue';
import Icon from '../Icon.vue';
import { mediaSize as sizeText, spaceSummary, type Space } from './mediaSpace';
const formats = useRegionalFormat();
const mediaSize = (bytes: number) => sizeText(bytes, formats.locale.value);

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{ space?: Space | null }>();
const can = useAdminPermissions();
const summary = computed(() => props.space && spaceSummary(props.space));
const blocked = computed(() => summary.value?.state === 'full' || summary.value?.state === 'over');
const refreshing = ref(false);
function refresh() {
    if (refreshing.value) return;
    refreshing.value = true;
    router.reload({ only: ['mediaSpace'], onFinish: () => (refreshing.value = false) });
}
</script>

<template>
    <section
        class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs"
        aria-labelledby="media-space-title"
        :aria-busy="space === undefined || refreshing"
    >
        <div class="flex flex-wrap items-center justify-between gap-3">
            <h2 id="media-space-title" class="flex items-center gap-2 font-semibold text-zinc-900">
                <Icon name="folder" class="text-mare-700" /> {{ tr('Media storage') }}
            </h2>
            <div class="flex flex-wrap items-center gap-4">
                <Link
                    v-if="can('media.read')"
                    href="/admin/media"
                    class="text-sm font-semibold text-mare-800 hover:underline"
                    >{{ tr('Media library') }}</Link
                >
                <Button
                    size="sm"
                    variant="secondary"
                    icon="refresh"
                    :disabled="refreshing || space === undefined"
                    @click="refresh"
                >
                    {{ refreshing ? tr('Update…') : tr('Update') }}
                </Button>
            </div>
        </div>
        <div class="mt-4 text-sm" aria-live="polite">
            <p v-if="space === undefined" class="text-zinc-600">{{ tr('Calculation of space in progress…') }}</p>
            <p v-else-if="!space || !summary" class="text-amber-900">
                {{ tr('Temporarily unavailable space. Try again shortly.') }}
            </p>
            <template v-else>
                <dl class="grid grid-cols-2 gap-3 tabular-nums sm:grid-cols-3">
                    <div>
                        <dt class="text-zinc-600">{{ tr('Used') }}</dt>
                        <dd class="text-lg font-semibold">{{ mediaSize(space.used) }}</dd>
                    </div>
                    <div>
                        <dt class="text-zinc-600">{{ tr('In stock') }}</dt>
                        <dd class="text-lg font-semibold">
                            {{ summary.available === null ? tr('Without limit') : mediaSize(summary.available) }}
                        </dd>
                    </div>
                    <div v-if="space.limit">
                        <dt class="text-zinc-600">{{ tr('Total') }}</dt>
                        <dd class="text-lg font-semibold">{{ mediaSize(space.limit) }}</dd>
                    </div>
                </dl>
                <div v-if="summary.percent !== null" class="mt-3 flex items-center gap-3">
                    <div
                        class="h-2 flex-1 overflow-hidden rounded-full bg-zinc-100"
                        role="meter"
                        :aria-label="tr('Average quote used')"
                        aria-valuemin="0"
                        aria-valuemax="100"
                        :aria-valuenow="summary.percent"
                    >
                        <div
                            class="h-full rounded-full"
                            :class="
                                blocked ? 'bg-red-600' : summary.state === 'warning' ? 'bg-amber-500' : 'bg-mare-600'
                            "
                            :style="{ width: summary.percent + '%' }"
                        ></div>
                    </div>
                    <span class="font-semibold tabular-nums">{{ summary.percent }}%</span>
                </div>
                <p
                    v-if="blocked || summary.state === 'warning'"
                    class="mt-3 flex items-start gap-2 rounded-lg p-3"
                    :class="blocked ? 'bg-red-50 text-red-900' : 'bg-amber-50 text-amber-950'"
                >
                    <Icon name="warning" class="shrink-0" />
                    <span>
                        <strong v-if="summary.state === 'over'"
                            >{{ tr('Overtaken share') }} {{ mediaSize(space.used - space.limit) }}.</strong
                        >
                        <strong v-else-if="blocked">{{ tr('Exhausted space.') }}</strong>
                        <strong v-else>{{ tr('Exhaust space.') }}</strong>
                        <template v-if="blocked"> {{ tr('The new loads are blocked.') }} </template>
                        {{ tr('Clear space by emptying the basket or request an increase in the share.') }}
                    </span>
                </p>
                <p class="mt-3 text-xs text-zinc-600">
                    {{
                        tr(
                            'The count includes the basket and the formats generated. Shared photos of the central catalog are excluded.',
                        )
                    }}
                </p>
            </template>
        </div>
    </section>
</template>
