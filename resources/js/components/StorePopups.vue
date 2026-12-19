<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import { usePage } from '@inertiajs/vue3';
import { useStoreLanguage } from '../composables/storeLanguage';
import { jsonRequest } from '../types/requests';
import type { Popup } from '../types/popups';
import PopupMessage from './PopupMessage.vue';
const page = usePage();
const { locale } = useStoreLanguage();
const now = ref(0);
const expired = (p: Popup, time: number) => !!p.expires_at && p.expires_at * 1000 <= time;
const fixed = computed(() => page.props.popups?.find((p) => p.kind === 'fixed' && !expired(p, now.value)));
const visible = ref<Popup[]>([]);
const modal = ref<HTMLDialogElement>();
const key = (p: Popup) => 'store-popup:' + p.id + ':' + p.revision;
const image = (p: Popup) => (p.media_id ? '/catalog-media/' + p.media_id + '/original' : undefined);
const week = 7 * 24 * 60 * 60 * 1000;
const seen = new Set<string>();
function recent(p: Popup) {
    if (page.props.customer) return seen.has('customer:' + key(p));
    if (seen.has(key(p))) return true;
    try {
        const age = Date.now() - Number(localStorage.getItem(key(p)));
        return age >= 0 && age < week;
    } catch {
        return false;
    }
}
function close(p: Popup) {
    visible.value = visible.value.filter((v) => v.id !== p.id);
}
function show(p: Popup) {
    if (recent(p) || expired(p, Date.now())) return;
    visible.value.push(p);
    if (page.props.customer) {
        seen.add('customer:' + key(p));
        void jsonRequest('/popup-views', 'post', {
            id: p.id,
            revision: p.revision,
            path: window.location.pathname,
        }).catch(() => undefined);
    } else {
        try {
            localStorage.setItem(key(p), String(Date.now()));
        } catch {
            seen.add(key(p));
        }
    }
}
watch(modal, (dialog) => dialog?.showModal(), { flush: 'post' });
function sync(event: StorageEvent) {
    for (const p of visible.value) if (event.key === key(p) && recent(p)) close(p);
}
let timers: number[] = [];
function clear() {
    timers.forEach((id) => window.clearTimeout(id));
    timers = [];
    visible.value = [];
}
function expire(p: Popup) {
    if (!p.expires_at) return;
    const remaining = p.expires_at * 1000 - Date.now();
    if (remaining > 0) {
        timers.push(window.setTimeout(() => expire(p), Math.min(remaining, 2147483647)));
        return;
    }
    now.value = Date.now();
    close(p);
}
function schedule() {
    clear();
    now.value = Date.now();
    const kinds = new Set<string>();
    for (const p of page.props.popups ?? []) {
        if (expired(p, now.value + p.delay * 1000)) continue;
        if (p.kind === 'fixed') {
            expire(p);
            continue;
        }
        if (kinds.has(p.kind) || recent(p)) continue;
        expire(p);
        kinds.add(p.kind);
        timers.push(window.setTimeout(() => show(p), p.delay * 1000));
    }
}
onMounted(() => {
    schedule();
    window.addEventListener('storage', sync);
});
watch(
    () => page.props.customer,
    () => seen.clear(),
);
watch([() => page.url, () => page.props.customer], schedule);
onUnmounted(() => {
    clear();
    window.removeEventListener('storage', sync);
});
</script>
<template>
    <PopupMessage v-if="fixed" :item="fixed" :image="image(fixed)" :english="locale === 'en'" />
    <template v-for="p in visible" :key="key(p)">
        <dialog
            v-if="p.kind === 'modal'"
            :ref="(el) => (modal = el as HTMLDialogElement)"
            class="m-auto w-[min(92vw,34rem)] rounded-2xl bg-transparent shadow-xl backdrop:bg-zinc-950/60"
            :aria-label="p.title || (locale === 'en' ? 'Notice' : 'Avviso')"
            @cancel.prevent="close(p)"
        >
            <PopupMessage :item="p" :image="image(p)" :english="locale === 'en'" @close="close(p)" />
        </dialog>
        <div
            v-else
            role="status"
            :class="
                p.kind === 'slide'
                    ? 'fixed right-4 bottom-4 z-40 w-[min(24rem,calc(100vw-2rem))] rounded-2xl shadow-xl motion-safe:animate-[popup-in_.25s_ease-out]'
                    : 'shadow-sm'
            "
        >
            <PopupMessage :item="p" :image="image(p)" :english="locale === 'en'" @close="close(p)" />
        </div>
    </template>
</template>
<style>
@keyframes popup-in {
    from {
        transform: translateY(2rem);
        opacity: 0;
    }
}
</style>
