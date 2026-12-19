<script setup lang="ts">
import Alert from '../../../components/Alert.vue';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head, useForm } from '@inertiajs/vue3';
import PageNav from '../../../components/PageNav.vue';
import PageHeader from '../../../components/PageHeader.vue';
import { computed, ref } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import type { Page } from '../../../types/catalog';

type Administrator = {
    id: number;
    name: string;
    email: string;
    role_id: number;
    role_name: string;
    active: boolean;
    revision: number;
};
const props = defineProps<{
    administrators: Page<Administrator>;
    roles: { id: number; name: string }[];
}>();
const can = useAdminPermissions();
const current = ref<Administrator>();
const creation = useForm({ name: '', email: '', password: '', role_id: 0 });
const access = useForm({ role_id: 0, active: true, revision: 0 });
const path = '/admin/settings/administrators';
const choices = computed(() => [
    { value: '', label: 'Seleziona un ruolo' },
    ...props.roles.map(({ id, name }) => ({ value: String(id), label: name })),
]);

function edit(item: Administrator) {
    current.value = item;
    access.role_id = item.role_id;
    access.active = item.active;
    access.revision = item.revision;
    access.clearErrors();
}

function save() {
    if (current.value) {
        access.put(`${path}/${current.value.id}`, {
            preserveScroll: true,
            onSuccess: () => (current.value = undefined),
        });
    } else {
        creation.post(path, {
            preserveScroll: true,
            onSuccess: () => creation.reset(),
            onFinish: () => creation.reset('password'),
        });
    }
}
</script>

<template>
    <Head title="Amministratori" />
    <PageHeader title="Amministratori" description="Account che accedono al pannello, con il loro ruolo.">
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
    <div class="grid items-start gap-4 lg:grid-cols-[minmax(0,1.15fr)_minmax(0,1fr)]">
        <Card title="Amministratori" icon="users">
            <p v-if="!administrators.data.length" class="text-sm text-zinc-600">Nessun amministratore.</p>
            <ul class="divide-y divide-zinc-100">
                <li
                    v-for="item in administrators.data"
                    :key="item.id"
                    class="flex flex-wrap justify-between gap-2 py-3 text-sm"
                >
                    <div class="min-w-0 flex-1 basis-40">
                        <p class="font-semibold break-words">{{ item.name }}</p>
                        <p class="break-words text-zinc-600">{{ item.email }}</p>
                        <p class="mt-1 flex flex-wrap items-center gap-2">
                            {{ item.role_name }}
                            <Badge :variant="item.active ? 'cielo' : 'sabbia'">{{
                                item.active ? 'Attivo' : 'Disattivato'
                            }}</Badge>
                        </p>
                    </div>
                    <Button
                        v-if="can('users.write') && roles.some((role) => role.id === item.role_id)"
                        size="sm"
                        variant="secondary"
                        @click="edit(item)"
                        >Modifica accesso</Button
                    >
                </li>
            </ul>
            <CatalogPager :page="administrators" label="Paginazione amministratori" />
        </Card>
        <Card
            v-if="can('users.write') && roles.length"
            :title="current ? 'Modifica accesso' : 'Nuovo amministratore'"
            icon="users"
        >
            <form class="grid gap-4" @submit.prevent="save">
                <template v-if="!current">
                    <ModelInput
                        id="admin-name"
                        v-model="creation.name"
                        label="Nome"
                        :error="creation.errors.name"
                        maxlength="255"
                        required
                    />
                    <ModelInput
                        id="admin-email"
                        v-model="creation.email"
                        type="email"
                        label="Email"
                        :error="creation.errors.email"
                        maxlength="255"
                        autocomplete="off"
                        required
                    />
                    <ModelInput
                        id="admin-password"
                        v-model="creation.password"
                        type="password"
                        label="Password iniziale"
                        hint="Usa almeno 12 caratteri."
                        :error="creation.errors.password"
                        minlength="12"
                        autocomplete="new-password"
                        required
                    />
                    <FormSelect
                        id="admin-new-role"
                        label="Ruolo"
                        :options="choices"
                        :model-value="String(creation.role_id || '')"
                        :error="creation.errors.role_id"
                        required
                        @update:model-value="creation.role_id = Number($event)"
                    />
                </template>
                <template v-else>
                    <p class="text-sm font-semibold">{{ current.name }} · {{ current.email }}</p>
                    <FormSelect
                        id="admin-access-role"
                        label="Ruolo"
                        :options="choices"
                        :model-value="String(access.role_id || '')"
                        :error="access.errors.role_id"
                        required
                        @update:model-value="access.role_id = Number($event)"
                    />
                    <label class="flex items-center gap-2 text-sm"
                        ><FormCheckbox v-model="access.active" /> Accesso attivo</label
                    >
                    <Alert v-if="access.errors.active || access.errors.revision" tone="error">
                        {{ access.errors.active || access.errors.revision }}
                    </Alert>
                </template>
                <div class="flex gap-2">
                    <Button type="submit" :disabled="creation.processing || access.processing">{{
                        current ? 'Salva accesso' : 'Crea amministratore'
                    }}</Button>
                    <Button v-if="current" variant="secondary" @click="current = undefined">Annulla</Button>
                </div>
            </form>
        </Card>
    </div>
</template>
