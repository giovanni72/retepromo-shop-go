<script setup lang="ts">
import { Head, setLayoutProps, useForm } from '@inertiajs/vue3';
import { ref } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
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
const props = defineProps<{ roles: Role[]; areas: Area[]; grantable: string[] }>();
setLayoutProps({ title: 'Ruoli' });
const can = useAdminPermissions();
const current = ref<number>();
const form = useForm({ name: '', permissions: [] as string[], revision: 0 });
const removal = useForm({ revision: 0 });
const path = '/admin/settings/roles';

function select(role?: Role) {
    current.value = role?.id;
    form.name = role?.name ?? '';
    form.permissions = [...(role?.permissions ?? [])];
    form.revision = role?.revision ?? 0;
    form.clearErrors();
    removal.clearErrors();
}

function toggle(area: Area, permission: string, event: Event) {
    const updated = new Set(form.permissions);
    if ((event.target as HTMLInputElement).checked) {
        updated.add(permission);
        updated.add(area.read);
    } else {
        updated.delete(permission);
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
    <div class="grid items-start gap-4 lg:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)]">
        <Card title="Ruoli amministrativi">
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
                            <summary class="w-fit cursor-pointer font-medium text-brand-800">Permessi</summary>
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
                            </ul>
                        </details>
                    </div>
                    <div v-if="role.editable" class="flex items-start gap-2">
                        <Button size="sm" variant="sabbia" @click="select(role)">Modifica</Button>
                        <Button
                            v-if="role.assigned === 0"
                            size="sm"
                            variant="sabbia"
                            :disabled="removal.processing"
                            @click="remove(role)"
                            >Elimina</Button
                        >
                    </div>
                </li>
            </ul>
            <p v-if="removal.errors.revision" role="alert" class="text-sm text-red-700">
                {{ removal.errors.revision }}
            </p>
        </Card>
        <Card v-if="can('roles.write')" :title="current ? 'Modifica ruolo' : 'Nuovo ruolo'">
            <form class="grid gap-4" @submit.prevent="save">
                <ModelInput
                    id="role-name"
                    v-model="form.name"
                    label="Nome"
                    :error="form.errors.name"
                    maxlength="100"
                    required
                />
                <fieldset class="grid min-w-0 gap-2">
                    <legend class="mb-1 text-sm font-semibold">Permessi</legend>
                    <table class="w-full text-left text-sm">
                        <thead>
                            <tr class="border-b border-zinc-200">
                                <th scope="col" class="py-2">Area</th>
                                <th scope="col" class="px-2 text-center">Lettura</th>
                                <th scope="col" class="px-2 text-center">Modifica</th>
                            </tr>
                        </thead>
                        <tbody class="divide-y divide-zinc-100">
                            <tr v-for="area in props.areas" :key="area.read">
                                <th scope="row" class="py-2 font-normal">{{ area.label }}</th>
                                <td class="text-center">
                                    <input
                                        type="checkbox"
                                        class="accent-brand-800"
                                        :aria-label="`${area.label}, lettura`"
                                        :checked="form.permissions.includes(area.read)"
                                        :disabled="
                                            !grantable.includes(area.read) ||
                                            !!(area.write && form.permissions.includes(area.write))
                                        "
                                        @change="toggle(area, area.read, $event)"
                                    />
                                </td>
                                <td class="text-center">
                                    <input
                                        v-if="area.write"
                                        type="checkbox"
                                        class="accent-brand-800"
                                        :aria-label="`${area.label}, modifica`"
                                        :checked="form.permissions.includes(area.write)"
                                        :disabled="!grantable.includes(area.write)"
                                        @change="toggle(area, area.write, $event)"
                                    />
                                    <span v-else aria-hidden="true">—</span>
                                </td>
                            </tr>
                        </tbody>
                    </table>
                </fieldset>
                <p v-if="form.errors.permissions || form.errors.revision" role="alert" class="text-sm text-red-700">
                    {{ form.errors.permissions || form.errors.revision }}
                </p>
                <div class="flex gap-2">
                    <Button type="submit" :disabled="form.processing">Salva ruolo</Button>
                    <Button v-if="current" variant="sabbia" @click="select()">Annulla</Button>
                </div>
            </form>
        </Card>
    </div>
</template>
