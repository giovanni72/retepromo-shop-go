<script setup lang="ts">
import Alert from '../../../components/Alert.vue';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head, useForm } from '@inertiajs/vue3';
import PageHeader from '../../../components/PageHeader.vue';
import { computed, nextTick, ref } from 'vue';
import FormSelect from '../../../components/FormSelect.vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import EditorLayout from '../../../components/EditorLayout.vue';
import FormActionBar from '../../../components/FormActionBar.vue';
import Icon from '../../../components/Icon.vue';
import type { IconName } from '../../../components/icons';
import Card from '../../../components/Card.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';

type Role = {
    id: number;
    name: string;
    permissions: string[];
    assigned: number;
    revision: number;
    editable: boolean;
    protected: boolean;
};
type Area = { label: string; read: string; write?: string };
type Level = 'none' | 'read' | 'write';
const props = defineProps<{
    roles: Role[];
    templates: { name: string; permissions: string[] }[];
    areas: Area[];
    actions: { key: string; label: string; requires: string }[];
    grantable: string[];
}>();
const can = useAdminPermissions();
const current = ref<number>();
const editing = ref(false);
const form = useForm({ name: '', permissions: [] as string[], revision: 0 });
const removal = useForm({ revision: 0 });
const path = '/admin/settings/roles';

const themes: { label: string; icon: IconName; chip: string; areas: string[] }[] = [
    {
        label: 'Catalogo',
        icon: 'tag',
        chip: 'bg-mare-600',
        areas: ['products', 'categories', 'brands', 'media'],
    },
    {
        label: 'Vendite',
        icon: 'shopping-cart',
        chip: 'bg-cielo-700',
        areas: ['orders', 'statuses', 'promotions', 'payment_methods', 'shipping', 'taxes'],
    },
    { label: 'Clienti', icon: 'users', chip: 'bg-sabbia-700', areas: ['customers', 'groups', 'registration'] },
    { label: 'Contenuti ed email', icon: 'document', chip: 'bg-corallo-600', areas: ['pages', 'email'] },
];
const scope = (permission: string) => permission.split('.')[0];
// Areas missing from the themes above still show up, in the last group.
const groups = computed(() => {
    const placed = new Set(themes.flatMap((theme) => theme.areas));
    return [
        ...themes.map((theme) => ({
            ...theme,
            areas: theme.areas.flatMap((key) => props.areas.filter((area) => scope(area.read) === key)),
        })),
        {
            label: 'Sistema',
            icon: 'settings' as IconName,
            chip: 'bg-zinc-700',
            areas: props.areas.filter((area) => !placed.has(scope(area.read))),
        },
    ].filter((group) => group.areas.length);
});
function actionsOf(area: Area) {
    const reached = new Set([area.read, area.write]);
    const found: { key: string; label: string }[] = [];
    function visit(requires?: string) {
        for (const action of props.actions) {
            if (action.requires !== requires || reached.has(action.key)) continue;
            reached.add(action.key);
            found.push(action);
            visit(action.key);
        }
    }
    visit(area.read);
    visit(area.write);
    return found;
}
const total = computed(
    () => props.areas.length + props.areas.filter((area) => area.write).length + props.actions.length,
);
const count = (role: Role) => (role.protected ? total.value : new Set(role.permissions).size);
const plural = (value: number, one: string, many: string) => `${value} ${value === 1 ? one : many}`;
function level(permissions: string[], area: Area): Level {
    if (area.write && permissions.includes(area.write)) return 'write';
    return permissions.includes(area.read) ? 'read' : 'none';
}
const active = (permissions: string[], areas: Area[]) =>
    areas.filter((area) => level(permissions, area) !== 'none').length;
