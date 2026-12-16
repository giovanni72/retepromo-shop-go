<script setup lang="ts">
import { computed, ref, useId, useTemplateRef, watch } from 'vue';
import { useAdminLanguage } from '../../composables/adminLanguage';
import { folderRows } from '../../composables/mediaFolders';
import type { MediaFolder } from '../../types/media';
import Icon from '../Icon.vue';

const props = defineProps<{
    folders: MediaFolder[];
    crumbs: MediaFolder[];
    label: (folder: MediaFolder) => string;
    active: number | null;
    allLabel: string;
    busy: boolean;
}>();
const emit = defineEmits<{ select: [id: number | null] }>();
const { t } = useAdminLanguage();
const panel = useId();
const mobileOpen = ref(false);
const search = ref('');
const expanded = ref(new Set<number>());
const list = useTemplateRef<HTMLElement>('list');
const rows = computed(() => folderRows(props.folders, expanded.value, search.value, props.label));

watch(
    () => props.crumbs.map((f) => f.id).join('/'),
    () => {
        for (const folder of props.crumbs) expanded.value.add(folder.id);
    },
    { immediate: true },
);

watch(
    [() => props.active, search, mobileOpen, list],
    () => {
        const container = list.value;
        if (!container) return;
        if (search.value || props.active === null) {
            container.scrollTop = 0;
            return;
        }
        const current = container.querySelector('[aria-current]');
        if (!current) return;
        const bounds = container.getBoundingClientRect();
        const item = current.getBoundingClientRect();
        if (item.top < bounds.top || item.bottom > bounds.bottom) container.scrollTop += item.top - bounds.top - 40;
    },
    { flush: 'post' },
);

function toggle(id: number) {
    if (expanded.value.has(id)) expanded.value.delete(id);
    else expanded.value.add(id);
}

function select(id: number | null) {
    search.value = '';
    mobileOpen.value = false;
    if (id !== null) expanded.value.add(id);
    emit('select', id);
}
</script>

<template>
    <nav
        :aria-label="t('Cartelle', 'Folders')"
        class="min-w-0 rounded-xl border border-sabbia-700/30 bg-white p-2 text-sm text-zinc-800 md:sticky md:top-20"
    >
        <h3 class="hidden px-2 py-2 font-semibold md:block">{{ t('Cartelle', 'Folders') }}</h3>
        <button
            type="button"
            class="flex w-full items-center gap-2 p-2 font-semibold md:hidden"
            :aria-expanded="mobileOpen"
            :aria-controls="panel"
            @click="mobileOpen = !mobileOpen"
        >
            <Icon name="folder" size="md" />{{ t('Cartelle', 'Folders')
            }}<Icon name="chevron-down" size="sm" class="ml-auto" :class="{ 'rotate-180': mobileOpen }" />
        </button>
        <div :id="panel" :class="{ 'hidden md:block': !mobileOpen }">
            <label
                class="mb-2 flex items-center gap-2 rounded-lg border border-zinc-300 px-2 focus-within:ring-2 focus-within:ring-mare-600"
            >
                <Icon name="search" size="md" class="text-zinc-500" />
                <input
                    v-model="search"
                    type="search"
                    class="min-w-0 flex-1 py-2 outline-none"
                    :aria-label="t('Cerca cartella', 'Search folders')"
                    :placeholder="t('Cerca cartella', 'Search folders')"
                    @keydown.enter.prevent
                />
            </label>
            <button
                type="button"
                :disabled="busy"
                :aria-current="active === null ? 'page' : undefined"
                class="flex w-full items-center gap-2 rounded-md p-2 font-medium hover:bg-sabbia-200/50 aria-[current=page]:hover:bg-mare-600 aria-[current=page]:bg-mare-600 aria-[current=page]:text-white"
                @click="select(null)"
            >
                <Icon name="folder-open" size="md" />{{ allLabel }}
            </button>
            <div ref="list" class="mt-1 max-h-[40dvh] overflow-y-auto overscroll-contain md:max-h-[55dvh]">
                <div
                    v-for="row in rows"
                    :key="row.id"
                    class="flex items-start rounded-md hover:bg-sabbia-200/50"
                    :class="{ 'bg-mare-600 text-white hover:text-zinc-800': active === row.id }"
                    :style="{ paddingLeft: Math.min(row.depth, 6) * 12 + 'px' }"
                >
                    <button
                        v-if="row.branch && !search.trim()"
                        type="button"
                        class="grid h-9 w-7 shrink-0 place-items-center rounded focus-visible:outline-offset-[-2px]"
                        :aria-expanded="row.open"
                        :aria-label="
                            row.open ? t('Comprimi ', 'Collapse ') + row.name : t('Espandi ', 'Expand ') + row.name
                        "
                        @click="toggle(row.id)"
                    >
                        <Icon name="chevron-down" size="sm" :class="{ '-rotate-90': !row.open }" />
                    </button>
                    <span v-else class="w-7 shrink-0"></span>
                    <button
                        type="button"
                        :aria-current="active === row.id ? 'page' : undefined"
                        :disabled="busy"
                        class="flex min-w-0 flex-1 items-start gap-2 rounded py-2 pr-1 text-left wrap-anywhere focus-visible:outline-offset-[-2px] aria-[current=page]:font-semibold"
                        @click="select(row.id)"
                    >
                        <Icon
                            :name="row.open || active === row.id ? 'folder-open' : 'folder'"
                            size="md"
                            class="mt-0.5"
                            :class="{ 'text-sabbia-800': active !== row.id }"
                        />
                        {{ row.name }}
                    </button>
                </div>
                <p v-if="search && !rows.length" class="p-2 text-zinc-600" role="status">
                    {{ t('Nessuna cartella trovata.', 'No folders found.') }}
                </p>
            </div>
        </div>
    </nav>
</template>
