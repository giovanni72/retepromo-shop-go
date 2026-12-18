<script setup lang="ts">
import Alert from '../../components/Alert.vue';
import { Form, Head, Link, useForm } from '@inertiajs/vue3';
import PageHeader from '../../components/PageHeader.vue';
import { ref, watch } from 'vue';

import Button from '../../components/Button.vue';
import Card from '../../components/Card.vue';
import FormInput from '../../components/FormInput.vue';
import FormSelect from '../../components/FormSelect.vue';
import Icon from '../../components/Icon.vue';
import MediaPicker from '../../components/media/MediaPicker.vue';
import { useAdminLanguage } from '../../composables/adminLanguage';
import { useAdminPermissions } from '../../composables/adminPermissions';
import { personalMediaPath } from '../../types/media';

const props = defineProps<{
    profile: { name: string; email: string; role: string; avatar: string; locale: 'it' | 'en' };
}>();
const { t } = useAdminLanguage();
const allowed = useAdminPermissions();
const picker = ref<'personal' | 'shared'>();
const avatarMedia = useForm({ media_id: 0, personal: true });

function chooseAvatar(files: string[]) {
    const file = files[0];
    if (!file || !picker.value) return;
    avatarMedia.media_id = Number(file.slice('media:'.length));
    avatarMedia.personal = picker.value === 'personal';
    picker.value = undefined;
    avatarMedia.post('/admin/account/avatar/media', { preserveScroll: true });
}

const language = ref<string>(props.profile.locale);
const languages = [
    { value: 'it', label: 'Italiano' },
    { value: 'en', label: 'English' },
];
const passwords = ['current_password', 'password', 'password_confirmation'];

watch(
    () => props.profile.locale,
    (locale) => (language.value = locale),
);
</script>

