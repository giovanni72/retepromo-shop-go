<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';

import { Head, Link } from '@inertiajs/vue3';
import { computed, onMounted, useTemplateRef } from 'vue';

import AuthForm from '../AuthForm.vue';
import Icon from '../Icon.vue';
import type { IconName } from '../icons';
import { useStoreLanguage } from '../../composables/storeLanguage';

const tr = useInterfaceLanguage(messagesIT);
type Section = 'overview' | 'orders' | 'addresses' | 'billing' | 'profile' | 'email' | 'password';
const props = defineProps<{ section: Section; title: string; description?: string; csrfToken: string }>();
const { path } = useStoreLanguage();

const links = computed<{ section: Section; href: string; icon: IconName; label: string }[]>(() => [
    { section: 'overview', href: '/account', icon: 'dashboard', label: tr('Overview') },
    { section: 'orders', href: '/account/orders', icon: 'box', label: tr('Orders') },
    { section: 'addresses', href: '/account/addresses', icon: 'home', label: tr('Addresses') },
    { section: 'billing', href: '/account/billing', icon: 'document', label: tr('Billing') },
    { section: 'profile', href: '/account/profile', icon: 'users', label: tr('Profile') },
    { section: 'email', href: '/account/email', icon: 'envelope', label: tr('Email', 'Email') },
    { section: 'password', href: '/account/password', icon: 'settings', label: 'Password' },
]);
const item =
    'flex min-h-10 items-center gap-2.5 rounded-lg px-3 text-sm font-medium whitespace-nowrap focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-brand-600';

// On small screens the menu scrolls sideways: keep the current page in view.
const menu = useTemplateRef<HTMLElement>('menu');
onMounted(() => {
    const current = menu.value?.querySelector<HTMLElement>('[aria-current]');
    if (menu.value && current) {
        menu.value.scrollLeft = current.offsetLeft - (menu.value.clientWidth - current.offsetWidth) / 2;
    }
});
</script>

<template>
    <Head :title="title" />
    <div class="grid items-start gap-6 lg:grid-cols-[14rem_minmax(0,1fr)] lg:gap-8">
        <!-- top-32 keeps the sticky menu clear of the store header and category bar. -->
        <nav
            ref="menu"
            class="surface-frame relative flex min-w-0 gap-1 overflow-x-auto p-2 lg:sticky lg:top-32 lg:flex-col"
            :aria-label="tr('My account')"
        >
            <Link
                v-for="link in links.filter(
                    (item) => !$page.props.assistance || !['email', 'password'].includes(item.section),
                )"
                :key="link.section"
                :href="path(link.href)"
                :aria-current="link.section === props.section ? 'page' : undefined"
                :class="[
                    item,
                    link.section === props.section
                        ? 'bg-brand-50 text-brand-800'
                        : 'text-zinc-700 hover:bg-zinc-50 hover:text-zinc-900',
                ]"
            >
                <Icon :name="link.icon" size="md" />
                {{ link.label }}
            </Link>
            <AuthForm
                :action="path('/logout')"
                :csrf-token="csrfToken"
                class="lg:mt-1 lg:border-t lg:border-zinc-100 lg:pt-2"
                v-slot="{ processing }"
            >
                <button
                    type="submit"
                    :disabled="processing"
                    class="w-full cursor-pointer text-zinc-700 hover:bg-zinc-50 hover:text-zinc-900 disabled:opacity-50"
                    :class="item"
                >
                    <Icon name="logout" size="md" />
                    {{ tr('Sign out') }}
                </button>
            </AuthForm>
        </nav>
        <div class="grid min-w-0 gap-6">
            <header class="flex flex-wrap items-end justify-between gap-4">
                <div class="grid min-w-0 gap-1.5">
                    <h1 class="text-3xl font-semibold tracking-tight wrap-anywhere text-zinc-900">{{ title }}</h1>
                    <p v-if="description" class="max-w-prose text-sm text-zinc-600">{{ description }}</p>
                </div>
                <slot name="actions" />
            </header>
            <slot />
        </div>
    </div>
</template>
