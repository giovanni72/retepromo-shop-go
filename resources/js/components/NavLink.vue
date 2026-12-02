<script setup lang="ts">
import { Link, usePage } from '@inertiajs/vue3';
import { computed } from 'vue';

import type { NavItem } from '../types/navigation';
import Icon from './Icon.vue';

const props = withDefaults(defineProps<{ item: NavItem; variant?: 'top' | 'side' }>(), { variant: 'top' });

const page = usePage();

const active = computed(() => {
    const path = page.url.split('?')[0];
    const { href, exact } = props.item;
    return exact || href === '/' ? path === href : path === href || path.startsWith(`${href}/`);
});
</script>

<template>
    <Link
        :href="item.href"
        :aria-current="active ? 'page' : undefined"
        :class="[
            'flex items-center gap-3 rounded-lg text-sm font-medium transition-colors',
            variant === 'top' ? 'px-3 py-2' : 'px-3 py-2.5',
            active
                ? variant === 'top'
                    ? 'text-zinc-900'
                    : 'bg-white/10 text-white'
                : variant === 'top'
                  ? 'text-zinc-500 hover:text-zinc-900'
                  : 'text-zinc-400 hover:bg-white/5 hover:text-white',
        ]"
    >
        <Icon v-if="item.icon" :name="item.icon" />
        {{ item.label }}
    </Link>
</template>
