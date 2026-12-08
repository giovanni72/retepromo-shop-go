<script setup lang="ts">
import { Link, usePage } from '@inertiajs/vue3';
import { computed } from 'vue';

import { isNavItemActive, type NavItem } from '../types/navigation';
import Icon from './Icon.vue';

const props = withDefaults(defineProps<{ item: NavItem; variant?: 'top' | 'side' }>(), { variant: 'top' });

const page = usePage();

const active = computed(() => isNavItemActive(props.item, page.url));
</script>

<template>
    <Link
        :href="item.href"
        :aria-current="active ? 'page' : undefined"
        :class="
            variant === 'side'
                ? 'admin-menu-row'
                : [
                      'flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors',
                      active ? 'text-zinc-900' : 'text-zinc-500 hover:text-zinc-900',
                  ]
        "
    >
        <Icon v-if="item.icon" :name="item.icon" :size="variant === 'side' ? 'md' : 'lg'" />
        {{ item.label }}
    </Link>
</template>
