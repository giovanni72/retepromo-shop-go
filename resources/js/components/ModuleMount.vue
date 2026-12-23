<script setup lang="ts">
import { onMounted, ref, useTemplateRef, watch } from 'vue';
import { useInterfaceLanguage } from '../composables/interfaceLanguage';
import messages from '../../translations/ui/errors.json';

export type ModuleExtension = { digest: string; version: string };

const props = defineProps<{
    extension: ModuleExtension;
    surface: 'product' | 'admin';
    locale: string;
    theme: string;
    model?: string;
    variants?: number;
}>();
const emit = defineEmits<{ refresh: [] }>();
const host = useTemplateRef<HTMLElement>('host');
const failed = ref(false);
const t = useInterfaceLanguage(messages);

onMounted(() => {
    const shadow = host.value!.attachShadow({ mode: 'open' });
    watch(
        () => [
            props.extension.digest,
            props.extension.version,
            props.surface,
            props.locale,
            props.theme,
            props.model,
            props.variants,
        ],
        async (_, __, cleanup) => {
            let disposed = false;
            let unmount: (() => void) | undefined;
            cleanup(() => {
                disposed = true;
                unmount?.();
                shadow.replaceChildren();
            });
            failed.value = false;
            try {
                const { digest, version } = props.extension;
                if (!/^[a-f0-9]{64}$/.test(digest)) throw Error();
                const base =
                    (props.surface === 'admin' ? '/admin' : '') + '/module-assets/product-configurator/' + digest;
                const style = document.createElement('link');
                style.rel = 'stylesheet';
                style.href = base + '/pilot.css';
                const loaded = new Promise<void>((resolve, reject) => {
                    style.onload = () => resolve();
                    style.onerror = () => reject(Error());
                });
                shadow.append(style);
                const [module] = await Promise.all([import(/* @vite-ignore */ base + '/pilot.js'), loaded]);
                if (disposed) return;
                const root = document.createElement('div');
                shadow.append(root);
                const dispose = module.mount(root, {
                    surface: props.surface,
                    version,
                    locale: props.locale,
                    theme: props.theme,
                    model: props.model ?? '',
                    variants: props.variants ?? 0,
                    action: (name: string) => {
                        if (!disposed && name === 'refresh') emit('refresh');
                    },
                });
                if (typeof dispose !== 'function') throw Error();
                unmount = dispose;
            } catch {
                if (!disposed) {
                    shadow.replaceChildren();
                    failed.value = true;
                }
            }
        },
        { immediate: true },
    );
});
</script>

<template>
    <div ref="host"></div>
    <p v-if="failed" role="status" class="text-sm text-zinc-600">
        {{ t('Preview unavailable.') }}
    </p>
</template>
