<script setup lang="ts">
import { useInformationTopics } from '../../../composables/informationTopics';
import { Head } from '@inertiajs/vue3';
import { ref } from 'vue';
import { useAdminLanguage } from '../../../composables/adminLanguage';
import messages from '../../../../translations/ui/adminContent.json';
import PageHeader from '../../../components/PageHeader.vue';
import Card from '../../../components/Card.vue';
import TemplateEditor from '../../../components/admin/TemplateEditor.vue';
import type { InformationTemplate } from '../../../types/content';

defineProps<{
    templates: InformationTemplate[];
    variables: string[];
}>();
const { t: tr } = useAdminLanguage(messages);
const active = ref('terms');
const topics = useInformationTopics();
</script>
<template>
    <Head :title="tr('Information templates')" />
    <PageHeader
        :title="tr('Information templates')"
        :description="tr('New versions are offered to stores without changing their pages.')"
        back-href="/admin/content/pages"
        :back-label="tr('Store pages')"
    />
    <div class="grid items-start gap-5 lg:grid-cols-[17rem_minmax(0,1fr)]">
        <Card :title="tr('Essential information')" icon="document">
            <nav class="grid gap-1">
                <button
                    v-for="item in templates"
                    :key="item.kind"
                    type="button"
                    class="flex items-center justify-between gap-2 rounded-lg px-3 py-2 text-start text-sm font-medium hover:bg-zinc-100"
                    :class="active === item.kind ? 'bg-mare-500/10 text-mare-800' : 'text-zinc-700'"
                    :aria-pressed="active === item.kind"
                    @click="active = item.kind"
                >
                    {{ topics[item.kind] }}
                    <span class="text-xs tabular-nums">v{{ item.version }}</span>
                </button>
            </nav>
            <p class="mt-4 text-xs leading-relaxed text-zinc-600">
                {{
                    tr('Use these variables for store data. Mark instructions to complete with double square brackets.')
                }}
            </p>
            <div class="mt-2 flex flex-wrap gap-1">
                <code
                    v-for="variable in variables"
                    :key="variable"
                    class="rounded bg-zinc-100 px-1.5 py-1 text-xs text-zinc-700"
                    >{{ '{' + '{' + variable + '}' + '}' }}</code
                >
            </div>
        </Card>
        <div>
            <TemplateEditor
                v-for="template in templates"
                v-show="active === template.kind"
                :key="template.kind + template.version"
                :template="template"
                :title="topics[template.kind]"
            />
        </div>
    </div>
</template>
