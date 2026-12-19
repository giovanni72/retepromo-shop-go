<script setup lang="ts">
import Alert from '../../../components/Alert.vue';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head, useForm } from '@inertiajs/vue3';
import PageNav from '../../../components/PageNav.vue';
import PageHeader from '../../../components/PageHeader.vue';
import { computed, ref } from 'vue';
import FormSelect from '../../../components/FormSelect.vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import DataTable from '../../../components/DataTable.vue';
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
const props = defineProps<{
    roles: Role[];
    templates: { name: string; permissions: string[] }[];
    areas: Area[];
    actions: { key: string; label: string; requires: string }[];
    grantable: string[];
}>();
const can = useAdminPermissions();
const current = ref<number>();
const form = useForm({ name: '', permissions: [] as string[], revision: 0 });
const removal = useForm({ revision: 0 });
const path = '/admin/settings/roles';

const templateName = ref('');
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
function select(role?: Role) {
    templateName.value = '';
    current.value = role?.id;
    form.name = role?.name ?? '';
    form.permissions = [...new Set(role?.permissions)];
    form.revision = role?.revision ?? 0;
    form.clearErrors();
    removal.clearErrors();
}

function toggle(area: Area, permission: string, event: Event) {
    const updated = new Set(form.permissions);
    if ((event.target as HTMLInputElement).checked) {
        updated.add(permission);
        updated.add(area.read);
        let key = permission;
        while (true) {
            const action = props.actions.find((item) => item.key === key);
            if (!action) break;
            key = action.requires;
            updated.add(key);
            if (key.endsWith('.write')) updated.add(key.replace(/\.write$/, '.read'));
        }
    } else {
        function removePermission(key: string) {
            updated.delete(key);
            for (const action of props.actions) if (action.requires === key) removePermission(action.key);
        }
        removePermission(permission);
    }
    form.permissions = [...updated];
}

function save() {
    const options = { preserveScroll: true, onSuccess: () => select() };
    if (current.value) form.put(`${path}/${current.value}`, options);
    else form.post(path, options);
}

function remove(role: Role) {
    if (!window.confirm(`Eliminare il ruolo «${role.name}»?`)) return;
    removal.revision = role.revision;
    removal.delete(`${path}/${role.id}`, {
        preserveScroll: true,
        onSuccess: () => {
            if (current.value === role.id) select();
        },
    });
}
</script>

