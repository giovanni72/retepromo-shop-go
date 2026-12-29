<script setup lang="ts">
import { useInformationTopics } from '../../composables/informationTopics';
import { Link, useForm } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import { useAdminLanguage } from '../../composables/adminLanguage';
import { useAdminPermissions } from '../../composables/adminPermissions';
import messages from '../../../translations/ui/adminContent.json';
import type { InformationCoverage, InformationTemplate, Requirement } from '../../types/content';
import Card from '../Card.vue';
import Alert from '../Alert.vue';
import Button from '../Button.vue';
import Badge from '../Badge.vue';

const props = defineProps<{
    coverage: InformationCoverage;
    templates: InformationTemplate[];
    offline: boolean;
    comparison?: { kind: string; body: string; body_en: string };
}>();
const { t: tr, locale } = useAdminLanguage(messages);
const allowed = useAdminPermissions();
const path = '/admin/content/pages';
const language = ref<'body' | 'body_en'>(locale.value === 'en' ? 'body_en' : 'body');
const drafts = useForm({ kind: '', version: 0, revision: 0 });
const items = computed(() => props.coverage.items.map((row, index) => ({ ...row, template: props.templates[index] })));
function create(item: Requirement, version: number) {
    drafts.kind = item.kind;
    drafts.version = version;
    drafts.revision = item.revision;
    drafts.post(path + '/drafts');
}
const topics = useInformationTopics();
</script>
<template>
    <Card
        icon="checklist"
        :title="tr('Essential information')"
        :description="tr('Assign topics to existing pages below or create drafts. One page can cover several topics.')"
    >
        <template #actions
            ><strong class="shrink-0 text-sm tabular-nums">{{ coverage.ready }} / {{ items.length }}</strong></template
        >
        <progress
            class="block h-2 w-full accent-mare-700"
            :value="coverage.ready"
            :max="items.length"
            :aria-label="tr('Essential information')"
        />
        <p v-if="coverage.required && coverage.ready < items.length" class="mt-3 text-sm text-amber-900">
            {{ tr('Orders open in each language once all five topics are published in that language.') }}
        </p>
        <Alert v-if="offline" tone="warning">{{
            tr('Central templates unavailable. Showing the built-in drafts.')
        }}</Alert>
        <Alert v-if="drafts.hasErrors" tone="error">{{ Object.values(drafts.errors)[0] }}</Alert>
        <ul class="mt-2 divide-y divide-zinc-100">
            <li v-for="row in items" :key="row.kind" :id="'topic-' + row.kind" class="grid gap-3 py-3 text-sm">
                <div class="flex flex-wrap items-center gap-3">
                    <div class="min-w-0 grow">
                        <p class="font-semibold">{{ topics[row.kind] }}</p>
                        <Link
                            v-if="row.page_id"
                            class="break-words text-mare-800 underline underline-offset-2"
                            :href="path + '/' + row.page_id"
                            >{{ row.page_name }}</Link
                        >
                        <span v-if="row.version" class="ms-2 text-xs text-zinc-500">v{{ row.version }}</span>
                        <p v-if="row.missing.length" class="mt-1 flex flex-wrap gap-2 text-xs text-amber-900">
                            {{ tr('To complete') }}
                            <template v-for="code in row.missing" :key="code">
                                <Link
                                    v-if="code === 'it' || code === 'en'"
                                    class="underline underline-offset-2"
                                    :href="path + '/' + row.page_id + '?language=' + code"
                                    >{{ code.toUpperCase() }}</Link
                                >
                                <Link
                                    v-else-if="allowed('settings.read')"
                                    class="underline underline-offset-2"
                                    :href="
                                        '/admin/settings/translations/entries?kind=pages&locale=' +
                                        code +
                                        '&search=' +
                                        encodeURIComponent(row.page_name)
                                    "
                                    >{{ code.toUpperCase() }}</Link
                                >
                                <span v-else>{{ code.toUpperCase() }}</span>
                            </template>
                        </p>
                    </div>
                    <Badge v-if="row.changes?.length" variant="sabbia">{{ tr('Review needed') }}</Badge>
                    <Alert v-if="row.images" tone="error">{{
                        tr('Images are not allowed in the terms of sale. Remove them from all languages.')
                    }}</Alert>
                    <Badge v-if="row.version && row.template.version > row.version" variant="primary"
                        >{{ tr('New version') }} · {{ row.template.version }}</Badge
                    >
                    <Badge dot :variant="row.published && !row.images && !row.missing.length ? 'cielo' : 'sabbia'">{{
                        !row.page_id ? tr('Missing') : row.published ? tr('Published') : tr('Draft')
                    }}</Badge>
                    <Link
                        v-if="row.page_id"
                        :href="path + '?compare=' + row.kind + '#topic-' + row.kind"
                        class="font-semibold text-mare-800 hover:underline"
                        >{{ tr('Compare') }}</Link
                    >
                    <Button
                        v-else-if="allowed('pages.write')"
                        size="sm"
                        variant="secondary"
                        :disabled="drafts.processing"
                        @click="create(row, row.template.version)"
                        >{{ tr('Create from template') }}</Button
                    >
                </div>
                <div v-if="comparison?.kind === row.kind" class="grid gap-3 rounded-lg bg-zinc-50 p-4">
                    <div class="flex gap-4">
                        <button
                            v-for="key in ['body', 'body_en'] as const"
                            :key="key"
                            type="button"
                            :aria-pressed="language === key"
                            :class="language === key ? 'font-semibold text-mare-800 underline' : ''"
                            @click="language = key"
                        >
                            {{ key === 'body' ? 'Italiano' : 'English' }}
                        </button>
                        <Link :href="path" class="ms-auto text-zinc-700 underline">{{ tr('Close') }}</Link>
                    </div>
                    <div class="grid gap-4 lg:grid-cols-2">
                        <div class="min-w-0">
                            <strong>{{ row.page_name }}</strong>
                            <p class="mt-2 max-h-80 overflow-auto break-words whitespace-pre-wrap">
                                {{ comparison[language] || '—' }}
                            </p>
                        </div>
                        <div class="min-w-0">
                            <strong>{{ tr('Template') }} · v{{ row.template.version }}</strong>
                            <p class="mt-2 max-h-80 overflow-auto break-words whitespace-pre-wrap">
                                {{ row.template[language] }}
                            </p>
                        </div>
                    </div>
                    <p class="text-xs text-zinc-600">
                        {{ tr('The current page stays linked until you publish and assign its replacement.') }}
                    </p>
                    <Button
                        v-if="allowed('pages.write')"
                        size="sm"
                        variant="secondary"
                        class="w-fit"
                        :disabled="drafts.processing"
                        @click="create(row, row.template.version)"
                        >{{ tr('Create separate draft') }}</Button
                    >
                </div>
            </li>
        </ul>
    </Card>
</template>
