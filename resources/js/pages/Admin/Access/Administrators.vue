<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminPanel.json';

import Alert from '../../../components/Alert.vue';
import { Head, Link, useForm } from '@inertiajs/vue3';
import PageHeader from '../../../components/PageHeader.vue';
import { computed, nextTick, ref } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import EditorLayout from '../../../components/EditorLayout.vue';
import EmptyState from '../../../components/EmptyState.vue';
import FormActionBar from '../../../components/FormActionBar.vue';
import FormSelect from '../../../components/FormSelect.vue';
import FormSwitch from '../../../components/FormSwitch.vue';
import Icon from '../../../components/Icon.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import type { Page } from '../../../types/catalog';

const tr = useInterfaceLanguage(messagesIT);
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
    active: number;
    roles: { id: number; name: string }[];
}>();
const can = useAdminPermissions();
const current = ref<Administrator>();
const editing = ref(false);
const creation = useForm({ name: '', email: '', password: '', role_id: 0 });
const access = useForm({ role_id: 0, active: true, revision: 0 });
const path = '/admin/settings/administrators';
const choices = computed(() => [
    { value: '', label: tr('Select a role') },
    ...props.roles.map(({ id, name }) => ({ value: String(id), label: name })),
]);

const tiles = computed(() => {
    const disabled = props.administrators.total - props.active;
    return [
        {
            icon: 'users' as const,
            label: tr('Administrators'),
            value: props.administrators.total,
            surface: 'border-mare-600/20 from-mare-500/20 to-mare-500/5',
            chip: 'bg-mare-600',
        },
        {
            icon: 'check' as const,
            label: tr('Active access [2]'),
            value: props.active,
            surface: 'border-cielo-700/20 from-cielo-200 to-cielo-200/25',
            chip: 'bg-cielo-700',
        },
        {
            icon: 'pause' as const,
            label: tr('Access disabled'),
            value: disabled,
            surface: disabled
                ? 'border-sabbia-700/25 from-sabbia-200 to-sabbia-200/25'
                : 'border-zinc-200 from-white to-white',
            chip: disabled ? 'bg-sabbia-700' : 'bg-zinc-400',
        },
    ];
});
const initials = (name: string) =>
    name
        .split(/\s+/)
        .filter(Boolean)
        .slice(0, 2)
        .map((part) => part.charAt(0))
        .join('');
const editable = (item: Administrator) => can('users.write') && props.roles.some((role) => role.id === item.role_id);
const changed = computed(
    () => current.value && (current.value.role_id !== access.role_id || current.value.active !== access.active),
);
const saving = computed(() => creation.processing || access.processing);
const failure = computed(() => access.errors.active || access.errors.revision);

function open(item?: Administrator) {
    current.value = item;
    if (item) {
        access.role_id = item.role_id;
        access.active = item.active;
        access.revision = item.revision;
        access.clearErrors();
    } else {
        creation.reset();
        creation.clearErrors();
    }
    editing.value = true;
    void nextTick(() => {
        window.scrollTo({ top: 0 });
        document.getElementById(item ? 'admin-access-role' : 'admin-name')?.focus({ preventScroll: true });
    });
}
function close() {
    editing.value = false;
    current.value = undefined;
    creation.reset('password');
    void nextTick(() => window.scrollTo({ top: 0 }));
}

function save() {
    if (current.value) access.put(`${path}/${current.value.id}`, { preserveScroll: true, onSuccess: close });
    else
        creation.post(path, {
            preserveScroll: true,
            onSuccess: close,
            onFinish: () => creation.reset('password'),
        });
}
</script>