<template>
    <Head title="Ruoli" />
    <PageHeader title="Ruoli" description="Ruoli amministrativi e permessi assegnati a ciascuno.">
        <template #nav>
            <PageNav
                label="Utenti"
                :items="[
                    ...(can('users.read') ? [{ label: 'Amministratori', href: '/admin/settings/administrators' }] : []),
                    ...(can('roles.read') ? [{ label: 'Ruoli', href: '/admin/settings/roles' }] : []),
                ]"
            />
        </template>
    </PageHeader>
    <div class="grid items-start gap-4 lg:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)]">
        <Card title="Ruoli amministrativi" icon="users">
            <ul class="divide-y divide-zinc-100">
                <li v-for="role in roles" :key="role.id" class="flex flex-wrap justify-between gap-3 py-3 text-sm">
                    <div class="min-w-0 flex-1">
                        <div class="flex flex-wrap items-center gap-2">
                            <span class="font-semibold break-words">{{ role.name }}</span>
                            <Badge v-if="role.protected" variant="sabbia">Protetto</Badge>
                        </div>
                        <p class="mt-1 text-zinc-600">
                            {{ role.protected ? 'Tutti i permessi' : role.permissions.length + ' permessi' }} ·
                            {{ role.assigned }} account
                        </p>
                        <details v-if="role.permissions.length && !role.protected" class="mt-2">
                            <summary class="w-fit cursor-pointer font-medium text-mare-800">Permessi</summary>
                            <ul class="mt-1 space-y-1">
                                <li
                                    v-for="area in areas.filter((item) => role.permissions.includes(item.read))"
                                    :key="area.read"
                                >
                                    {{ area.label }} ·
                                    {{
                                        area.write && role.permissions.includes(area.write)
                                            ? 'Lettura e modifica'
                                            : 'Lettura'
                                    }}
                                </li>
                                <li
                                    v-for="action in actions.filter((item) => role.permissions.includes(item.key))"
                                    :key="action.key"
                                >
                                    {{ action.label }}
                                </li>
                            </ul>
                        </details>
                    </div>
                    <div v-if="role.editable" class="flex items-start gap-2">
                        <Button size="sm" variant="secondary" @click="select(role)">Modifica</Button>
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
            <Alert v-if="removal.errors.revision" tone="error">
                {{ removal.errors.revision }}
            </Alert>
        </Card>
        <Card v-if="can('roles.write')" :title="current ? 'Modifica ruolo' : 'Nuovo ruolo'" icon="users">
            <form class="grid gap-4" @submit.prevent="save">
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
                <ModelInput
                    id="role-name"
                    v-model="form.name"
                    label="Nome"
                    :error="form.errors.name"
                    maxlength="100"
                    required
                />
                <fieldset class="grid min-w-0 gap-2">
                    <legend class="mb-1 text-sm font-semibold" aria-live="polite">
                        Permessi selezionati · {{ form.permissions.length }}
                    </legend>
                    <p class="text-sm text-zinc-600">
                        La modifica include la lettura. Le operazioni specifiche attivano anche i permessi necessari.
                    </p>
                    <DataTable
                        caption="Permessi del ruolo"
                        row-key="read"
                        :rows="props.areas"
                        :columns="[
                            { key: 'label', label: 'Area', rowHeader: true },
                            { key: 'read', label: 'Lettura', align: 'center' },
                            { key: 'write', label: 'Modifica', align: 'center' },
                        ]"
                    >
                        <template #cell-read="{ row: area }">
                            <FormCheckbox
                                :aria-label="`${area.label}, lettura`"
                                :checked="form.permissions.includes(area.read)"
                                :disabled="
                                    !grantable.includes(area.read) ||
                                    !!(area.write && form.permissions.includes(area.write))
                                "
                                @change="toggle(area, area.read, $event)"
                            />
                        </template>
                        <template #cell-write="{ row: area }">
                            <FormCheckbox
                                v-if="area.write"
                                :aria-label="`${area.label}, modifica`"
                                :checked="form.permissions.includes(area.write)"
                                :disabled="!grantable.includes(area.write)"
                                @change="toggle(area, area.write, $event)"
                            />
                            <span v-else aria-hidden="true">—</span>
                        </template>
                    </DataTable>
                </fieldset>
                <fieldset class="grid gap-2">
                    <legend class="text-sm font-semibold">Operazioni specifiche</legend>
                    <p class="text-sm text-zinc-600">
                        Per applicare promozioni o aggiungere varianti nella scheda prodotto serve anche il permesso di
                        creare o modificare il prodotto. L’editor separato delle varianti richiede la modifica del
                        prodotto.
                    </p>
                    <label v-for="action in actions" :key="action.key" class="flex items-center gap-2 text-sm"
                        ><FormCheckbox
                            :checked="form.permissions.includes(action.key)"
                            :disabled="!grantable.includes(action.key)"
                            @change="toggle({ label: action.label, read: action.requires }, action.key, $event)"
                        />{{ action.label }}</label
                    >
                </fieldset>
                <Alert v-if="form.errors.permissions || form.errors.revision" tone="error">
                    {{ form.errors.permissions || form.errors.revision }}
                </Alert>
                <Alert v-if="selectedRole?.assigned && changed"
                    >Il salvataggio richiederà un nuovo accesso agli account assegnati ({{
                        selectedRole.assigned
                    }}).</Alert
                >
                <div class="flex gap-2">
                    <Button type="submit" :disabled="form.processing">Salva ruolo</Button>
                    <Button v-if="current" variant="secondary" @click="select()">Annulla</Button>
                </div>
            </form>
        </Card>
    </div>
</template>
