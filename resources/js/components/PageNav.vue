<script setup lang="ts">
import { Link, usePage } from '@inertiajs/vue3';
import { computed } from 'vue';

import { activeNavItem, type NavItem } from '../types/navigation';

const props = defineProps<{ label: string; items: NavItem[]; current?: string }>();

const page = usePage();
const active = computed(
    () => props.items.find((item) => item.href === props.current) ?? activeNavItem(props.items, page.url),
);
</script>

<template>
    <nav :aria-label="label" class="overflow-x-auto border-b border-zinc-200">
        <ul class="flex gap-5 text-sm font-medium whitespace-nowrap">
            <li v-for="item in items" :key="item.href">
                <Link
                    :href="item.href"
                    :aria-current="item === active ? 'page' : undefined"
                    class="inline-flex min-h-10 items-center border-b-2 border-transparent text-zinc-600 transition-colors hover:border-zinc-300 hover:text-zinc-900 aria-[current=page]:border-mare-600 aria-[current=page]:text-mare-800"
                >
                    {{ item.label }}
                </Link>
            </li>
        </ul>
    </nav>
</template>
