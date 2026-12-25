<script setup lang="ts">
import { Link } from '@inertiajs/vue3';
import type { CategoryColumn } from './catalogMenu';
import Icon from '../Icon.vue';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';
defineProps<{
    branches: CategoryColumn[];
    href: (slug: string) => string;
    current: (href: string) => 'page' | undefined;
}>();
const tr = useInterfaceLanguage(messagesIT);
</script>
<template>
    <ul class="mt-1 grid">
        <li v-for="{ category, descendants } in branches" :key="category.slug">
            <details v-if="descendants.length" class="group/submenu">
                <summary
                    class="flex min-h-10 cursor-pointer list-none items-center justify-between gap-2 text-sm font-medium text-zinc-800 hover:text-brand-800 [&::-webkit-details-marker]:hidden"
                >
                    {{ category.name
                    }}<Icon name="chevron-down" size="sm" class="shrink-0 group-open/submenu:rotate-180" />
                </summary>
                <div class="mb-2 border-l border-zinc-200 pl-3">
                    <Link
                        :href="href(category.slug)"
                        :aria-current="current(href(category.slug))"
                        class="block py-1 text-sm font-semibold text-brand-800"
                        >{{ tr('See all products') }} →</Link
                    >
                    <MenuBranches :branches="descendants" :href="href" :current="current" />
                </div>
            </details>
            <Link
                v-else
                :href="href(category.slug)"
                :aria-current="current(href(category.slug))"
                class="block py-2 text-sm text-zinc-700 hover:text-brand-800 aria-[current=page]:font-semibold aria-[current=page]:text-brand-800"
                >{{ category.name }}</Link
            >
        </li>
    </ul>
</template>