const levels = [
    { value: 'none' as const, label: 'Nessuno', style: 'has-checked:bg-white has-checked:text-zinc-900' },
    { value: 'read' as const, label: 'Lettura', style: 'has-checked:bg-cielo-700 has-checked:text-white' },
    { value: 'write' as const, label: 'Modifica', style: 'has-checked:bg-mare-600 has-checked:text-white' },
];
const tiles = computed(() => [
    {
        icon: 'list' as const,
        label: 'Ruoli',
        value: props.roles.length,
        surface: 'border-mare-600/20 from-mare-500/20 to-mare-500/5',
        chip: 'bg-mare-600',
    },
    {
        icon: 'users' as const,
        label: 'Account assegnati',
        value: props.roles.reduce((sum, role) => sum + role.assigned, 0),
        surface: 'border-cielo-700/20 from-cielo-200 to-cielo-200/25',
        chip: 'bg-cielo-700',
    },
    {
        icon: 'info' as const,
        label: 'Ruoli senza account',
        value: props.roles.filter((role) => !role.assigned).length,
        surface: 'border-sabbia-700/25 from-sabbia-200 to-sabbia-200/25',
        chip: 'bg-sabbia-700',
    },
]);

const templateName = ref('');
const failure = computed(() => form.errors.name || form.errors.permissions || form.errors.revision);
const selectedRole = computed(() => props.roles.find((role) => role.id === current.value));
const changed = computed(() => {
    const previous = new Set(selectedRole.value?.permissions);
    return previous.size !== form.permissions.length || form.permissions.some((key) => !previous.has(key));
});
function applyTemplate(name: string) {
    const previous = templateName.value;
    templateName.value = name;
    const template = props.templates.find((item) => item.name === name);
    if (!form.name || form.name === previous) {
        const taken = props.roles.some((role) => role.name.toLowerCase() === name.toLowerCase());
        form.name = taken ? '' : name;
    }
    form.permissions = [...(template?.permissions ?? [])];
    form.clearErrors();
}
function open(role?: Role) {
    templateName.value = '';
    current.value = role?.id;
    form.name = role?.name ?? '';
    form.permissions = [...new Set(role?.permissions)];
    form.revision = role?.revision ?? 0;
    form.clearErrors();
    removal.clearErrors();
    editing.value = true;
    void nextTick(() => {
        window.scrollTo({ top: 0 });
        document.getElementById('role-name')?.focus({ preventScroll: true });
    });
}
function close() {
    editing.value = false;
    current.value = undefined;
    void nextTick(() => window.scrollTo({ top: 0 }));
}

function grant(permissions: Set<string>, key: string) {
    permissions.add(key);
    if (key.endsWith('.write')) permissions.add(key.replace(/\.write$/, '.read'));
    const action = props.actions.find((item) => item.key === key);
    if (action) grant(permissions, action.requires);
}
function revoke(permissions: Set<string>, key: string) {
    permissions.delete(key);
    for (const action of props.actions) if (action.requires === key) revoke(permissions, action.key);
}
function setLevel(area: Area, value: Level) {
    const updated = new Set(form.permissions);
    if (area.write && value !== 'write') revoke(updated, area.write);
    if (value === 'none') revoke(updated, area.read);
    else grant(updated, value === 'write' && area.write ? area.write : area.read);
    form.permissions = [...updated];
}
function toggle(key: string, event: Event) {
    const updated = new Set(form.permissions);
    if ((event.target as HTMLInputElement).checked) grant(updated, key);
    else revoke(updated, key);
    form.permissions = [...updated];
}
const allowed = (area: Area, value: Level) =>
    value === 'none' || props.grantable.includes(value === 'write' ? (area.write ?? '') : area.read);

function save() {
    const options = { preserveScroll: true, onSuccess: close };
    if (current.value) form.put(`${path}/${current.value}`, options);
    else form.post(path, options);
}

function remove(role: Role) {
    if (!window.confirm(`Eliminare il ruolo «${role.name}»?`)) return;
    removal.revision = role.revision;
    removal.delete(`${path}/${role.id}`, { preserveScroll: true });
}
</script>