<template>
    <Head :title="tr('Administrators')" />
    <PageHeader
        :title="editing ? (current ? tr('Change of access') : tr('New Administrator')) : tr('Administrators')"
        :description="
            editing
                ? current
                    ? tr('Change the role or suspend access to the panel.')
                    : tr('Create an account that can enter the panel with the chosen role.')
                : tr('Accounts that access the panel, with their role.')
        "
    >
        <template v-if="can('users.write') && roles.length" #actions>
            <Button v-if="editing" variant="secondary" icon="arrow-left" :disabled="saving" @click="close">{{
                tr('Return to administrators')
            }}</Button>
            <Button v-else icon="plus" @click="open()">{{ tr('New Administrator') }}</Button>
        </template>
    </PageHeader>
    <form v-if="editing" class="grid gap-6" @submit.prevent="save">
        <EditorLayout :aside-first="!!current">
            <template v-if="!current">
                <Card :title="tr('Account data')" icon="users">
                    <div class="grid gap-4 md:grid-cols-2">
                        <ModelInput
                            id="admin-name"
                            v-model="creation.name"
                            :label="tr('Name')"
                            :error="creation.errors.name"
                            maxlength="255"
                            required
                        />
                        <ModelInput
                            id="admin-email"
                            v-model="creation.email"
                            type="email"
                            :label="tr('Email', 'Email')"
                            :error="creation.errors.email"
                            maxlength="255"
                            autocomplete="off"
                            required
                        />
                        <ModelInput
                            id="admin-password"
                            v-model="creation.password"
                            type="password"
                            :label="tr('Initial password')"
                            :hint="tr('Use at least 12 characters.')"
                            :error="creation.errors.password"
                            minlength="12"
                            autocomplete="new-password"
                            required
                        />
                        <FormSelect
                            id="admin-new-role"
                            :label="tr('Role')"
                            :options="choices"
                            :model-value="String(creation.role_id || '')"
                            :error="creation.errors.role_id"
                            required
                            @update:model-value="creation.role_id = Number($event)"
                        />
                    </div>
                </Card>
            </template>
            <Card v-else :title="tr('Role and access')" icon="settings">
                <FormSelect
                    id="admin-access-role"
                    :label="tr('Role')"
                    :options="choices"
                    :model-value="String(access.role_id || '')"
                    :error="access.errors.role_id"
                    required
                    @update:model-value="access.role_id = Number($event)"
                />
                <div class="rounded-lg bg-zinc-50 px-4 py-2.5">
                    <FormSwitch v-model="access.active" :label="tr('Active access')" />
                    <p class="pb-1 text-sm text-zinc-600">
                        {{
                            access.active
                                ? tr('The account can enter the panel.')
                                : tr('The account remains saved but cannot enter the panel.')
                        }}
                    </p>
                </div>
            </Card>
            <template #aside>
                <section v-if="current" class="surface-frame grid justify-items-center gap-1 p-6 text-center">
                    <span
                        class="mb-2 grid size-14 place-items-center rounded-2xl text-lg font-semibold text-white uppercase shadow-sm"
                        :class="current.active ? 'bg-mare-600' : 'bg-zinc-400'"
                        aria-hidden="true"
                        >{{ initials(current.name) }}</span
                    >
                    <h2 class="font-semibold wrap-anywhere text-zinc-900">{{ current.name }}</h2>
                    <p class="text-sm wrap-anywhere text-zinc-600">{{ current.email }}</p>
                    <div class="mt-2 flex flex-wrap justify-center gap-2">
                        <Badge variant="cielo">{{ current.role_name }}</Badge>
                        <Badge :variant="current.active ? 'primary' : 'sabbia'" dot>{{
                            current.active ? tr('Active') : tr('Inactive')
                        }}</Badge>
                    </div>
                </section>
                <Card v-else :title="tr('Good to know')" icon="info">
                    <ul class="grid gap-3 text-sm text-zinc-600">
                        <li>{{ tr('Access is active as soon as you create your account.') }}</li>
                        <li>
                            {{
                                tr(
                                    'No email leaves: you communicate the initial password. You then change from “My account”.',
                                )
                            }}
                        </li>
                        <li>
                            {{ tr('The role decides what it can see and change.') }}
                            <Link
                                v-if="can('roles.read')"
                                href="/admin/settings/roles"
                                class="font-medium text-mare-800 hover:underline"
                                >{{ tr('Watch the roles') }}</Link
                            >
                        </li>
                    </ul>
                </Card>
            </template>
        </EditorLayout>
        <div class="sticky bottom-4 z-10 grid gap-3">
            <div v-if="current && failure" class="rounded-xl bg-white shadow-lg shadow-zinc-900/5">
                <Alert tone="error">{{ failure }}</Alert>
            </div>
            <div v-if="changed" class="rounded-xl bg-white shadow-lg shadow-zinc-900/5">
                <Alert tone="warning">{{
                    access.active
                        ? tr('After saving the account will have to log in again.')
                        : tr('After saving the account will no longer be able to enter the panel.')
                }}</Alert>
            </div>
            <FormActionBar
                :message="current ? undefined : tr('Tutti i campi sono obbligatori.', 'All fields are required.')"
            >
                <Button variant="secondary" :disabled="saving" @click="close">{{ tr('Cancel') }}</Button>
                <Button type="submit" :disabled="saving">{{
                    current ? tr('Save access') : tr('Create administrator')
                }}</Button>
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
        <EmptyState v-if="!administrators.data.length" :title="tr('No administrator')" />
        <section v-else class="surface-frame overflow-hidden">
            <ul class="divide-y divide-zinc-100">
                <li
                    v-for="item in administrators.data"
                    :key="item.id"
                    class="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-4 gap-y-3 px-5 py-4 text-sm hover:bg-zinc-50/70 md:grid-cols-[auto_minmax(0,1.6fr)_minmax(0,1fr)_7rem_9.5rem]"
                >
                    <span
                        class="grid size-10 place-items-center rounded-xl text-sm font-semibold uppercase"
                        :class="item.active ? 'bg-mare-500/15 text-mare-800' : 'bg-zinc-100 text-zinc-500'"
                        aria-hidden="true"
                        >{{ initials(item.name) }}</span
                    >
                    <div class="min-w-0">
                        <p class="font-semibold wrap-anywhere text-zinc-900">{{ item.name }}</p>
                        <p class="wrap-anywhere text-zinc-600">{{ item.email }}</p>
                    </div>
                    <div class="contents max-md:col-start-2 max-md:flex max-md:flex-wrap max-md:gap-2">
                        <div class="min-w-0">
                            <Badge variant="cielo" class="max-w-full"
                                ><span class="truncate">{{ item.role_name }}</span></Badge
                            >
                        </div>
                        <div>
                            <Badge :variant="item.active ? 'primary' : 'sabbia'" dot>{{
                                item.active ? tr('Active') : tr('Inactive')
                            }}</Badge>
                        </div>
                    </div>
                    <Button
                        v-if="editable(item)"
                        size="sm"
                        variant="secondary"
                        icon="pencil"
                        class="justify-self-start max-md:col-start-2 md:justify-self-end"
                        :aria-label="tr('Modifica accesso di :a', 'Edit access for :a', { a: item.name })"
                        @click="open(item)"
                        >{{ tr('Change of access') }}</Button
                    >
                </li>
            </ul>
            <CatalogPager
                v-if="administrators.last_page > 1"
                :page="administrators"
                :label="tr('Admin Page')"
                class="px-5"
            />
        </section>
    </template>
</template>
