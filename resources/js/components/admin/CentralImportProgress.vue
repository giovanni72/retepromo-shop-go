<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { computed, onBeforeUnmount, onMounted, useId, useTemplateRef, watch } from 'vue';
import Button from '../Button.vue';
import Icon from '../Icon.vue';

const tr = useInterfaceLanguage(messagesIT);
export type CatalogBatch = {
    sync: boolean;
    total: number;
    current: { name: string; model: string; thumbnail: string } | null;
    completed: number;
    skipped: number;
    failures: string[];
    warnings: string[];
};

const props = defineProps<{ batch: CatalogBatch }>();
const emit = defineEmits<{ close: [] }>();
const dialog = useTemplateRef<HTMLDialogElement>('dialog');
const title = useId();
const processed = computed(() => props.batch.completed + props.batch.skipped + props.batch.failures.length);
const percentage = computed(() => Math.floor((processed.value * 100) / props.batch.total));
const heading = computed(() => {
    const operation = props.batch.sync ? tr('Sincronizzazione', 'Synchronization') : tr('Importazione', 'Import run');
    if (props.batch.current) return operation + ' in corso';
    if (props.batch.failures.length) return operation + ' ' + tr('con errori', 'with errors');
    if (props.batch.warnings.length) return operation + ' ' + tr('con avvisi', 'with warnings');
    return operation + ' completata';
});

function warnOnExit(event: BeforeUnloadEvent) {
    event.preventDefault();
    event.returnValue = true;
}

onMounted(() => {
    dialog.value?.showModal();
    watch(
        () => !!props.batch.current,
        (running, _, cleanup) => {
            if (!running) return;
            window.addEventListener('beforeunload', warnOnExit);
            cleanup(() => window.removeEventListener('beforeunload', warnOnExit));
        },
        { immediate: true },
    );
});
onBeforeUnmount(() => dialog.value?.close());
</script>

<template>
    <Teleport to="body">
        <dialog
            ref="dialog"
            :aria-labelledby="title"
            class="m-auto max-h-[92dvh] w-[min(32rem,92vw)] max-w-none overflow-auto rounded-2xl bg-white text-zinc-900 shadow-2xl backdrop:bg-zinc-950/50 backdrop:backdrop-blur-xs"
            @cancel.prevent="!batch.current && emit('close')"
        >
            <header class="flex items-center gap-4 bg-mare-800 px-5 py-5 text-white sm:px-7">
                <div class="grid size-12 shrink-0 place-items-center rounded-full bg-white/10 ring-1 ring-white/25">
                    <Icon
                        v-if="batch.current"
                        name="refresh"
                        class="motion-safe:animate-spin motion-safe:[animation-duration:2s]"
                    />
                    <Icon
                        v-else-if="batch.failures.length || batch.warnings.length"
                        name="warning"
                        class="text-amber-200"
                    />
                    <Icon v-else name="check" />
                </div>
                <div>
                    <p class="text-xs font-medium tracking-widest text-white/75 uppercase">
                        {{ tr('Central catalogue') }}
                    </p>
                    <h2 :id="title" class="mt-1 text-xl leading-tight font-semibold" aria-live="polite">
                        {{ heading }}
                    </h2>
                </div>
            </header>
            <div class="grid gap-5 p-5 sm:p-7">
                <div>
                    <div class="mb-2 flex items-baseline justify-between gap-2 tabular-nums">
                        <span class="text-sm text-zinc-600"
                            >{{ tr('Processed') }}
                            <strong class="text-zinc-900"
                                >{{ processed }} {{ tr('of') }} {{ batch.total }}</strong
                            ></span
                        >
                        <strong class="text-2xl font-semibold text-mare-800">{{ percentage }}%</strong>
                    </div>
                    <div
                        role="progressbar"
                        :aria-label="tr('Products processed')"
                        aria-valuemin="0"
                        :aria-valuemax="batch.total"
                        :aria-valuenow="processed"
                        class="h-2.5 overflow-hidden rounded-full bg-zinc-100"
                    >
                        <div
                            class="h-full rounded-full bg-mare-500 motion-safe:transition-[width] motion-safe:duration-200"
                            :style="{ width: percentage + '%' }"
                        ></div>
                    </div>
                </div>
                <div v-if="batch.current" class="flex items-center gap-4 rounded-xl border border-zinc-200 p-3">
                    <div class="grid size-16 shrink-0 place-items-center text-zinc-400">
                        <img
                            v-if="batch.current.thumbnail"
                            :key="batch.current.thumbnail"
                            :src="batch.current.thumbnail"
                            alt=""
                            class="size-16 object-contain"
                        />
                        <Icon v-else name="box" />
                    </div>
                    <div class="min-w-0">
                        <p class="text-xs font-medium text-mare-600">
                            {{ tr('In working ·') }} {{ processed + 1 }} {{ tr('of [2]') }} {{ batch.total }}
                        </p>
                        <p class="mt-1 line-clamp-2 text-sm font-semibold break-words">{{ batch.current.name }}</p>
                        <p class="text-xs break-all text-zinc-500">{{ batch.current.model }}</p>
                    </div>
                </div>
                <dl class="flex flex-wrap gap-x-6 gap-y-2 text-sm text-zinc-600">
                    <div class="flex items-center gap-1.5">
                        <dt>{{ batch.sync ? tr('Synchronized') : tr('Imported in draft') }}</dt>
                        <dd class="font-semibold text-mare-800">{{ batch.completed }}</dd>
                    </div>
                    <div v-if="batch.skipped" class="flex items-center gap-1.5">
                        <dt>{{ tr('Already present') }}</dt>
                        <dd class="font-semibold">{{ batch.skipped }}</dd>
                    </div>
                    <div v-if="batch.warnings.length" class="flex items-center gap-1.5 text-amber-800">
                        <dt>{{ tr('Alerts') }}</dt>
                        <dd class="font-semibold">{{ batch.warnings.length }}</dd>
                    </div>
                    <div class="flex items-center gap-1.5" :class="{ 'text-red-700': batch.failures.length }">
                        <dt>{{ tr('Errors') }}</dt>
                        <dd class="font-semibold">{{ batch.failures.length }}</dd>
                    </div>
                </dl>
                <ul
                    v-if="!batch.current && batch.failures.length"
                    class="max-h-48 divide-y divide-red-200 overflow-auto rounded-lg bg-red-50 px-3 text-sm break-words text-red-800"
                >
                    <li v-for="error in batch.failures" :key="error" class="py-3">{{ error }}</li>
                </ul>
                <section
                    v-if="!batch.current && batch.warnings.length"
                    class="rounded-lg bg-amber-50 p-3 text-sm text-amber-900"
                >
                    <p class="font-medium">
                        {{
                            tr(
                                'Check the samples in Catalogue → Colors or repeat synchronization when they are available in the central.',
                            )
                        }}
                    </p>
                    <ul class="mt-2 max-h-40 divide-y divide-amber-200 overflow-auto break-words">
                        <li v-for="warning in batch.warnings" :key="warning" class="py-2">{{ warning }}</li>
                    </ul>
                </section>
                <footer class="border-t border-zinc-100 pt-4">
                    <p v-if="batch.current" class="text-sm text-zinc-600">
                        {{ tr('Leave this page open until the end of the operation.') }}
                    </p>
                    <Button v-else class="w-full" @click="emit('close')">{{ tr('Back to the catalogue') }}</Button>
                </footer>
            </div>
        </dialog>
    </Teleport>
</template>