<template>
    <Head title="Ruoli" />
    <PageHeader
        :title="editing ? (current ? 'Modifica ruolo' : 'Nuovo ruolo') : 'Ruoli'"
        :description="
            editing
                ? 'Scegli cosa può vedere e modificare nel pannello chi ha questo ruolo.'
                : 'Ruoli amministrativi e permessi assegnati a ciascuno.'
        "
    >
        <template v-if="can('roles.write')" #actions>
            <Button v-if="editing" variant="secondary" icon="arrow-left" :disabled="form.processing" @click="close"
                >Torna ai ruoli</Button
            >
            <Button v-else icon="plus" @click="open()">Nuovo ruolo</Button>
        </template>
    </PageHeader>
    <form v-if="editing" class="grid gap-6" @submit.prevent="save">
        <EditorLayout aside-first>
            <section v-for="group in groups" :key="group.label" class="surface-frame overflow-hidden">
                <header class="flex items-center gap-3 border-b border-zinc-100 px-5 py-4">
                    <span
                        class="grid size-9 shrink-0 place-items-center rounded-xl text-white shadow-sm"
                        :class="group.chip"
                    >
                        <Icon :name="group.icon" size="md" />
                    </span>
                    <h2 class="min-w-0 flex-1 text-sm font-semibold text-zinc-900">{{ group.label }}</h2>
                    <span class="text-xs text-zinc-600 tabular-nums">
                        {{ active(form.permissions, group.areas) }} di {{ group.areas.length }} aree
                    </span>
                </header>
                <div class="divide-y divide-zinc-100">
                    <div v-for="area in group.areas" :key="area.read" class="grid gap-3 px-5 py-3.5">
                        <fieldset class="flex min-w-0 flex-wrap items-center justify-between gap-x-4 gap-y-2">
                            <legend class="sr-only">{{ area.label }}</legend>
                            <span
                                aria-hidden="true"
                                class="text-sm"
                                :class="
                                    level(form.permissions, area) === 'none'
                                        ? 'text-zinc-600'
                                        : 'font-medium text-zinc-900'
                                "
                                >{{ area.label }}</span
                            >
                            <div class="grid w-full grid-cols-3 gap-1 rounded-lg bg-zinc-100 p-1 sm:w-72">
                                <template v-for="item in levels" :key="item.value">
                                    <label
                                        v-if="item.value !== 'write' || area.write"
                                        class="relative cursor-pointer rounded-md px-2 py-1.5 text-center text-xs font-medium text-zinc-600 transition-colors has-checked:shadow-sm has-focus-visible:outline-2 has-focus-visible:outline-offset-1 has-focus-visible:outline-mare-600 has-disabled:cursor-not-allowed has-disabled:opacity-40"
                                        :class="item.style"
                                    >
                                        <input
                                            type="radio"
                                            class="sr-only"
                                            :name="area.read"
                                            :value="item.value"
                                            :checked="level(form.permissions, area) === item.value"
                                            :disabled="!allowed(area, item.value)"
                                            @change="setLevel(area, item.value)"
                                        />{{ item.label }}</label
                                    >
                                </template>
                            </div>
                        </fieldset>
                        <div v-if="actionsOf(area).length" class="grid gap-2.5 rounded-lg bg-zinc-50 p-3.5">
                            <p class="text-xs font-medium text-zinc-600">Operazioni specifiche</p>
                            <div class="grid gap-x-6 gap-y-2.5 xl:grid-cols-2">
                                <label
                                    v-for="action in actionsOf(area)"
                                    :key="action.key"
                                    class="flex items-start gap-2 text-sm text-zinc-800"
                                    ><FormCheckbox
                                        class="mt-0.5 shrink-0"
                                        :checked="form.permissions.includes(action.key)"
                                        :disabled="!grantable.includes(action.key)"
                                        @change="toggle(action.key, $event)"
                                    />{{ action.label }}</label
                                >
                            </div>
                            <p v-if="area.read === 'products.read'" class="text-xs leading-5 text-zinc-600">
                                Per applicare promozioni o aggiungere varianti nella scheda prodotto serve anche il
                                permesso di creare o modificare il prodotto. L’editor separato delle varianti richiede
                                la modifica del prodotto.
                            </p>
                        </div>
                    </div>
                </div>
            </section>
            <template #aside>
                <Card title="Dettagli del ruolo" icon="pencil">
                    <ModelInput
                        id="role-name"
                        v-model="form.name"
                        label="Nome"
                        :error="form.errors.name"
                        maxlength="100"
                        required
                    />
                    <FormSelect
                        v-if="!current && templates.length"
                        id="role-template"
                        label="Modello di partenza"
                        :model-value="templateName"
                        :options="[
                            { value: '', label: 'Nessun permesso' },
                            ...templates.map((item) => ({ value: item.name, label: item.name })),
                        ]"
                        hint="Cambiando modello sostituisci i permessi selezionati. Puoi personalizzarli prima di salvare."
                        @update:model-value="applyTemplate($event ?? '')"
                    />
                </Card>
                <Card title="Come funzionano i permessi" icon="info" class="max-lg:hidden">
                    <ul class="grid gap-3 text-sm text-zinc-600">
                        <li><strong class="font-medium text-zinc-900">Lettura</strong>: vede l’area.</li>
                        <li><strong class="font-medium text-zinc-900">Modifica</strong>: include la lettura.</li>
                        <li>
                            <strong class="font-medium text-zinc-900">Operazioni specifiche</strong>: attivano anche i
                            permessi necessari.
                        </li>
                    </ul>
                </Card>
            </template>
        </EditorLayout>
        <div class="sticky bottom-4 z-10 grid gap-3">
            <div v-if="failure" class="rounded-xl bg-white shadow-lg shadow-zinc-900/5">
                <Alert tone="error">{{ failure }}</Alert>
            </div>
            <div v-if="selectedRole?.assigned && changed" class="rounded-xl bg-white shadow-lg shadow-zinc-900/5">
                <Alert tone="warning"
                    >Il salvataggio richiederà un nuovo accesso agli account assegnati ({{
                        selectedRole.assigned
                    }}).</Alert
                >
            </div>
            <FormActionBar>
                <template #message>
                    <span aria-live="polite"
                        ><strong class="font-semibold text-zinc-900 tabular-nums">{{ form.permissions.length }}</strong>
                        di {{ total }} permessi selezionati</span
                    >
                </template>
                <Button variant="secondary" :disabled="form.processing" @click="close">Annulla</Button>
                <Button type="submit" :disabled="form.processing">Salva ruolo</Button>
            </FormActionBar>
        </div>
    </form>
    <template v-else>
        <dl class="grid gap-4 sm:grid-cols-3">
            <div
                v-for="tile in tiles"
                :key="tile.label"
                class="flex items-center gap-4 rounded-xl border bg-white bg-linear-to-br p-5 shadow-xs"
                :class="tile.surface"
            >
                <span
                    class="grid size-10 shrink-0 place-items-center rounded-xl text-white shadow-sm sm:max-lg:hidden"
                    :class="tile.chip"
                >
                    <Icon :name="tile.icon" size="lg" />
                </span>
                <div class="flex flex-col-reverse">
                    <dt class="text-sm text-zinc-700">{{ tile.label }}</dt>
                    <dd class="text-3xl font-semibold tracking-tight text-zinc-900 tabular-nums">{{ tile.value }}</dd>
                </div>
            </div>
        </dl>
        <Alert v-if="removal.errors.revision" tone="error">{{ removal.errors.revision }}</Alert>
        <ul class="grid items-start gap-4 md:grid-cols-2 2xl:grid-cols-3">
            <li v-for="role in roles" :key="role.id" class="surface-frame overflow-hidden">
                <div class="grid gap-4 p-5">
                    <div class="flex items-start gap-3">
                        <span
                            class="grid size-10 shrink-0 place-items-center rounded-xl text-sm font-semibold text-white uppercase shadow-sm"
                            :class="role.protected ? 'bg-sabbia-700' : 'bg-mare-600'"
                            aria-hidden="true"
                            >{{ role.name.slice(0, 1) }}</span
                        >
                        <div class="min-w-0 flex-1">
                            <h2 class="font-semibold wrap-anywhere text-zinc-900">{{ role.name }}</h2>
                            <p class="mt-0.5 text-sm text-zinc-600">
                                {{ role.assigned ? `${role.assigned} account` : 'Nessun account' }}
                            </p>
                        </div>
                        <Badge v-if="role.protected" variant="sabbia">Protetto</Badge>
                    </div>
                    <div class="grid gap-1.5">
                        <p class="flex justify-between gap-3 text-sm">
                            <span class="text-zinc-900">{{
                                role.protected ? 'Tutti i permessi' : plural(count(role), 'permesso', 'permessi')
                            }}</span>
                            <span v-if="!role.protected" class="text-zinc-600 tabular-nums">su {{ total }}</span>
                        </p>
                        <div class="h-2 overflow-hidden rounded-full bg-zinc-100" aria-hidden="true">
                            <div
                                class="h-full rounded-full"
                                :class="role.protected ? 'bg-sabbia-700' : 'bg-mare-600'"
                                :style="{ width: `${(count(role) / total) * 100}%` }"
                            />
                        </div>
                    </div>
                    <p v-if="role.protected" class="text-sm text-zinc-600">
                        Accesso completo al pannello. Non si può modificare né eliminare.
                    </p>
                    <ul v-else class="grid gap-2">
                        <li
                            v-for="group in groups"
                            :key="group.label"
                            class="flex items-center gap-2.5 text-sm"
                            :class="active(role.permissions, group.areas) ? 'text-zinc-900' : 'text-zinc-500'"
                        >
                            <span
                                class="grid size-6 shrink-0 place-items-center rounded-md"
                                :class="
                                    active(role.permissions, group.areas)
                                        ? [group.chip, 'text-white']
                                        : 'bg-zinc-100 text-zinc-400'
                                "
                            >
                                <Icon :name="group.icon" size="sm" />
                            </span>
                            <span class="flex-1">{{ group.label }}</span>
                            <span class="tabular-nums">{{
                                active(role.permissions, group.areas)
                                    ? `${active(role.permissions, group.areas)} di ${group.areas.length} aree`
                                    : 'Nessun accesso'
                            }}</span>
                        </li>
                    </ul>
                </div>
                <details v-if="role.permissions.length && !role.protected" class="group/item border-t border-zinc-100">
                    <summary
                        class="flex cursor-pointer list-none items-center justify-between px-5 py-3 text-sm font-medium text-mare-800 hover:bg-zinc-50 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-mare-600 [&::-webkit-details-marker]:hidden"
                    >
                        Tutti i permessi del ruolo
                        <Icon
                            name="chevron-down"
                            size="md"
                            class="text-zinc-400 transition-transform group-open/item:rotate-180"
                        />
                    </summary>
                    <ul class="grid gap-2.5 px-5 pb-5 text-sm">
                        <template v-for="group in groups" :key="group.label">
                            <li
                                v-for="area in group.areas.filter((item) => role.permissions.includes(item.read))"
                                :key="area.read"
                            >
                                <div class="flex items-center justify-between gap-3">
                                    <span>{{ area.label }}</span>
                                    <Badge :variant="level(role.permissions, area) === 'write' ? 'primary' : 'cielo'">{{
                                        level(role.permissions, area) === 'write' ? 'Modifica' : 'Lettura'
                                    }}</Badge>
                                </div>
                                <ul class="grid gap-1 text-zinc-600">
                                    <li
                                        v-for="action in actionsOf(area).filter((item) =>
                                            role.permissions.includes(item.key),
                                        )"
                                        :key="action.key"
                                        class="mt-1 flex items-start gap-1.5"
                                    >
                                        <Icon name="check" size="sm" class="mt-1 text-mare-600" />{{ action.label }}
                                    </li>
                                </ul>
                            </li>
                        </template>
                    </ul>
                </details>
                <div
                    v-if="role.editable"
                    class="flex items-center justify-between gap-3 border-t border-zinc-100 px-5 py-3"
                >
                    <Button size="sm" variant="secondary" icon="pencil" @click="open(role)">Modifica</Button>
                    <Button
                        v-if="role.assigned === 0"
                        variant="danger-text"
                        :disabled="removal.processing"
                        @click="remove(role)"
                        >Elimina</Button
                    >
                </div>
            </li>
        </ul>
    </template>
</template>
