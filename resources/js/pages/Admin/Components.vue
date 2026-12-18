<script setup lang="ts">
import { Head, usePage } from '@inertiajs/vue3';
import { computed, ref } from 'vue';

import FilterActions from '../../components/admin/FilterActions.vue';
import ProductThumbnail from '../../components/admin/ProductThumbnail.vue';
import RichEditor from '../../components/admin/RichEditor.vue';
import ButtonLink from '../../components/ButtonLink.vue';
import ColorChoices from '../../components/catalog/ColorChoices.vue';
import ColorSwatch from '../../components/catalog/ColorSwatch.vue';
import FormCheckbox from '../../components/FormCheckbox.vue';
import FormFile from '../../components/FormFile.vue';
import FormMultiSelect from '../../components/FormMultiSelect.vue';
import FormSwitch from '../../components/FormSwitch.vue';
import FormTextarea from '../../components/FormTextarea.vue';
import Icon from '../../components/Icon.vue';
import ImageField from '../../components/media/ImageField.vue';
import PasswordFields from '../../components/PasswordFields.vue';
import { iconPaths, type IconName } from '../../components/icons';
import { previewUrl } from '../../types/media';
import shopper from './shopper.svg';
import Accordion, { type AccordionItem } from '../../components/Accordion.vue';
import Alert from '../../components/Alert.vue';
import Badge from '../../components/Badge.vue';
import Button, { type ButtonVariant } from '../../components/Button.vue';
import Card from '../../components/Card.vue';
import CatalogPager from '../../components/catalog/CatalogPager.vue';
import DataTable, { type DataTableColumn } from '../../components/DataTable.vue';
import Dropdown, { type DropdownItem } from '../../components/Dropdown.vue';
import EditorLayout from '../../components/EditorLayout.vue';
import EmptyState from '../../components/EmptyState.vue';
import FormActionBar from '../../components/FormActionBar.vue';
import FormInput from '../../components/FormInput.vue';
import FormSelect from '../../components/FormSelect.vue';
import PageHeader from '../../components/PageHeader.vue';
import PageNav from '../../components/PageNav.vue';
import PageNotices from '../../components/PageNotices.vue';
import SegmentedControl from '../../components/SegmentedControl.vue';
import Tabs, { type TabItem } from '../../components/Tabs.vue';
import { toast } from '../../components/toast';
import Tooltip from '../../components/Tooltip.vue';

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
const notifications = ref(true);
const confirmed = ref(false);
const selectedStatuses = ref(['Bozza']);
const notes = ref('');
const description = ref('<p>Shopper in <strong>cotone naturale</strong> con manici lunghi.</p>');
const productImage = ref(shopper);
const colors = [
    { name: 'Mare', hex_codes: ['#126578'] },
    { name: 'Sabbia', hex_codes: ['#efdcb8'] },
    { name: 'Mare e sabbia', hex_codes: ['#126578', '#efdcb8'] },
    { name: 'Tricolore', hex_codes: ['#00875a', '#ffffff', '#ce2939'] },
].map(({ name, hex_codes }, i) => ({
    id: i + 1,
    name,
    sort_order: i,
    swatch: { code: String(i + 1), hex_codes, image: '' },
}));
const color = ref('1');
const filtersOpen = ref(false);
const completedOnly = ref(false);
const filteredOrders = ref(orders);
const iconSearch = ref('');
const icons = (Object.keys(iconPaths) as IconName[]).sort();
const visibleIcons = computed(() =>
    icons.filter((name) => name.toLowerCase().includes(iconSearch.value.trim().toLowerCase())),
);

const sectionNav = [
    { label: 'Componenti', href: '/admin/components' },
    { label: 'Icone', href: '/admin/components#icone' },
    { label: 'Filtri', href: '/admin/components#filtri' },
];

