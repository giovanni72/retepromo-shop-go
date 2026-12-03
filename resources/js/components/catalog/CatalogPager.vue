<script setup lang="ts">
import { Link } from '@inertiajs/vue3';

import type { PageInfo } from '../../types/catalog';

defineProps<{ page: PageInfo; label: string }>();
</script>

<template>
    <nav
        v-if="page.total > 0"
        class="flex flex-wrap items-center justify-between gap-3 text-sm text-zinc-700"
        :aria-label="label"
    >
        <p>{{ page.from ?? 0 }}–{{ page.to ?? 0 }} di {{ page.total }}</p>
        <div v-if="page.last_page > 1" class="flex items-center gap-3">
            <Link
                v-if="page.prev_page_url"
                :href="page.prev_page_url"
                preserve-scroll
                class="font-semibold text-brand-800 hover:underline"
                >Precedente</Link
            >
            <span>Pagina {{ page.current_page }} di {{ page.last_page }}</span>
            <Link
                v-if="page.next_page_url"
                :href="page.next_page_url"
                preserve-scroll
                class="font-semibold text-brand-800 hover:underline"
                >Successiva</Link
            >
        </div>
    </nav>
</template>
