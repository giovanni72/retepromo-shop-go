<script setup lang="ts">
import { useGuideLanguage } from '../../composables/guideLanguage';
const guideText = useGuideLanguage();
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { Link, router, usePage } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import { jsonRequest } from '../../types/requests';
import Alert from '../Alert.vue';
import Button from '../Button.vue';
import ButtonLink from '../ButtonLink.vue';
import Icon from '../Icon.vue';

import { setupSteps, type SetupProgress } from '../../composables/firstSteps';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{ progress: SetupProgress }>();
const page = usePage<{ purchaseCheck?: unknown }>();
const state = computed(() => page.props.firstSteps!);
const review = computed(() => new URL(page.url, 'http://localhost').searchParams.get('first_steps') === '1');
const busy = ref(false);
const error = ref('');
const steps = computed(() => setupSteps(props.progress, state.value, page.props.centralCatalogEnabled, guideText));
const done = computed(() => steps.value.filter((s) => s.done).length);
const next = computed(() => steps.value.find((s) => !s.done));
async function update(action: string) {
    if (busy.value) return;
    busy.value = true;
    error.value = '';
    try {
        await jsonRequest('/admin/first-steps', 'post', { action });
        router.visit(action === 'hide' || action === 'show' ? '/admin' : page.url, {
            preserveScroll: true,
            replace: true,
            onFinish: () => {
                busy.value = false;
            },
        });
    } catch {
        error.value = tr('Rescue failed, try again soon.');
        busy.value = false;
    }
}
</script>
<template>
    <section
        v-if="state.operator || review || (!state.hidden && next)"
        aria-labelledby="first-steps-title"
        class="surface-frame overflow-hidden text-sm"
    >
        <div class="grid gap-4 bg-linear-to-r from-mare-500/10 to-white p-5 sm:p-6">
            <div class="flex flex-wrap items-center justify-between gap-3">
                <div>
                    <h2 id="first-steps-title" class="text-lg font-semibold text-zinc-900">{{ tr('First steps') }}</h2>
                    <p class="text-zinc-600">
                        {{ next ? tr('Complete the store configuration.') : tr('You have completed all the steps.') }}
                    </p>
                </div>
                <ButtonLink v-if="next?.href" :href="next.href" icon="arrow-right" size="sm">{{
                    tr('Continue setup')
                }}</ButtonLink>
                <ButtonLink
                    v-else-if="!next && page.props.purchaseCheck"
                    href="/admin/diagnostics"
                    icon="check"
                    size="sm"
                    >{{ tr('Check how the store works') }}</ButtonLink
                >
            </div>
            <div class="flex items-center gap-4">
                <div
                    role="progressbar"
                    :aria-label="tr('Configuration store')"
                    :aria-valuenow="done"
                    :aria-valuemax="steps.length"
                    class="h-2 grow overflow-hidden rounded-full bg-zinc-200"
                >
                    <div
                        class="h-full rounded-full bg-mare-600"
                        :style="{ width: (done / steps.length) * 100 + '%' }"
                    ></div>
                </div>
                <span class="font-semibold whitespace-nowrap text-mare-800 tabular-nums"
                    >{{ done }} {{ tr('of [2]') }} {{ steps.length }} ·
                    {{ ((done / steps.length) * 100).toLocaleString(formats.locale.value) }}%</span
                >
            </div>
        </div>
        <ol class="divide-y divide-zinc-100 px-5 sm:px-6">
            <li v-for="step in steps" :key="step.label" class="flex flex-wrap items-center gap-x-4 gap-y-2 py-3">
                <div class="flex min-w-0 grow items-center gap-3">
                    <span
                        :class="step.done ? 'bg-mare-600 text-white' : 'border border-zinc-300'"
                        class="grid size-5 shrink-0 place-items-center rounded-full"
                        ><Icon v-if="step.done" name="check" size="sm"
                    /></span>
                    <div>
                        <span class="sr-only">{{ step.done ? tr('Completed') : tr('Incomplete') }}</span>
                        <span class="font-medium text-zinc-900">{{ step.label }}</span>
                        <span v-if="step.action === 'restore-logo'" class="ml-2 text-xs text-zinc-500">{{
                            tr('Skipped')
                        }}</span>
                        <p v-if="!step.done" class="mt-0.5 text-xs break-words text-zinc-600">{{ step.hint }}</p>
                    </div>
                </div>
                <div class="ml-auto flex items-center gap-3">
                    <Button
                        v-if="step.action"
                        size="sm"
                        variant="secondary"
                        :disabled="busy"
                        @click="update(step.action)"
                        >{{ step.button }}</Button
                    >
                    <Link v-if="step.href" :href="step.href" class="font-semibold text-mare-800 hover:underline"
                        >{{ step.done ? tr('Edit') : (step.linkLabel ?? 'Configura')
                        }}<span class="sr-only"> {{ step.label }}</span></Link
                    >
                </div>
            </li>
        </ol>
        <footer class="flex flex-wrap items-center justify-between gap-2 border-t border-zinc-100 px-5 py-3 sm:px-6">
            <span v-if="state.operator" class="text-xs text-zinc-600">{{
                tr('Progress is shared with the customer.')
            }}</span>
            <span v-else class="text-xs text-zinc-600">{{
                tr('Open the list from Store Settings → First Steps.')
            }}</span>
            <Button
                v-if="next && !state.operator"
                size="sm"
                variant="text"
                :disabled="busy"
                @click="update(state.hidden ? 'show' : 'hide')"
                >{{ state.hidden ? tr('Show in the dashboard') : tr('Hide tips') }}</Button
            >
            <ButtonLink v-else-if="!state.operator" href="/admin" size="sm" variant="text">{{
                tr('Close')
            }}</ButtonLink>
            <Alert v-if="error" tone="error">{{ error }}</Alert>
        </footer>
    </section>
</template>