const pageSchemas = [
    {
        id: 'elenco',
        title: 'Elenco',
        example: 'Prodotti, Ordini, Coupon',
        blocks: [
            'PageHeader · azione «Nuovo…» con ButtonLink primario',
            'PageNotices',
            'Filtri in admin-filters con FilterActions',
            'DataTable con testo empty, senza Card intorno (ha già la sua cornice)',
            'CatalogPager',
        ],
    },
    {
        id: 'scheda',
        title: 'Scheda di modifica',
        example: 'Gruppo cliente, Coupon, Stato ordine',
        blocks: [
            'PageHeader con back-href e badge di stato',
            'PageNotices (notice, stale, error, read-only)',
            'EditorLayout: Card con icona e descrizione',
            'FormActionBar con Annulla e Salva',
            '#aside: Riepilogo e Card tone="danger" per eliminare',
        ],
    },
    {
        id: 'impostazioni',
        title: 'Impostazioni',
        example: 'Impostazioni negozio, Email, Fiscalità',
        blocks: [
            'PageHeader con PageNav nello slot #nav se ci sono sottosezioni',
            'PageNotices',
            'Tabs oppure Card con icona e descrizione',
            'FormActionBar quando la pagina ha un solo salvataggio',
        ],
    },
    {
        id: 'strumento',
        title: 'Dettaglio o strumento',
        example: 'Ordine, Importazioni, Diagnostica',
        blocks: [
            'PageHeader con azioni sulla risorsa',
            'PageNotices',
            'EditorLayout o griglia di Card con icona',
            'Card tone="danger" per le azioni irreversibili',
        ],
    },
] as const;

const euro = new Intl.NumberFormat('it-IT', { style: 'currency', currency: 'EUR' });
</script>

