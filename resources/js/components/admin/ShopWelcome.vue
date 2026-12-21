<script setup lang="ts">
import { usePage } from '@inertiajs/vue3';
import { setupSteps, type SetupProgress } from '../../composables/firstSteps';
import { onMounted, useTemplateRef } from 'vue';
import { useAdminLanguage } from '../../composables/adminLanguage';
import { jsonRequest } from '../../types/requests';
import Button from '../Button.vue';
import ButtonLink from '../ButtonLink.vue';
import Icon from '../Icon.vue';
import logo from '../../../images/retepromo-saas.svg';

const page = usePage<{ setupProgress?: SetupProgress }>();
const { t, locale } = useAdminLanguage();
const dialog = useTemplateRef<HTMLDialogElement>('welcome');
const state = page.props.firstSteps!;
const assisted = state.assisted;
const next =
    assisted && page.props.setupProgress
        ? setupSteps(page.props.setupProgress, state, page.props.centralCatalogEnabled).find((step) => !step.done)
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
                <img :src="logo" alt="RetePromo SaaS" class="w-36" />
                <Button
                    size="sm"
                    variant="text"
                    icon="close"
                    :aria-label="t('Chiudi', 'Close')"
                    @click="dialog?.close()"
                />
            </div>
            <div class="grid gap-2">
                <h2 id="shop-welcome-title" class="text-2xl font-semibold tracking-tight break-words">
                    {{
                        assisted
                            ? t('Il tuo negozio è pronto!', 'Your store is ready!')
                            : t('Benvenuto nel tuo nuovo negozio!', 'Welcome to your new store!')
                    }}
                </h2>
                <p class="text-sm leading-6 break-words text-zinc-600">
                    <strong class="text-zinc-900">{{ page.props.name }}</strong>
                    {{
                        assisted
                            ? t(
                                  'conserva i progressi della configurazione. In Primi passi trovi le attività completate e quelle ancora da fare.',
                                  'has saved your setup progress. First steps shows what’s done and what’s left.',
                              )
                            : t(
                                  'è pronto per essere personalizzato. Inizia dai dati della tua attività e dai recapiti che vedranno i clienti.',
                                  'is ready to personalize. Start with your business details and the contact information customers will see.',
                              )
                    }}
                </p>
            </div>
            <ul class="grid gap-3 rounded-xl bg-mare-500/5 p-4 text-sm">
                <li class="flex items-center gap-3">
                    <Icon name="settings" class="text-mare-800" />{{
                        t('Dati aziendali e contatti', 'Business and contact details')
                    }}
                </li>
                <li class="flex items-center gap-3">
                    <Icon name="image" class="text-mare-800" />{{
                        t('Logo e aspetto della vetrina', 'Logo and storefront appearance')
                    }}
                </li>
                <li class="flex items-center gap-3">
                    <Icon name="cart" class="text-mare-800" />{{
                        t('Fiscalità, spedizioni e pagamenti', 'Taxes, shipping and payments')
                    }}
                </li>
            </ul>
            <p class="text-sm text-zinc-600">
                {{
                    t(
                        'Puoi riprendere in qualsiasi momento da Primi passi nella dashboard.',
                        'Continue anytime from First steps on the dashboard.',
                    )
                }}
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
                        assisted
                            ? next
                                ? t('Continua la configurazione', 'Continue setup')
                                : t('Rivedi Primi passi', 'Review first steps')
                            : t('Inizia la configurazione', 'Start setup')
                    }}</ButtonLink
                >
                <Button variant="secondary" @click="dialog?.close()">{{
                    t('Esplora il pannello', 'Explore the panel')
                }}</Button>
            </div>
        </div>
    </dialog>
</template>
