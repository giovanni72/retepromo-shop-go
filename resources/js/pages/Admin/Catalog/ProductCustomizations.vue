<script setup lang="ts">
import { Head, Link, router, setLayoutProps, useForm } from '@inertiajs/vue3';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import type { PrintEntry, PrintCombination } from '../../../types/customizations';
const props = defineProps<{
    productID: number;
    productName: string;
    revision: number;
    codes: PrintEntry[];
    selected: number;
    assignment: { code_id: number; minimum: number };
    combinations: PrintCombination[];
    excluded: number[];
}>();
setLayoutProps({ title: 'Personalizzazioni del prodotto' });
const can = useAdminPermissions();
const product = '/admin/catalog/products/' + props.productID;
const path = product + '/customizations';
const form = useForm({
    revision: props.revision,
    code_id: props.selected,
    minimum: props.assignment.minimum,
    excluded: [...(props.excluded ?? [])],
});
function select(event: Event) {
    router.get(path, { code: Number((event.target as HTMLSelectElement).value) }, { preserveState: false });
}
</script>
<template>
    <Head :title="'Personalizzazioni · ' + productName" />
    <div class="space-y-4">
        <Link :href="product + '?section=variants'" class="text-sm font-semibold text-mare-800"
            >Torna a {{ productName }}</Link
        >
        <Card :title="productName"
            ><form class="space-y-4" @submit.prevent="form.put(path, { preserveState: 'errors' })">
                <fieldset :disabled="!can('products.write')" class="space-y-4">
                    <label
                        >Codice stampa<select class="form-field" :value="selected" @change="select">
                            <option :value="0">Nessuna personalizzazione</option>
                            <option v-for="c in codes" :key="c.id" :value="c.id">
                                {{ c.code }} · {{ c.name }}{{ c.active ? '' : ' (inattivo)' }}
                            </option>
                        </select></label
                    >
                    <template v-if="selected"
                        ><label
                            >Quantità minima per personalizzare<input
                                v-model.number="form.minimum"
                                class="form-field"
                                type="number"
                                min="1"
                                max="999999"
                                required
                        /></label>
                        <fieldset>
                            <legend class="mb-2 font-semibold">Lavorazioni da escludere per questo prodotto</legend>
                            <div class="grid gap-2 sm:grid-cols-2">
                                <label v-for="c in combinations" :key="c.id"
                                    ><input v-model="form.excluded" type="checkbox" :value="c.id" /> {{ c.position }} ·
                                    {{ c.technique }}{{ c.active ? '' : ' (inattiva)' }}</label
                                >
                            </div>
                            <p v-if="!combinations.length">Il codice scelto non ha ancora lavorazioni.</p>
                        </fieldset>
                    </template>
                </fieldset>
                <p v-for="(message, key) in form.errors" :key="key" role="alert" class="text-red-700">{{ message }}</p>
                <div class="flex items-center gap-4">
                    <Button v-if="can('products.write')" type="submit" :disabled="form.processing"
                        >Salva personalizzazioni</Button
                    >
                    <Link
                        :href="'/admin/catalog/customizations?code=' + selected"
                        class="text-sm font-semibold text-mare-800"
                        >Apri listino</Link
                    >
                </div>
            </form></Card
        >
    </div>
</template>
