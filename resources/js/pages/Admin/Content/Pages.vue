<script setup lang="ts">
import { useInformationTopics } from '../../../composables/informationTopics';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminContent.json';

import { Head, Link, useForm, usePage } from '@inertiajs/vue3';
import ButtonLink from '../../../components/ButtonLink.vue';
import PageNotices from '../../../components/PageNotices.vue';
import PageHeader from '../../../components/PageHeader.vue';

import Badge from '../../../components/Badge.vue';
import Card from '../../../components/Card.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import { useAdminLanguage } from '../../../composables/adminLanguage';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { reactive } from 'vue';
import EssentialPages from '../../../components/admin/EssentialPages.vue';
import Alert from '../../../components/Alert.vue';
import Button from '../../../components/Button.vue';
import type { InformationCoverage, InformationTemplate, PageBody } from '../../../types/content';
import type { Page } from '../../../types/catalog';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    coverage?: InformationCoverage;
    templates?: InformationTemplate[];
    comparison?: InformationTemplate;
    offline?: boolean;
    pages: Page<PageBody>;
    notice?: string | null;
}>();

const managesTemplates = usePage().props.shopNetwork;
const selected = reactive<Record<number, string>>({});
const assign = useForm({ kind: '', revision: 0, page_id: 0, page_revision: 0 });
function associate(page: PageBody) {
    const row = props.coverage?.items.find((item) => item.kind === selected[page.id]);
    if (!row || page.revision == null) return;
    assign.kind = row.kind;
    assign.revision = row.revision;
    assign.page_id = page.id;
    assign.page_revision = page.revision;
    assign.post('/admin/content/pages/assignments', {
        preserveScroll: true,
        onSuccess: () => {
            delete selected[page.id];
        },
    });
}
const allowed = useAdminPermissions();
const { locale } = useAdminLanguage();
const topics = useInformationTopics();
</script>

<template>
    <Head :title="tr('Store pages')" />
    <PageHeader
        :title="tr('Store pages')"
        :description="tr('Storefront information pages, such as About us or Terms of sale.')"
    >
        <template #actions>
            <ButtonLink v-if="managesTemplates" href="/admin/content/templates" variant="secondary" icon="document">{{
                tr('Information templates')
            }}</ButtonLink>
            <ButtonLink v-if="allowed('pages.write')" href="/admin/content/pages/new" icon="plus">
                {{ tr('New page') }}
            </ButtonLink>
        </template>
    </PageHeader>
    <PageNotices :notice="notice" />
    <EssentialPages
        v-if="coverage && templates"
        :coverage="coverage"
        :templates="templates"
        :offline="!!offline"
        :comparison="comparison"
    />
    <Card :title="tr('Store pages')" icon="document">
        <Alert v-if="assign.hasErrors" tone="error">{{ Object.values(assign.errors)[0] }}</Alert>
        <p v-if="!pages.data.length" class="text-sm text-zinc-600">
            {{ tr('No pages configured.') }}
        </p>
        <ul v-else class="divide-y divide-zinc-100">
            <li
                v-for="page in pages.data"
                :key="page.id"
                class="flex flex-wrap items-start justify-between gap-3 py-3 text-sm"
            >
                <div class="grid min-w-0 gap-1">
                    <Link
                        :href="'/admin/content/pages/' + page.id"
                        class="font-semibold break-words text-mare-800 hover:underline"
                    >
                        {{ page.name }}
                    </Link>
                    <p class="break-words text-zinc-600">/pages/{{ page.slug }}</p>
                    <p
                        v-if="page.header_menu || page.footer_menu"
                        class="flex flex-wrap gap-x-3 gap-y-1 text-xs text-zinc-600"
                    >
                        <span v-if="page.header_menu">{{ tr('Main menu') }}</span>
                        <span v-if="page.footer_menu">{{ tr('Footer menu') }}</span>
                        <span>{{ tr('Position') }} {{ page.sort_order }}</span>
                    </p>
                </div>
                <form
                    v-if="coverage && allowed('pages.write')"
                    class="flex flex-wrap items-center gap-2"
                    @submit.prevent="associate(page)"
                >
                    <select
                        v-model="selected[page.id]"
                        class="form-field max-w-56 text-sm"
                        required
                        :aria-label="tr('Assign topic') + ' · ' + page.name"
                    >
                        <option :value="undefined" disabled>{{ tr('Assign topic') }}</option>
                        <option
                            v-for="topic in coverage.items"
                            :key="topic.kind"
                            :value="topic.kind"
                            :disabled="topic.page_id === page.id || (!page.published && topic.published)"
                        >
                            {{ topics[topic.kind] }}
                            {{ topic.page_id === page.id ? '✓' : '' }}
                        </option>
                    </select>
                    <Button
                        v-if="selected[page.id]"
                        size="sm"
                        type="submit"
                        variant="secondary"
                        :disabled="assign.processing"
                        >{{ tr('Assign topic') }}</Button
                    >
                </form>
                <Badge :variant="page.published ? 'cielo' : 'sabbia'">
                    {{ page.published ? tr('Published') : tr('Draft') }}
                </Badge>
            </li>
        </ul>
        <CatalogPager :page="pages" :label="tr('Store page pagination')" :locale="locale" />
    </Card>
</template>
