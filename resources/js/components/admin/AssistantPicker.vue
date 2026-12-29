<script setup lang="ts">
import { computed } from 'vue';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messages from '../../../translations/ui/adminSettings.json';
import { assistants, assistantIdentity } from '../../types/assistantIdentity';
import AssistantAvatar from '../catalog/AssistantAvatar.vue';
import RemoInstructionsLink from './RemoInstructionsLink.vue';
import Alert from '../Alert.vue';
import ModelInput from '../catalog/ModelInput.vue';
import Card from '../Card.vue';
const tr = useInterfaceLanguage(messages);
const avatar = defineModel<string>('avatar', { required: true });
const name = defineModel<string>('name', { required: true });
defineProps<{ disabled: boolean; avatarError?: string; nameError?: string }>();
const selected = computed(() => assistantIdentity({ assistant_avatar: avatar.value }));
</script>
<template>
    <Card :title="tr('AI search')">
        <fieldset :disabled="disabled" class="grid gap-5">
            <legend class="sr-only">{{ tr('AI search') }}</legend>
            <p class="text-sm text-zinc-600">
                {{
                    tr(
                        'Choose the name and character shown in the search bar. Product pages use the classic configurator.',
                    )
                }}
            </p>
            <div class="grid grid-cols-2 gap-3 md:grid-cols-4">
                <label
                    v-for="item in assistants"
                    :key="item.id"
                    class="relative grid cursor-pointer justify-items-center gap-2 rounded-xl border p-3 text-sm font-semibold has-focus-visible:ring-2 has-disabled:cursor-default"
                    :class="
                        avatar === item.id
                            ? 'border-mare-700 bg-mare-500/10 ring-1 ring-mare-700'
                            : 'border-zinc-200 hover:border-zinc-400'
                    "
                >
                    <input
                        v-model="avatar"
                        type="radio"
                        name="presentation[assistant_avatar]"
                        :value="item.id"
                        class="absolute top-3 right-3 accent-mare-700"
                    />
                    <AssistantAvatar :avatar="item" class="mt-4 h-28 w-full" />
                    {{ item.name }}
                </label>
            </div>
            <Alert v-if="avatarError" tone="error">{{ avatarError }}</Alert>
            <div class="grid items-center gap-4 md:grid-cols-2">
                <ModelInput
                    id="assistant-name"
                    v-model="name"
                    name="presentation[assistant_name]"
                    maxlength="24"
                    :label="tr('Name in the search bar')"
                    :placeholder="selected.name"
                    :hint="tr('Leave blank to use :name.', { name: selected.name })"
                    :error="nameError"
                />
                <div class="flex items-center gap-4 rounded-xl bg-[#fcf9f4] p-3">
                    <AssistantAvatar :avatar="selected" class="h-28 w-20 shrink-0" />
                    <div class="min-w-0 text-sm wrap-anywhere">
                        <strong>{{ tr('Search with :name', { name: name.trim() || selected.name }) }}</strong>
                    </div>
                </div>
            </div>
        </fieldset>
        <RemoInstructionsLink />
    </Card>
</template>
