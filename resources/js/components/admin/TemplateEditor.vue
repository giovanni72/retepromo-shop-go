<script setup lang="ts">
import { useForm } from '@inertiajs/vue3';
import { useAdminLanguage } from '../../composables/adminLanguage';
import messages from '../../../translations/ui/adminContent.json';
import type { InformationTemplate } from '../../types/content';
import Card from '../Card.vue';
import Button from '../Button.vue';
import Alert from '../Alert.vue';

const props = defineProps<{ template: InformationTemplate; title: string }>();
const { t: tr } = useAdminLanguage(messages);
const form = useForm({ ...props.template });
</script>
<template>
    <Card :title="title" icon="document">
        <form class="grid gap-5" @submit.prevent="form.post('/admin/content/templates', { preserveScroll: true })">
            <label v-for="key in ['body', 'body_en'] as const" :key="key" class="grid gap-2 text-sm font-medium">
                {{ key === 'body' ? 'Italiano' : 'English' }}
                <textarea
                    v-model="form[key]"
                    :lang="key === 'body' ? 'it' : 'en'"
                    required
                    rows="10"
                    maxlength="40000"
                    class="form-field min-h-44 resize-y font-normal leading-relaxed"
                />
            </label>
            <Alert v-if="form.hasErrors" tone="error">{{ Object.values(form.errors)[0] }}</Alert>
            <div class="flex flex-wrap items-center justify-between gap-3">
                <span class="text-xs text-zinc-600">{{ tr('Version') }} {{ template.version }}</span>
                <Button type="submit" icon="check" :disabled="form.processing || !form.isDirty">{{
                    tr('Publish new version')
                }}</Button>
            </div>
        </form>
    </Card>
</template>
