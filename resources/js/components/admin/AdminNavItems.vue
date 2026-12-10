<script setup lang="ts">
import { usePage } from '@inertiajs/vue3';

import { isNavItemActive, type NavGroup, type NavItem } from '../../types/navigation';
import Icon from '../Icon.vue';
import NavLink from '../NavLink.vue';

defineProps<{ items: (NavItem | NavGroup)[] }>();
const page = usePage();
</script>

<template>
    <template v-for="item in items" :key="'children' in item ? item.label : item.href">
        <details
            v-if="'children' in item"
            class="admin-menu-group"
            :open="item.children.some((child) => isNavItemActive(child, page.url))"
        >
            <summary class="admin-menu-row">
                <Icon :name="item.icon" size="md" />
                {{ item.label }}
            </summary>
            <div class="admin-submenu">
                <!-- Icons mark only the top-level entries; submenu entries are plain labels. -->
                <NavLink
                    v-for="child in item.children"
                    :key="child.href"
                    :item="{ ...child, icon: undefined }"
                    variant="side"
                />
            </div>
        </details>
        <NavLink v-else :item="item" variant="side" />
    </template>
</template>
