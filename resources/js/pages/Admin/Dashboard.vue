<script setup lang="ts">
import { Head, Link, setLayoutProps, usePage } from '@inertiajs/vue3';

import Card from '../../components/Card.vue';
import Icon from '../../components/Icon.vue';
import type { NavItem } from '../../types/navigation';

setLayoutProps({ title: 'Dashboard' });

const page = usePage();
const storefront: NavItem[] = [
    { label: 'Sito pubblico', href: '/', icon: 'home' },
    { label: 'Promozioni', href: '/promotions', icon: 'tag' },
];
</script>

<template>
    <Head title="Dashboard" />

    <section class="rounded-xl border border-zinc-200 bg-white px-5 py-7 shadow-xs sm:px-7">
        <p class="text-sm font-semibold text-brand-800">Area amministrativa</p>
        <h2 class="mt-2 text-3xl font-semibold tracking-tight text-zinc-900">
            {{ page.props.admin ? `Ciao, ${page.props.admin.name}` : 'Panoramica del negozio' }}
        </h2>
    </section>

    <div class="grid gap-5 lg:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
        <Card title="Ultimi ordini">
            <div class="flex items-start gap-4 py-3">
                <span class="grid size-10 shrink-0 place-items-center rounded-lg bg-zinc-100 text-zinc-600">
                    <Icon name="cart" />
                </span>
                <div class="flex flex-col gap-1">
                    <p class="text-sm font-medium text-zinc-900">La gestione ordini è in preparazione</p>
                    <p class="text-sm text-zinc-600">Qui vedrai gli ultimi ordini quando il modulo sarà disponibile.</p>
                </div>
            </div>
        </Card>

        <Card title="Vetrina">
            <div class="divide-y divide-zinc-100">
                <Link
                    v-for="item in storefront"
                    :key="item.href"
                    :href="item.href"
                    class="flex min-h-11 items-center gap-3 px-1 text-sm font-medium text-zinc-700 transition-colors hover:text-brand-800"
                >
                    <Icon v-if="item.icon" :name="item.icon" />
                    <span class="grow">{{ item.label }}</span>
                    <Icon name="external" size="md" />
                </Link>
            </div>
        </Card>
    </div>
</template>