<template>
    <Head title="Componenti" />

    <PageHeader
        title="Componenti"
        description="Componenti condivisi e regole d’uso per costruire le pagine del pannello in modo uniforme."
    />

    <Card
        id="schemi"
        title="Schemi di pagina"
        description="Ogni pagina del pannello segue uno di questi quattro schemi, dall’alto verso il basso."
        icon="layers"
    >
        <div class="grid gap-4 md:grid-cols-2">
            <section
                v-for="schema in pageSchemas"
                :key="schema.id"
                :aria-labelledby="`schema-${schema.id}`"
                class="grid content-start gap-3 rounded-xl border border-zinc-200 p-4"
            >
                <div class="grid gap-0.5">
                    <h3 :id="`schema-${schema.id}`" class="text-sm font-semibold text-zinc-900">{{ schema.title }}</h3>
                    <p class="text-xs text-zinc-500">{{ schema.example }}</p>
                </div>
                <ol class="grid gap-1.5">
                    <li
                        v-for="(block, index) in schema.blocks"
                        :key="block"
                        class="flex items-start gap-2 rounded-lg bg-zinc-50 px-3 py-2 text-sm text-zinc-700 ring-1 ring-zinc-200/70"
                    >
                        <span class="text-xs font-semibold text-mare-800 tabular-nums">{{ index + 1 }}</span>
                        <span>{{ block }}</span>
                    </li>
                </ol>
            </section>
        </div>
        <ul class="grid gap-1.5 border-t border-zinc-100 pt-4 text-sm text-zinc-600">
            <li>
                I link e gli accenti del pannello usano i colori <code>mare-*</code>; <code>brand-*</code> è il colore
                della vetrina.
            </li>
            <li>
                Le Card principali hanno icona e descrizione. Un form che occupa la pagina salva dalla FormActionBar; un
                form dentro una singola Card salva con il pulsante in fondo alla Card.
            </li>
            <li>
                Badge di stato: <code>cielo</code> per attivo o pubblicato, <code>sabbia</code> per disattivato o bozza,
                <code>primary</code> per un ruolo speciale (Predefinito), <code>secondary</code> per informazioni
                neutre.
            </li>
            <li>
                I messaggi passano sempre da <code>Alert</code> o <code>PageNotices</code>, mai da paragrafi colorati
                scritti a mano.
            </li>
        </ul>
    </Card>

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
            <template #nav>
                <PageNav label="Sezioni del gruppo" :items="sectionNav" current="/admin/components" />
            </template>
        </PageHeader>
        <p class="text-sm text-zinc-600">
            Ogni pagina inizia con <code>PageHeader</code>, che è il titolo <code>h1</code>: la barra in alto mostra
            solo il percorso. Lo slot <code>#nav</code> ospita <code>PageNav</code> per le sottosezioni.
        </p>
    </Card>

    <Card
        title="Avvisi di pagina"
        description="PageNotices raccoglie conferme, errori, schede non aggiornate e accesso in sola lettura."
        icon="info"
    >
        <PageNotices
            notice="Gruppo cliente salvato."
            stale="Il gruppo è stato modificato da un altro amministratore."
            reload-href="/admin/components"
            read-only="Puoi consultare il gruppo ma non modificarlo."
        />
    </Card>

    <Card
        title="Scheda con colonna laterale"
        description="EditorLayout affianca il modulo a una colonna di riepilogo; FormActionBar resta in fondo mentre scorri."
        icon="columns"
    >
        <EditorLayout>
            <div class="grid gap-3 rounded-xl border border-dashed border-zinc-300 p-4 text-sm text-zinc-600">
                Card del modulo
            </div>
            <FormActionBar message="Salva per applicare le modifiche." cancel-href="/admin/components">
                <Button icon="check">Salva</Button>
            </FormActionBar>
            <template #aside>
                <div class="rounded-xl border border-dashed border-zinc-300 p-4 text-sm text-zinc-600">
                    Riepilogo ed eliminazione
                </div>
            </template>
        </EditorLayout>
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
        <ul class="grid gap-1.5 border-t border-zinc-100 pt-4 text-sm text-zinc-600">
            <li>
                <strong class="text-zinc-900">Primario</strong>: l’azione principale, una per area (Salva, Nuovo…,
                Filtra o Cerca nella barra filtri di un elenco).
            </li>
            <li>
                <strong class="text-zinc-900">Secondario</strong>: azioni di supporto (Modifica, Annulla, Colonne, Altri
                filtri, ricerche dentro un modulo o un selettore).
            </li>
            <li><strong class="text-zinc-900">Cielo e sabbia</strong>: solo come accento di stato, mai per salvare.</li>
            <li><strong class="text-zinc-900">Pericolo</strong>: eliminazioni e annullamenti irreversibili.</li>
            <li><strong class="text-zinc-900">Testo</strong>: azioni in linea dentro righe e tabelle.</li>
        </ul>
    </Card>

    <Card title="Link a pulsante" description="Stesse varianti di Button, per azioni che aprono una pagina.">
        <div class="flex flex-wrap items-center gap-3">
            <ButtonLink href="/admin/components#icone" icon="plus">Nuovo gruppo</ButtonLink>
            <ButtonLink href="/admin/components#icone" variant="secondary" icon="layers">Vai alle icone</ButtonLink>
        </div>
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

    <div class="grid gap-5 lg:grid-cols-2">
        <Card id="switch" title="Switch">
            <div class="flex flex-col gap-2">
                <FormSwitch v-model="notifications" label="Notifiche email" />
                <FormSwitch :model-value="true" label="Avvisi di sistema" disabled />
                <FormSwitch :model-value="false" label="Notifiche SMS" disabled />
            </div>
        </Card>
        <Card title="Checkbox">
            <div class="grid gap-4 text-sm">
                <label class="flex items-center gap-2"
                    ><FormCheckbox v-model="confirmed" /> Confermo la selezione</label
                >
                <label class="flex items-center gap-2"><FormCheckbox danger /> Elimina la bozza</label>
                <label class="flex items-center gap-2 text-zinc-500"
                    ><FormCheckbox checked disabled /> Opzione obbligatoria</label
                >
            </div>
        </Card>
    </div>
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

    <div class="grid gap-5 lg:grid-cols-2">
        <Card title="Selezione multipla">
            <FormMultiSelect
                id="demo-statuses"
                v-model="selectedStatuses"
                label="Stati ordine"
                :options="orderStatusOptions"
                :size="3"
                :hint="selectedStatuses.join(', ')"
                :error="selectedStatuses.length ? undefined : 'Seleziona almeno uno stato.'"
            />
        </Card>
        <Card title="Testo multilinea">
            <div class="grid gap-4">
                <FormTextarea
                    id="demo-notes"
                    v-model="notes"
                    label="Note"
                    :rows="3"
                    :hint="notes.length + ' / 100'"
                    :error="notes.length > 100 ? 'Usa al massimo 100 caratteri.' : undefined"
                />
                <FormTextarea
                    id="demo-disabled"
                    label="Note archiviate"
                    value="Ordine consegnato."
                    disabled
                    :rows="2"
                />
            </div>
        </Card>
        <Card title="Password" description="Usa solo dati di prova.">
            <div class="grid gap-4"><PasswordFields /></div>
        </Card>
        <Card title="Selezione file" description="Il file rimane sul dispositivo.">
            <FormFile label="Allegato PDF" accept="application/pdf" />
        </Card>
    </div>
    <Card title="Editor di testo">
        <RichEditor id="demo-editor" v-model="description" label="Descrizione prodotto" rich :limit="2000" :rows="5" />
    </Card>
    <Card id="filtri" title="Azioni dei filtri">
        <form
            class="grid gap-4"
            @submit.prevent="
                filteredOrders = completedOnly ? orders.filter((order) => order.status === 'Completato') : orders
            "
        >
            <FilterActions v-model="filtersOpen" :count="Number(completedOnly)" reset-href="/admin/components#filtri" />
            <label v-show="filtersOpen" id="advanced-filters" class="flex items-center gap-2 text-sm"
                ><FormCheckbox v-model="completedOnly" /> Solo ordini completati</label
            >
            <p aria-live="polite" class="text-sm">
                Ordini trovati · {{ filteredOrders.length }} di {{ orders.length }}
            </p>
        </form>
    </Card>
    <div class="grid gap-5 lg:grid-cols-2">
        <Card
            title="Selezione immagine"
            description="La selezione aggiorna solo la miniatura di prova. La libreria è quella del negozio."
        >
            <ImageField v-model="productImage" label="Immagine prodotto" />
        </Card>
        <Card title="Miniatura prodotto" description="Passa sulla miniatura o selezionala per ingrandirla.">
            <div class="flex items-center gap-3 text-sm">
                <ProductThumbnail :src="previewUrl(productImage)" name="Prodotto di prova" /> Prodotto di prova
                <ProductThumbnail src="" name="Senza foto" /> Senza foto
            </div>
        </Card>
        <Card title="Campioni colore">
            <div class="grid gap-3">
                <div v-for="item in colors" :key="item.id" class="flex items-center gap-3 text-sm">
                    <ColorSwatch
                        v-for="size in ['sm', 'card', 'md'] as const"
                        :key="size"
                        :size="size"
                        :swatch="item.swatch"
                    />
                    {{ item.name }}
                </div>
            </div>
        </Card>
        <Card title="Selettore colore">
            <div class="grid gap-4">
                <ColorChoices v-model="color" name="demo-color" label="Colore" :values="colors" />
                <ColorChoices model-value="2" name="demo-fixed" label="Colore bloccato" :values="colors" disabled />
            </div>
        </Card>
    </div>
    <Card id="icone" title="Icone">
        <FormInput
            id="icon-search"
            :value="iconSearch"
            @input="iconSearch = ($event.target as HTMLInputElement).value"
            type="search"
            label="Cerca per nome"
            :hint="visibleIcons.length + ' di ' + icons.length"
        />
        <ul class="mt-4 grid grid-cols-[repeat(auto-fit,minmax(8rem,1fr))] gap-2">
            <li
                v-for="name in visibleIcons"
                :key="name"
                class="flex flex-col items-center gap-2 rounded-lg bg-zinc-50 p-3"
            >
                <Icon :name="name" /><code class="break-all text-xs">{{ name }}</code>
            </li>
        </ul>
        <p v-if="!visibleIcons.length" class="text-sm">Nessuna icona trovata.</p>
    </Card>
</template>
