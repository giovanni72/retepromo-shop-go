<script setup lang="ts">
import { useInterfaceLanguage } from '../composables/interfaceLanguage';
import { usePage } from '@inertiajs/vue3';
import { computed, onMounted, ref, toRaw, watch } from 'vue';

import Toast from './Toast.vue';
import { dismissToast, showToast, toast, toasts } from './toast';
const tr = useInterfaceLanguage({});

const page = usePage();

// Each layout mounts its own Toaster: remember which page payloads were already turned into toasts.
const seen = new WeakSet<object>();

function once(payload: object | undefined, show: () => void) {
    if (!payload || seen.has(toRaw(payload))) return;
    seen.add(toRaw(payload));
    show();
}

const mounted = ref(false);
const flashMessage = computed(() => {
    const flashed = page.flash?.toast;
    if (typeof flashed === 'string') return { variant: 'success' as const, message: flashed };
    if (flashed) return { variant: flashed.type ?? 'success', message: flashed.message };
});
const statusMessage = computed(() => (typeof page.props.status === 'string' ? page.props.status : ''));

onMounted(() => {
    mounted.value = true;
    watch(
        () => page.flash,
        (flash) =>
            once(flash, () => {
                const message = flashMessage.value;
                if (message?.message) showToast(message.variant, message.message);
            }),
        { immediate: true },
    );
    watch(
        () => page.props,
        (props) =>
            once(props, () => {
                if (statusMessage.value) toast.info(statusMessage.value);
            }),
        { immediate: true },
    );
});
</script>

<template>
    <section
        :aria-label="tr('Notifiche', 'Notifications')"
        aria-live="polite"
        :class="
            mounted
                ? 'pointer-events-none fixed inset-x-4 top-20 z-50 flex flex-col items-end gap-2 sm:right-6 sm:left-auto'
                : flashMessage?.message || statusMessage
                  ? 'flex flex-col items-start gap-2'
                  : 'hidden'
        "
    >
        <TransitionGroup
            v-if="mounted"
            enter-from-class="opacity-0 translate-x-4"
            enter-active-class="transition duration-200 ease-out"
            leave-to-class="opacity-0 translate-x-4"
            leave-active-class="transition duration-150 ease-in"
            move-class="transition duration-200"
        >
            <Toast v-for="item in toasts" :key="item.id" :toast="item" @dismiss="dismissToast(item.id)" />
        </TransitionGroup>
        <template v-else>
            <Toast v-if="flashMessage?.message" :toast="{ ...flashMessage, id: -1, duration: 0 }" static-message />
            <Toast
                v-if="statusMessage"
                :toast="{ variant: 'info', message: statusMessage, id: -2, duration: 0 }"
                static-message
            />
        </template>
    </section>
</template>
