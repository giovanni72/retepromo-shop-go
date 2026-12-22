<script setup lang="ts">
import { useGuideLanguage } from '../../composables/guideLanguage';
const guideText = useGuideLanguage();
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { usePage } from '@inertiajs/vue3';
import { setupSteps, type SetupProgress } from '../../composables/firstSteps';
import { onMounted, useTemplateRef } from 'vue';
import { useAdminLanguage } from '../../composables/adminLanguage';
import { jsonRequest } from '../../types/requests';
import Button from '../Button.vue';
import ButtonLink from '../ButtonLink.vue';
import Icon from '../Icon.vue';
import logo from '../../../images/retepromo-saas.svg';

const tr = useInterfaceLanguage(messagesIT);
const page = usePage<{ setupProgress?: SetupProgress }>();
const { locale } = useAdminLanguage();
const dialog = useTemplateRef<HTMLDialogElement>('welcome');
const state = page.props.firstSteps!;
const assisted = state.assisted;
const next =
    assisted && page.props.setupProgress
        ? setupSteps(page.props.setupProgress, state, page.props.centralCatalogEnabled, guideText).find(
              (step) => !step.done,
          )
        : undefined;

onMounted(async () => {
    if (page.props.firstSteps?.welcomed) return;
    try {
        const result = await jsonRequest<{ changed: boolean }>('/admin/first-steps', 'post', { action: 'welcome' });
        if (result.changed) dialog.value?.showModal();
    } catch {
        // A failed claim leaves the dashboard usable and can be retried on the next visit.
    }
});
</script>

<template>
    <dialog
        ref="welcome"
        :lang="locale"
        aria-labelledby="shop-welcome-title"
        class="m-auto max-h-[92dvh] w-[min(34rem,94vw)] max-w-none overflow-auto rounded-2xl bg-white text-zinc-900 shadow-xl backdrop:bg-zinc-950/50"
    >
        <div class="grid gap-6 p-6 sm:p-8">
            <div class="flex items-center justify-between gap-4">
                <img :src="logo" :alt="tr('RetePromo SaaS')" class="w-36" />
                <Button size="sm" variant="text" icon="close" :aria-label="tr('Close')" @click="dialog?.close()" />
            </div>
            <div class="grid gap-2">
                <h2 id="shop-welcome-title" class="text-2xl font-semibold tracking-tight break-words">
                    {{ assisted ? tr('Your store is ready!') : tr('Welcome to your new store!') }}
                </h2>
                <p class="text-sm leading-6 break-words text-zinc-600">
                    <strong class="text-zinc-900">{{ page.props.name }}</strong>
                    {{
                        assisted
                            ? tr('has saved your setup progress. First steps shows what’s done and what’s left.')
                            : tr(
                                  'is ready to personalize. Start with your business details and the contact information customers will see.',
                              )
                    }}
                </p>
            </div>
            <ul class="grid gap-3 rounded-xl bg-mare-500/5 p-4 text-sm">
                <li class="flex items-center gap-3">
                    <Icon name="settings" class="text-mare-800" />{{ tr('Business and contact details') }}
                </li>
                <li class="flex items-center gap-3">
                    <Icon name="image" class="text-mare-800" />{{ tr('Logo and storefront appearance') }}
                </li>
                <li class="flex items-center gap-3">
                    <Icon name="cart" class="text-mare-800" />{{ tr('Taxes, shipping and payments') }}
                </li>
            </ul>
            <p class="text-sm text-zinc-600">
                {{ tr('Continue anytime from First steps on the dashboard.') }}
            </p>
            <div class="flex flex-col gap-2 sm:flex-row">
                <ButtonLink
                    :href="
                        assisted
                            ? (next?.href ?? '/admin?first_steps=1')
                            : '/admin/settings?section=general&guide=identity'
                    "
                    icon="settings"
                    @click="dialog?.close()"
                    >{{
                        assisted ? (next ? tr('Continue setup') : tr('Review first steps')) : tr('Start setup')
                    }}</ButtonLink
                >
                <Button variant="secondary" @click="dialog?.close()">{{ tr('Explore the panel') }}</Button>
            </div>
        </div>
    </dialog>
</template>
