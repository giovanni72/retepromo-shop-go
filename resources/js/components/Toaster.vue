<script setup lang="ts">
import { usePage } from '@inertiajs/vue3';
import { toRaw, watch } from 'vue';

import Toast from './Toast.vue';
import { dismissToast, showToast, toast, toasts, type ToastVariant } from './toast';

const page = usePage();

// Each layout mounts its own Toaster: remember which page payloads were already turned into toasts.
const seen = new WeakSet<object>();

function once(payload: object | undefined, show: () => void) {
    if (!payload || seen.has(toRaw(payload))) return;
    seen.add(toRaw(payload));
    show();
}

function showFlash(flashed: unknown) {
    if (typeof flashed === 'string' && flashed) {
        toast.success(flashed);
    } else if (flashed && typeof flashed === 'object' && 'message' in flashed && typeof flashed.message === 'string') {
        const { type } = flashed as { type?: ToastVariant };
        showToast(type ?? 'success', flashed.message);
    }
}

watch(
    () => page.flash,
    (flash) => once(flash, () => showFlash(flash?.toast)),
    { immediate: true },
);
watch(
    () => page.props,
    (props) => once(props, () => typeof props.status === 'string' && props.status && toast.info(props.status)),
    { immediate: true },
);
</script>

<template>
    <section
        aria-label="Notifiche"
        aria-live="polite"
        class="pointer-events-none fixed inset-x-4 top-20 z-50 flex flex-col items-end gap-2 sm:right-6 sm:left-auto"
    >
        <TransitionGroup
            enter-from-class="opacity-0 translate-x-4"
            enter-active-class="transition duration-200 ease-out"
            leave-to-class="opacity-0 translate-x-4"
            leave-active-class="transition duration-150 ease-in"
            move-class="transition duration-200"
        >
            <Toast v-for="item in toasts" :key="item.id" :toast="item" @dismiss="dismissToast(item.id)" />
        </TransitionGroup>
    </section>
</template>
