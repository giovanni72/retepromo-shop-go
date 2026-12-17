<script setup lang="ts">
import { Head, setLayoutProps, usePage } from '@inertiajs/vue3';
import { computed, ref } from 'vue';

import Accordion, { type AccordionItem } from '../../components/Accordion.vue';
import Alert from '../../components/Alert.vue';
import Badge from '../../components/Badge.vue';
import Button, { type ButtonVariant } from '../../components/Button.vue';
import Card from '../../components/Card.vue';
import CatalogPager from '../../components/catalog/CatalogPager.vue';
import DataTable, { type DataTableColumn } from '../../components/DataTable.vue';
import Dropdown, { type DropdownItem } from '../../components/Dropdown.vue';
import EmptyState from '../../components/EmptyState.vue';
import FormInput from '../../components/FormInput.vue';
import FormSelect from '../../components/FormSelect.vue';
import PageHeader from '../../components/PageHeader.vue';
import SegmentedControl from '../../components/SegmentedControl.vue';
import Tabs, { type TabItem } from '../../components/Tabs.vue';
import { toast } from '../../components/toast';
import Tooltip from '../../components/Tooltip.vue';

setLayoutProps({ title: 'Componenti' });

const gallery = usePage();
const pagination = computed(() => {
    const url = new URL(gallery.url, 'http://localhost');
    const requested = Number(url.searchParams.get('page'));
    const current = Number.isInteger(requested) ? Math.min(7, Math.max(1, requested)) : 1;
    function pageUrl(page: number) {
        url.searchParams.set('page', String(page));
        return url.pathname + url.search + '#paginazione';
    }
    return {
        current_page: current,
        last_page: 7,
        per_page: 10,
        total: 67,
        from: (current - 1) * 10 + 1,
        to: Math.min(current * 10, 67),
        prev_page_url: current > 1 ? pageUrl(current - 1) : null,
        next_page_url: current < 7 ? pageUrl(current + 1) : null,
    };
});

const buttonStatus = ref('');
const buttonSizes = [
    { value: 'md', label: 'Media' },
    { value: 'sm', label: 'Molto piccola' },
] as const;
const buttonColors = [
    { value: 'cielo', label: 'Cielo', icon: 'pencil' },
    { value: 'sabbia', label: 'Sabbia', icon: 'settings' },
] as const;
const orderStatus = ref('Bozza');
const orderStatusOptions = [
    { value: 'Bozza', label: 'Bozza' },
    { value: 'In lavorazione', label: 'In lavorazione' },
    { value: 'Completato', label: 'Completato' },
];

interface Order extends Record<string, unknown> {
    code: string;
    customer: string;
    status: 'Bozza' | 'In lavorazione' | 'Completato';
    total: number;
}
const orderColumns: DataTableColumn<Order>[] = [
    { key: 'code', label: 'Ordine' },
    { key: 'customer', label: 'Cliente' },
    { key: 'status', label: 'Stato' },
    { key: 'total', label: 'Totale', align: 'right' },
];
const orders: Order[] = [
    { code: 'ORD-1042', customer: 'Lido Azzurro', status: 'Completato', total: 1280.5 },
    { code: 'ORD-1043', customer: 'Bagni Conchiglia', status: 'In lavorazione', total: 642 },
    { code: 'ORD-1044', customer: 'Hotel Faro', status: 'Bozza', total: 89.9 },
    { code: 'ORD-1045', customer: 'Chiringuito Onda', status: 'In lavorazione', total: 315.25 },
];
const statusVariants: Record<Order['status'], ButtonVariant> = {
    Bozza: 'sabbia',
    'In lavorazione': 'cielo',
    Completato: 'primary',
};
const dropdownStatus = ref('');
const orderActions: DropdownItem[] = [
    { value: 'edit', label: 'Modifica', icon: 'pencil' },
    { value: 'duplicate', label: 'Duplica', icon: 'plus' },
    { value: 'send', label: 'Invia al cliente', icon: 'envelope' },
];
const faq: AccordionItem[] = [
    {
        id: 'spedizioni',
        title: 'Quando partono le spedizioni?',
        content: 'Gli ordini confermati entro le 12 partono in giornata, dal lunedì al venerdì.',
        open: true,
    },
    {
        id: 'resi',
        title: 'Come funzionano i resi?',
        content: 'Hai 30 giorni per richiedere il reso dalla tua area riservata.',
    },
    { id: 'pagamenti', title: 'Quali pagamenti accettate?' },
];
const productTab = ref('general');
const initialProductName = 'Shopper in cotone';
const productName = ref(initialProductName);
const productPrice = ref('6,90');
const productStatus = ref('draft');
const productCheck = ref('');
const productVariants = ['Cotone naturale', 'Blu mare'];
const productTabs = computed<TabItem[]>(() => [
    {
        id: 'general',
        label: 'Generale',
        icon: 'box',
        indicator: productName.value === initialProductName ? undefined : 'changes',
    },
    { id: 'commerce', label: 'Prezzo e disponibilità', icon: 'tag' },
    { id: 'organization', label: 'Organizzazione', icon: 'settings' },
    { id: 'variants', label: 'Varianti', icon: 'cart', count: productVariants.length },
    { id: 'delete', label: 'Eliminazione', disabled: true },
]);
const priceMode = ref('discount');
const priceModes = [
    { value: 'discount', label: 'Sconto', icon: 'trend-down', description: 'Riduce il prezzo di listino' },
    { value: 'markup', label: 'Ricarico', icon: 'trend-up', description: 'Aumenta il prezzo di listino' },
] as const;
const viewMode = ref('grid');
const euro = new Intl.NumberFormat('it-IT', { style: 'currency', currency: 'EUR' });
</script>

