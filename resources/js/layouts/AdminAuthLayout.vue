<script setup lang="ts">
import { adminDirection } from '../composables/adminLanguage';
import { useInterfaceLanguage } from '../composables/interfaceLanguage';
import messagesIT from '../../translations/ui/adminPanel.json';

import { Link } from '@inertiajs/vue3';
import { watchEffect } from 'vue';

import AppLogo from '../components/AppLogo.vue';
import AuthForm from '../components/AuthForm.vue';
import Button from '../components/Button.vue';
import FormSelect from '../components/FormSelect.vue';
import Toaster from '../components/Toaster.vue';
import Icon from '../components/Icon.vue';
import { useAdminLanguage } from '../composables/adminLanguage';
import type { NavItem } from '../types/navigation';

const tr = useInterfaceLanguage(messagesIT);
defineProps<{
    title: string;
    description: string;
    returnLink: NavItem;
    wide?: boolean;
    csrfToken: string;
    accessTarget: 'login' | 'forgot' | 'reset' | 'setup' | 'assisted';
    resetAccess?: { email: string; token: string };
}>();

const { locale } = useAdminLanguage();
const { languages } = useAdminLanguage();

const rtl = adminDirection();
watchEffect(() => {
    if (typeof document !== 'undefined') {
        document.documentElement.lang = locale.value;
        document.documentElement.dir = rtl.value ? 'rtl' : 'ltr';
    }
});
</script>

<template>
    <div class="flex min-h-screen items-center justify-center bg-zinc-100 px-4 py-8 font-sans text-zinc-900">
        <main
            class="w-full overflow-hidden rounded-xl border border-zinc-200 bg-white shadow-sm"
            :class="wide ? 'max-w-2xl' : 'max-w-md'"
        >
            <div class="flex items-center justify-center border-b border-zinc-200 bg-white px-6 py-5 sm:px-8">
                <AppLogo href="/admin/login" admin class="w-48" />
            </div>

            <div class="flex flex-col gap-6 p-6 sm:p-8">
                <div class="flex flex-col gap-2">
                    <h1 class="text-2xl font-semibold tracking-tight">{{ title }}</h1>
                    <p class="text-sm text-zinc-600">{{ description }}</p>
                </div>

                <Toaster />
                <slot />

                <AuthForm
                    v-if="accessTarget !== 'login'"
                    action="/admin/language"
                    :csrf-token="csrfToken"
                    class="flex flex-wrap items-end gap-3 border-t border-zinc-200 pt-4"
                    v-slot="{ errors, processing }"
                >
                    <input type="hidden" name="target" :value="accessTarget" />
                    <template v-if="resetAccess">
                        <input type="hidden" name="email" :value="resetAccess.email" />
                        <input type="hidden" name="token" :value="resetAccess.token" />
                    </template>
                    <FormSelect
                        id="access-language"
                        name="locale"
                        :label="tr('Admin language')"
                        :model-value="locale"
                        :options="languages"
                        :error="errors.locale ?? errors.target"
                        class="grow"
                    />
                    <Button type="submit" variant="sabbia" :disabled="processing">{{ tr('Apply') }}</Button>
                </AuthForm>

                <Link
                    :href="returnLink.href"
                    class="flex w-fit items-center gap-2 text-sm font-medium text-zinc-600 hover:text-brand-800"
                >
                    <Icon v-if="returnLink.icon" :name="returnLink.icon" size="md" />
                    {{ returnLink.label }}
                </Link>
            </div>
        </main>
    </div>
</template>
