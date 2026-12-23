<script setup lang="ts">
import * as vue from 'vue';
import * as inertia from '@inertiajs/vue3';
import { onMounted, provide, ref, shallowRef, useTemplateRef, watch, type Component } from 'vue';
import { translator } from '../composables/translator';
import messages from '../../translations/ui/errors.json';
import type { ModuleExtension } from './ModuleMount.vue';
const props = defineProps<{
    extension: ModuleExtension;
    view: string;
    nativeHtml?: string;
    admin?: boolean;
    data?: object;
}>();
const host = useTemplateRef<HTMLElement>('host');
const target = shallowRef<HTMLElement>();
const viewComponent = shallowRef<Component>();
const expired = ref(false);
const failed = ref(false);
const missing = ref(false);
const slots = vue.useSlots();
const page = inertia.usePage();
const { text: t } = translator(
    () => (props.admin ? page.props.adminLocale : page.props.storeLocale) ?? 'it',
    messages,
    () => page.props.phrases?.[props.admin ? 'admin' : 'shop'],
    () => page.props.languageFallback,
);
const initial = props.extension.digest;
const base = (props.admin ? '/admin' : '') + '/module-assets/product-configurator/' + initial;
const invalidate = () => {
    expired.value = true;
};
watch(() => props.extension.digest, invalidate);
let checking = false;
vue.onBeforeUnmount(invalidate);
const version = {
    headers: { 'X-Configurator-Version': initial },
    expired: invalidate,
    async check() {
        if (expired.value || checking) return false;
        checking = true;
        try {
            const response = await fetch(base + '/current', { cache: 'no-store', redirect: 'error' });
            if (response.ok && (await response.text()) === initial && !expired.value) return true;
        } catch {
            /* Require a fresh page if the version cannot be confirmed. */
        } finally {
            checking = false;
        }
        invalidate();
        return false;
    },
};
provide('shop.module.version', version);
defineExpose({ check: version.check });
function reload() {
    window.location.reload();
}
onMounted(async () => {
    try {
        if (!/^[a-f0-9]{64}$/.test(initial)) throw Error();
        Object.assign(globalThis, { __shopRuntime: { vue, '@inertiajs/vue3': inertia } });
        const shadow = host.value!.attachShadow({ mode: 'open' });
        const style = document.createElement('link');
        style.rel = 'stylesheet';
        style.href = base + '/pilot.css';
        const ready = new Promise<void>((resolve, reject) => {
            style.onload = () => resolve();
            style.onerror = () => reject(Error());
        });
        shadow.append(style);
        const [bundle] = await Promise.all([import(/* @vite-ignore */ base + '/pilot.js'), ready]);
        if (!host.value) return;
        if (bundle.version !== props.extension.version) throw Error();
        if (!bundle[props.view]) {
            if (!slots.fallback) throw Error();
            missing.value = true;
            return;
        }
        const root = document.createElement('div');
        shadow.append(root);
        target.value = root;
        viewComponent.value = bundle[props.view];
    } catch {
        failed.value = true;
    }
});
</script>
<template>
    <div class="min-w-0">
        <div v-if="expired || failed" role="alert" class="rounded-md border p-3 text-sm">
            {{ t('Reload the page to use the current module.') }}
            <button type="button" class="underline" @click="reload">{{ t('Reload') }}</button>
        </div>
        <slot v-else-if="missing" name="fallback" />
        <noscript v-if="nativeHtml" v-html="nativeHtml"></noscript>
        <div ref="host" :hidden="expired || failed"></div>
        <Teleport v-if="target && viewComponent && !expired" :to="target"
            ><component :is="viewComponent" v-bind="data"
        /></Teleport>
    </div>
</template>
