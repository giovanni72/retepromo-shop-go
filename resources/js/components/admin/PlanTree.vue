<script setup lang="ts">
import { shownDraft, type Plan, type PlanFilter } from '../../composables/subscriptionPlans';
import Icon from '../Icon.vue';

defineProps<{
    plans: Plan[];
    visible: Plan[];
    view: 'overview' | 'settings' | 'plan' | 'new';
    selected?: number;
    defaultPlan: number | null;
    disabled: boolean;
}>();
const emit = defineEmits<{ overview: []; settings: []; plan: [plan: Plan] }>();
const filter = defineModel<PlanFilter>('filter', { required: true });

function move(event: KeyboardEvent) {
    const step = { ArrowDown: 1, ArrowUp: -1 }[event.key];
    if (!step || !(event.target instanceof HTMLButtonElement)) return;
    const rows = [
        ...(event.currentTarget as HTMLElement).querySelectorAll<HTMLButtonElement>('[data-row]:not(:disabled)'),
    ];
    const next = rows[rows.indexOf(event.target) + step];
    if (!next) return;
    event.preventDefault();
    next.focus();
}
</script>

<template>
    <nav aria-label="Listino e piani" class="py-2" @keydown="move">
        <ul class="border-b border-zinc-300 pb-2">
            <li>
                <button
                    type="button"
                    data-row
                    class="tree-row px-3"
                    :disabled="disabled"
                    :aria-current="view === 'overview' ? 'page' : undefined"
                    @click="emit('overview')"
                >
                    <Icon name="dashboard" size="sm" class="shrink-0 text-zinc-500" />
                    Panoramica
                </button>
            </li>
            <li>
                <button
                    type="button"
                    data-row
                    class="tree-row px-3"
                    :disabled="disabled"
                    :aria-current="view === 'settings' ? 'page' : undefined"
                    @click="emit('settings')"
                >
                    <Icon name="settings" size="sm" class="shrink-0 text-zinc-500" />
                    Impostazioni
                </button>
            </li>
        </ul>

        <div class="flex items-center gap-1.5 px-3 pt-2 pb-1">
            <select v-model="filter" class="form-field h-8 min-w-0 grow px-2 text-xs" aria-label="Stato del piano">
                <option value="active">In gestione</option>
                <option value="draft">Con bozza</option>
                <option value="published">Pubblicati</option>
                <option value="archived">Archiviati</option>
            </select>
            <span role="status" class="text-xs whitespace-nowrap text-zinc-600 tabular-nums"
                >{{ visible.length }}/{{ plans.length }}<span class="sr-only"> piani</span></span
            >
        </div>

        <ul>
            <li v-for="plan in visible" :key="plan.id">
                <button
                    type="button"
                    data-row
                    class="tree-row px-3"
                    :disabled="disabled"
                    :aria-current="view === 'plan' && selected === plan.id ? 'page' : undefined"
                    :aria-label="'Apri ' + shownDraft(plan).terms.name + ' · ' + plan.code"
                    @click="emit('plan', plan)"
                >
                    <span class="min-w-0 grow truncate">
                        <span class="font-semibold">{{ shownDraft(plan).terms.name }}</span>
                        <span class="ml-2 font-mono text-[12.5px] text-zinc-600">{{ plan.code }}</span>
                    </span>
                    <span v-if="plan.id === defaultPlan" class="text-xs text-mare-800">Predefinito</span>
                    <span v-if="plan.draft && !plan.archived" class="text-xs text-amber-800">Bozza</span>
                </button>
            </li>
        </ul>
        <p v-if="!visible.length" class="px-3 py-2 text-zinc-600">
            {{
                plans.length
                    ? 'Nessun piano corrisponde ai filtri.'
                    : 'Il listino è vuoto. Scegli un modello o crea un nuovo piano.'
            }}
        </p>
    </nav>
</template>
