<script setup lang="ts">
import { Head, router, useForm } from '@inertiajs/vue3';
import { nextTick, ref } from 'vue';
import messages from '../../../../translations/ui/adminSettings.json';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import Alert from '../../../components/Alert.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import Icon from '../../../components/Icon.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import PageHeader from '../../../components/PageHeader.vue';

type Entry = { alias: string; term: string };
const props = defineProps<{
    entries: Entry[];
    revision: number;
    shared: Entry[] | null;
    central: boolean;
    offline: boolean;
    misses: { term: string; hits: number; last: string }[] | null;
    stores: string[];
    selected: string;
    unavailable: boolean;
}>();
const tr = useInterfaceLanguage(messages);
const canWrite = useAdminPermissions()('settings.write');
const form = useForm({ revision: props.revision, entries: props.entries });
const store = ref(props.selected);
const endpoint = '/admin/settings/search';
function chooseShop(value = '') {
    router.get(endpoint, value ? { store: value } : {}, {
        only: ['misses', 'selected', 'unavailable'],
        preserveScroll: true,
        preserveState: true,
        replace: true,
        onFinish: () => {
            store.value = props.selected;
        },
    });
}
async function add(alias = '') {
    const index = form.entries.push({ alias, term: '' }) - 1;
    await nextTick();
    document.getElementById((alias ? 'term-' : 'alias-') + index)?.focus();
}
function save() {
    form.put(endpoint, {
        preserveScroll: true,
        onSuccess: (page) => {
            form.defaults({ revision: page.props.revision as number, entries: page.props.entries as Entry[] });
            form.reset();
            store.value = props.selected;
        },
    });
}
</script>
<template>
    <Head :title="tr('Storefront search')" />
    <PageHeader
        :title="tr('Storefront search')"
        :description="
            central
                ? tr('The shops receive changes within one minute when connected.')
                : tr('Local synonyms take priority over shared ones.')
        "
    />
    <div class="grid grid-cols-1 items-start gap-5 xl:grid-cols-[minmax(0,1.3fr)_minmax(22rem,1fr)]">
        <div class="grid min-w-0 grid-cols-1 gap-4">
            <Alert v-if="offline" tone="warning">{{
                tr('Shared dictionary unavailable. Local synonyms still work.')
            }}</Alert>
            <form @submit.prevent="save">
                <Card
                    icon="search"
                    :title="tr('Synonyms')"
                    :description="tr('Use up to five words per field. Exact codes take priority.')"
                >
                    <template #actions
                        ><span class="shrink-0 text-xs tabular-nums text-zinc-500"
                            >{{ form.entries.length }} / 200</span
                        ></template
                    >
                    <Alert v-if="form.errors.entries || form.errors.revision" tone="error">{{
                        form.errors.entries || form.errors.revision
                    }}</Alert>
                    <div
                        v-if="!form.entries.length"
                        class="rounded-lg border border-dashed border-zinc-200 p-6 text-center text-sm text-zinc-600"
                    >
                        {{ tr('No custom synonyms yet.') }}
                    </div>
                    <div
                        v-for="(row, i) in form.entries"
                        :key="i"
                        class="grid grid-cols-[minmax(0,1fr)_auto] items-end gap-2 border-b border-zinc-100 pb-3 sm:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)_auto]"
                    >
                        <div class="col-span-2 min-w-0 sm:col-auto">
                            <ModelInput
                                :id="'alias-' + i"
                                v-model="row.alias"
                                :label="tr('Search term')"
                                :disabled="!canWrite || form.processing"
                                required
                                maxlength="48"
                            />
                        </div>
                        <Icon name="arrow-right" class="mb-3 hidden text-zinc-400 sm:block" />
                        <ModelInput
                            :id="'term-' + i"
                            v-model="row.term"
                            :label="tr('Catalogue term')"
                            :disabled="!canWrite || form.processing"
                            required
                            maxlength="48"
                        />
                        <Button
                            v-if="canWrite"
                            icon="trash"
                            variant="danger-text"
                            :aria-label="tr('Remove synonym') + ' ' + (i + 1)"
                            :disabled="form.processing"
                            @click="form.entries.splice(i, 1)"
                        />
                    </div>
                    <template v-if="canWrite" #footer>
                        <Button
                            variant="secondary"
                            icon="plus"
                            :disabled="form.processing || form.entries.length >= 200"
                            @click="add()"
                            >{{ tr('Add synonym') }}</Button
                        >
                        <Button type="submit" class="ms-auto" :disabled="form.processing || !form.isDirty">{{
                            tr('Save changes')
                        }}</Button>
                    </template>
                </Card>
            </form>
            <Card v-if="shared?.length" icon="book-open" :title="tr('Shared dictionary')">
                <dl class="divide-y divide-zinc-100 text-sm">
                    <div v-for="row in shared" :key="row.alias" class="grid grid-cols-2 gap-3 py-2 wrap-anywhere">
                        <dt>{{ row.alias }}</dt>
                        <dd class="font-medium">{{ row.term }}</dd>
                    </div>
                </dl>
            </Card>
        </div>
        <Card
            icon="history"
            :title="tr('Searches without results')"
            :description="tr('Top 50 terms in the last 30 days. Only submitted searches are counted.')"
        >
            <FormSelect
                v-if="stores.length"
                id="search-shop"
                v-model="store"
                :label="tr('Shop')"
                :options="[
                    { value: '', label: tr('Central catalogue') },
                    ...stores.map((value) => ({ value, label: value })),
                ]"
                @update:model-value="chooseShop"
            />
            <Alert v-if="unavailable" tone="warning">{{ tr('Store statistics unavailable.') }}</Alert>
            <p v-else-if="!misses?.length" class="text-sm text-zinc-600">
                {{ tr('No unsuccessful searches recorded.') }}
            </p>
            <table v-else class="w-full text-start text-sm wrap-anywhere">
                <thead class="text-xs text-zinc-500">
                    <tr>
                        <th class="py-2 text-start">{{ tr('Search term') }}</th>
                        <th class="text-end">{{ tr('Search count') }}</th>
                        <th v-if="canWrite"></th>
                    </tr>
                </thead>
                <tbody class="divide-y divide-zinc-100">
                    <tr v-for="miss in misses" :key="miss.term">
                        <td class="py-2 wrap-anywhere">
                            <strong>{{ miss.term }}</strong
                            ><span class="block text-xs text-zinc-500">{{ tr('Last search') }} · {{ miss.last }}</span>
                        </td>
                        <td class="text-end tabular-nums">{{ miss.hits }}</td>
                        <td v-if="canWrite" class="w-10 text-end">
                            <Button
                                icon="plus"
                                variant="text"
                                :aria-label="tr('Add synonym') + ' ' + miss.term"
                                :title="tr('Add synonym')"
                                :disabled="
                                    form.entries.length >= 200 ||
                                    Array.from(miss.term).length > 48 ||
                                    miss.term.split(' ').length > 5 ||
                                    form.entries.some((e) => e.alias === miss.term)
                                "
                                @click="add(miss.term)"
                            />
                        </td>
                    </tr>
                </tbody>
            </table>
        </Card>
    </div>
</template>
