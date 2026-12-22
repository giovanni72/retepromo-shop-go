<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import FormSwitch from '../FormSwitch.vue';
import RichEditor from '../admin/RichEditor.vue';
import ModelInput from './ModelInput.vue';
import type { Translation } from '../../types/catalog';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{ prefix: string; required?: boolean; errors: Record<string, string | undefined> }>();
function fieldName(name: string) {
    return props.prefix
        ? props.prefix.slice(0, -1).replace('.', '[') +
              (props.prefix.startsWith('translations.') ? ']' : '') +
              '[' +
              name +
              ']'
        : name;
}
const copy = defineModel<Translation>({ required: true });
</script>

<template>
    <div class="grid grid-cols-1 items-start gap-6 xl:grid-cols-[minmax(0,2fr)_minmax(18rem,1fr)]">
        <div class="flex min-w-0 flex-col gap-3">
            <ModelInput
                v-model="copy.name"
                :id="`${prefix}name`"
                :name="fieldName('name')"
                :label="tr('Product Name')"
                :error="errors[`${prefix}name`]"
                maxlength="120"
                :required="required"
            />
            <slot name="identity" />
            <FormSwitch
                :model-value="!!copy.description_rich"
                @update:model-value="copy.description_rich = $event"
                :name="fieldName('description_rich')"
                value="true"
                :label="tr('HTML description')"
            />
            <RichEditor
                :id="`${prefix}description`"
                :name="fieldName('description')"
                v-model="copy.description"
                :label="tr('Description')"
                :error="errors[`${prefix}description`]"
                :rich="!!copy.description_rich"
                :rows="5"
                :limit="16000"
            />
        </div>
        <div class="grid min-w-0 gap-3 md:grid-cols-2 xl:grid-cols-1">
            <ModelInput
                v-model="copy.seo_title"
                :id="`${prefix}seo_title`"
                :name="fieldName('seo_title')"
                :label="tr('SEO title')"
                maxlength="120"
                :error="errors[`${prefix}seo_title`]"
            />
            <ModelInput
                v-model="copy.seo_description"
                :id="`${prefix}seo_description`"
                :name="fieldName('seo_description')"
                :label="tr('SEO description')"
                maxlength="320"
                :error="errors[`${prefix}seo_description`]"
            />
        </div>
    </div>
</template>