<template>
    <Head title="Account" />
    <PageHeader
        :title="t('Il mio account', 'My account')"
        :description="
            t(
                'Profilo, password, lingua del pannello e sessioni del tuo account.',
                'Profile, password, panel language and sessions of your account.',
            )
        "
    />
    <div class="grid grid-cols-1 content-start gap-6 xl:grid-cols-2">
        <Card :title="t('Profilo', 'Profile')" icon="users">
            <Form
                action="/admin/account"
                method="put"
                error-bag="profile"
                :reset-on-error="['current_password']"
                :reset-on-success="['current_password']"
                class="flex flex-col gap-4"
                v-slot="{ errors, processing }"
            >
                <FormInput
                    id="account-name"
                    name="name"
                    :label="t('Nome', 'Name')"
                    :value="profile.name"
                    :error="errors.name"
                    autocomplete="name"
                    maxlength="255"
                    required
                />
                <FormInput
                    id="account-email"
                    name="email"
                    label="Email"
                    type="email"
                    :value="profile.email"
                    :error="errors.email"
                    autocomplete="username"
                    maxlength="255"
                    required
                />
                <FormInput
                    id="account-email-password"
                    name="current_password"
                    :label="t('Password attuale', 'Current password')"
                    type="password"
                    autocomplete="current-password"
                    :hint="t('Richiesta per cambiare email.', 'Required to change your email address.')"
                    :error="errors.current_password"
                />
                <div class="flex flex-wrap items-center gap-3">
                    <Button type="submit" :disabled="processing">{{ t('Salva profilo', 'Save profile') }}</Button>
                    <p class="text-sm text-zinc-600">
                        {{ t('Ruolo', 'Role') }} · <span class="font-medium">{{ profile.role }}</span>
                    </p>
                </div>
            </Form>
        </Card>

        <Card title="Password" icon="users">
            <Form
                action="/admin/account/password"
                method="put"
                error-bag="accountPassword"
                :reset-on-error="passwords"
                :reset-on-success="passwords"
                class="flex flex-col gap-4"
                v-slot="{ errors, processing }"
            >
                <input type="text" name="username" autocomplete="username" :value="profile.email" hidden />
                <FormInput
                    id="account-current-password"
                    name="current_password"
                    :label="t('Password attuale', 'Current password')"
                    type="password"
                    autocomplete="current-password"
                    :error="errors.current_password"
                    required
                />
                <FormInput
                    id="account-password"
                    name="password"
                    :label="t('Nuova password', 'New password')"
                    type="password"
                    autocomplete="new-password"
                    :hint="t('Usa almeno 12 caratteri.', 'Use at least 12 characters.')"
                    :error="errors.password"
                    minlength="12"
                    required
                />
                <FormInput
                    id="account-password-confirmation"
                    name="password_confirmation"
                    :label="t('Conferma nuova password', 'Confirm new password')"
                    type="password"
                    autocomplete="new-password"
                    required
                />
                <div>
                    <Button type="submit" :disabled="processing">
                        {{ t('Cambia password', 'Change password') }}
                    </Button>
                </div>
            </Form>
        </Card>

        <Card :title="t('Foto del profilo', 'Profile photo')" icon="image">
            <div class="flex items-start gap-4">
                <img
                    v-if="profile.avatar"
                    :src="profile.avatar"
                    alt=""
                    width="80"
                    height="80"
                    class="size-20 shrink-0 rounded-full bg-zinc-100 object-cover"
                />
                <span v-else class="grid size-20 shrink-0 place-items-center rounded-full bg-zinc-100 text-zinc-600">
                    <Icon name="users" />
                </span>
                <div class="min-w-0 grow">
                    <Form
                        action="/admin/account/avatar"
                        method="post"
                        reset-on-success
                        class="flex flex-col gap-4"
                        v-slot="{ errors, processing }"
                    >
                        <FormInput
                            id="account-avatar"
                            name="avatar"
                            :label="t('Scegli una foto', 'Choose a photo')"
                            type="file"
                            accept="image/jpeg,image/png,image/webp"
                            :error="errors.avatar"
                            :hint="t('JPEG, PNG o WebP fino a 2 MB.', 'JPEG, PNG or WebP up to 2 MB.')"
                            required
                        />
                        <div>
                            <Button type="submit" :disabled="processing">{{ t('Carica foto', 'Upload photo') }}</Button>
                        </div>
                    </Form>
                    <div class="mt-4 flex flex-wrap gap-2">
                        <Button variant="secondary" :disabled="avatarMedia.processing" @click="picker = 'personal'">
                            {{ t('Scegli dai file personali', 'Choose from personal files') }}
                        </Button>
                        <Button
                            v-if="allowed('media.read')"
                            variant="secondary"
                            :disabled="avatarMedia.processing"
                            @click="picker = 'shared'"
                        >
                            {{ t('Scegli dalla libreria condivisa', 'Choose from shared library') }}
                        </Button>
                    </div>
                    <Alert v-if="avatarMedia.errors.media_id" class="mt-2" tone="error">
                        {{ avatarMedia.errors.media_id }}
                    </Alert>
                    <MediaPicker
                        v-if="picker"
                        :key="picker"
                        :limit="1"
                        :personal="picker === 'personal'"
                        @close="picker = undefined"
                        @select="chooseAvatar"
                    />
                    <Link
                        :href="personalMediaPath"
                        class="mt-4 inline-block text-sm font-medium underline underline-offset-4"
                    >
                        {{ t('Gestisci file personali', 'Manage personal files') }}
                    </Link>
                    <Form
                        v-if="profile.avatar"
                        :key="profile.avatar"
                        action="/admin/account/avatar"
                        method="delete"
                        class="mt-4"
                        v-slot="{ processing }"
                    >
                        <Button type="submit" variant="secondary" :disabled="processing">
                            {{ t('Rimuovi foto', 'Remove photo') }}
                        </Button>
                    </Form>
                </div>
            </div>
        </Card>

        <Card :title="t('Lingua del pannello', 'Admin language')" icon="settings">
            <Form
                action="/admin/account/language"
                method="put"
                class="flex flex-col gap-4"
                v-slot="{ errors, processing }"
            >
                <FormSelect
                    id="account-language"
                    v-model="language"
                    :label="t('Lingua', 'Language')"
                    name="locale"
                    :options="languages"
                    :error="errors.locale"
                    required
                />
                <div>
                    <Button type="submit" :disabled="processing || profile.locale === language">
                        {{ t('Salva lingua', 'Save language') }}
                    </Button>
                </div>
            </Form>
        </Card>
    </div>
</template>