<template>
    <Head title="Componenti" />

    <Card title="Intestazione pagina" description="Titolo, badge, descrizione e azioni di una scheda." icon="document">
        <PageHeader
            title="Rivenditori"
            back-href="/admin/components"
            back-label="Gruppi clienti"
            description="Prezzi riservati ai rivenditori con sconti per quantità."
        >
            <template #badges>
                <Badge variant="primary" dot>Predefinito</Badge>
                <Badge variant="cielo" dot>Fasce attive</Badge>
            </template>
            <template #actions>
                <Button variant="secondary" icon="pencil">Modifica</Button>
                <Button icon="check">Salva</Button>
            </template>
        </PageHeader>
    </Card>

    <div class="grid gap-6 lg:grid-cols-2">
        <Card title="Controllo segmentato" icon="sliders">
            <SegmentedControl v-model="priceMode" label="Tipo di variazione" :options="[...priceModes]" />
            <SegmentedControl
                v-model="viewMode"
                label="Vista"
                :options="[
                    { value: 'grid', label: 'Griglia', icon: 'dashboard' },
                    { value: 'list', label: 'Elenco', icon: 'list' },
                ]"
            />
        </Card>
        <Card title="Stato vuoto" icon="layers">
            <EmptyState icon="layers" title="Nessuna fascia" description="Aggiungi una fascia per iniziare.">
                <Button variant="secondary" icon="plus">Aggiungi fascia</Button>
            </EmptyState>
        </Card>
    </div>

    <Card
        title="Zona pericolosa"
        description="Card con tono di pericolo per azioni irreversibili."
        icon="trash"
        tone="danger"
    >
        <div class="flex flex-wrap items-center gap-3">
            <Button variant="danger" icon="trash">Elimina</Button>
            <Button variant="danger-text">Annulla ordine</Button>
        </div>
    </Card>

    <Card title="Pulsanti">
        <div class="grid gap-5 divide-y divide-zinc-100">
            <section
                v-for="size in buttonSizes"
                :key="size.value"
                class="flex flex-col gap-3 pb-5 last:pb-0"
                :aria-labelledby="`button-size-${size.value}`"
            >
                <h3 :id="`button-size-${size.value}`" class="text-sm font-medium text-zinc-900">
                    {{ size.label }} <code class="ml-1 text-xs text-zinc-500">{{ size.value }}</code>
                </h3>
                <div class="flex flex-wrap items-center gap-4">
                    <Button :size="size.value" icon="plus" @click="buttonStatus = 'Pulsante primario attivato.'">
                        Primario
                    </Button>
                    <Button
                        :size="size.value"
                        variant="secondary"
                        icon="pencil"
                        @click="buttonStatus = 'Azione Modifica attivata.'"
                    >
                        Modifica
                    </Button>
                    <Button
                        v-for="color in buttonColors"
                        :key="color.value"
                        :size="size.value"
                        :variant="color.value"
                        :icon="color.icon"
                        @click="buttonStatus = `Pulsante ${color.label} attivato.`"
                    >
                        {{ color.label }}
                    </Button>
                    <Button
                        :size="size.value"
                        variant="primary"
                        icon="settings"
                        aria-label="Impostazioni"
                        @click="buttonStatus = 'Azione Impostazioni attivata.'"
                    />
                    <Button :size="size.value" disabled>Disabilitato</Button>
                </div>
            </section>
        </div>
        <p v-if="buttonStatus" role="status" class="text-sm text-zinc-600">{{ buttonStatus }}</p>
    </Card>

    <Card title="Tabella">
        <DataTable :columns="orderColumns" :rows="orders" row-key="code" caption="Ultimi ordini">
            <template #cell-code="{ value }">
                <span class="font-mono text-xs font-semibold text-mare-800">{{ value }}</span>
            </template>
            <template #cell-status="{ row }">
                <Badge :variant="statusVariants[row.status]" dot>{{ row.status }}</Badge>
            </template>
            <template #cell-total="{ row }">
                <span class="font-semibold tabular-nums">{{ euro.format(row.total) }}</span>
            </template>
            <template #actions="{ row }">
                <Button size="sm" variant="secondary" icon="pencil" :aria-label="`Modifica ${row.code}`" />
            </template>
        </DataTable>
        <DataTable :columns="orderColumns" :rows="[]" row-key="code" caption="Ordini vuoti" />
    </Card>

    <Card id="paginazione" title="Paginazione">
        <CatalogPager :page="pagination" label="Paginazione di esempio" preserve-state />
    </Card>

    <Card title="Toast">
        <div class="flex flex-wrap items-center gap-3">
            <Button icon="check" @click="toast.success('Modifiche salvate.')"> Successo </Button>
            <Button variant="cielo" icon="info" @click="toast.info('Nuova promozione disponibile per il weekend.')">
                Informazione
            </Button>
            <Button variant="sabbia" icon="warning" @click="toast.warning('Scorte basse: restano 3 ombrelloni.')">
                Avviso
            </Button>
            <Button variant="secondary" icon="close" @click="toast.error('Impossibile salvare. Riprova tra poco.')">
                Errore
            </Button>
        </div>
    </Card>

    <Card title="Badge">
        <div class="flex flex-wrap items-center gap-3">
            <Badge variant="primary">Mare</Badge>
            <Badge variant="cielo">Cielo</Badge>
            <Badge variant="sabbia">Sabbia</Badge>
            <Badge variant="secondary">Sand</Badge>
            <Badge variant="primary" dot>Completato</Badge>
            <Badge variant="cielo" dot>In lavorazione</Badge>
            <Badge dot>Bozza</Badge>
        </div>
    </Card>

    <Card title="Avvisi">
        <div class="grid gap-3">
            <Alert>Per installare i moduli configura il registro sul server.</Alert>
            <Alert tone="success">Gruppo cliente salvato.</Alert>
            <Alert tone="warning">Il caricamento dei pacchetti non è disponibile al momento.</Alert>
            <Alert tone="error">
                <strong class="font-semibold">Operazione non riuscita</strong>
                <span>Verifica la configurazione e riprova.</span>
                <template #actions><Button size="sm" variant="sabbia">Riprova</Button></template>
            </Alert>
        </div>
    </Card>

    <div class="grid gap-6 lg:grid-cols-2">
        <Card title="Tooltip">
            <div class="flex flex-wrap items-center gap-4 py-8">
                <Tooltip v-slot="{ describedBy }" text="Crea un nuovo ordine">
                    <Button icon="plus" :aria-describedby="describedBy">Nuovo</Button>
                </Tooltip>
                <Tooltip v-slot="{ describedBy }" text="Impostazioni del negozio" placement="bottom">
                    <Button
                        variant="sabbia"
                        icon="settings"
                        aria-label="Impostazioni"
                        :aria-describedby="describedBy"
                    />
                </Tooltip>
            </div>
        </Card>

        <Card title="Dropdown">
            <div class="flex flex-wrap items-start gap-4 pb-36">
                <Dropdown label="Azioni" :items="orderActions" @select="dropdownStatus = `Scelto: ${$event}`" />
                <Dropdown
                    label="Altro"
                    variant="cielo"
                    :items="orderActions"
                    @select="dropdownStatus = `Scelto: ${$event}`"
                />
            </div>
            <p v-if="dropdownStatus" role="status" class="text-sm text-zinc-600">{{ dropdownStatus }}</p>
        </Card>
    </div>

    <Card id="tabs" title="Navigazione a schede">
        <form
            class="flex min-w-0 flex-col gap-4"
            @input="productCheck = ''"
            @submit.prevent="productCheck = 'I campi dell’esempio sono validi.'"
        >
            <Tabs v-model="productTab" label="Sezioni del prodotto di esempio" :items="productTabs">
                <template #panel-general>
                    <div class="grid gap-3 sm:grid-cols-2">
                        <FormInput
                            id="tab-product-name"
                            label="Nome prodotto"
                            :value="productName"
                            required
                            @input="productName = ($event.target as HTMLInputElement).value"
                        />
                        <FormInput id="tab-product-code" label="Modello" value="SHOPPER-COTONE" readonly />
                    </div>
                </template>
                <template #panel-commerce>
                    <div class="grid gap-3 sm:grid-cols-2">
                        <FormInput
                            id="tab-product-price"
                            label="Prezzo unitario (€)"
                            :value="productPrice"
                            inputmode="decimal"
                            required
                            @input="productPrice = ($event.target as HTMLInputElement).value"
                        />
                        <FormInput id="tab-product-stock" label="Giacenza" type="number" value="42" min="0" required />
                    </div>
                </template>
                <template #panel-organization>
                    <div class="grid gap-3 sm:grid-cols-2">
                        <FormInput id="tab-product-category" label="Categoria" value="Accessori" readonly />
                        <FormSelect
                            id="tab-product-status"
                            v-model="productStatus"
                            label="Stato"
                            :options="[
                                { value: 'draft', label: 'Bozza' },
                                { value: 'published', label: 'Pubblicato' },
                            ]"
                        />
                    </div>
                </template>
                <template #panel-variants>
                    <ul class="divide-y divide-zinc-100 text-sm text-zinc-800">
                        <li v-for="variant in productVariants" :key="variant" class="py-2">{{ variant }}</li>
                    </ul>
                </template>
            </Tabs>
            <div class="flex flex-wrap items-center gap-3">
                <Button type="submit" variant="cielo">Verifica esempio</Button>
                <p v-if="productCheck" role="status" class="text-sm text-zinc-600">{{ productCheck }}</p>
            </div>
        </form>
    </Card>

    <Card title="Accordion">
        <Accordion :items="faq" exclusive>
            <template #item-pagamenti> Carta, bonifico e <Badge variant="cielo">PayPal</Badge> </template>
        </Accordion>
    </Card>

    <Card title="Campi di input">
        <div class="grid gap-5 sm:grid-cols-2 xl:grid-cols-3">
            <FormInput id="example-input" label="Nome" placeholder="Mario Rossi" />
            <FormInput
                id="example-input-invalid"
                label="Email"
                type="email"
                value="mario@"
                error="Inserisci un indirizzo email valido."
            />
            <FormInput id="example-input-disabled" label="Codice cliente" value="CL-001" disabled />
            <FormInput id="example-input-suffix" label="Sconto" suffix="%" inputmode="decimal" value="12,50" />
            <FormInput id="example-input-quantity" label="Quantità minima" suffix="pz" type="number" value="10" />
        </div>
    </Card>

    <Card title="Select">
        <div class="grid gap-5 sm:grid-cols-2 xl:grid-cols-3">
            <FormSelect
                id="example-select"
                v-model="orderStatus"
                label="Stato ordine"
                :options="orderStatusOptions"
                :hint="`Selezione corrente · ${orderStatus}`"
            />
            <FormSelect
                id="example-select-disabled"
                model-value="Bozza"
                label="Stato ordine (disabilitato)"
                :options="orderStatusOptions"
                disabled
            />
        </div>
    </Card>
</template>
