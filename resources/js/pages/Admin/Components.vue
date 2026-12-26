<script setup lang="ts">
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { Head, usePage } from '@inertiajs/vue3';
import { computed, ref } from 'vue';

import FilterActions from '../../components/admin/FilterActions.vue';
import ProductThumbnail from '../../components/ProductThumbnail.vue';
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
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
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
    { value: 'sm', label: tr('Very small') },
] as const;
const buttonColors = [
    { value: 'cielo', label: tr('Heavens'), icon: 'pencil' },
    { value: 'sabbia', label: tr('Sand'), icon: 'settings' },
] as const;
const orderStatus = ref('Bozza');
const orderStatusOptions = [
    { value: 'Bozza', label: tr('Draft') },
    { value: 'In lavorazione', label: tr('In working') },
    { value: 'Completato', label: tr('Completed') },
];

interface Order extends Record<string, unknown> {
    code: string;
    customer: string;
    status: 'Bozza' | 'In lavorazione' | 'Completato';
    total: number;
}
const orderColumns: DataTableColumn<Order>[] = [
    { key: 'code', label: tr('Order') },
    { key: 'customer', label: tr('Customer') },
    { key: 'status', label: tr('Status') },
    { key: 'total', label: tr('Total [2]'), align: 'right' },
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
    { value: 'edit', label: tr('Edit'), icon: 'pencil' },
    { value: 'duplicate', label: tr('Duplicate'), icon: 'plus' },
    { value: 'send', label: tr('Send to the customer'), icon: 'envelope' },
];
const faq: AccordionItem[] = [
    {
        id: 'spedizioni',
        title: tr('When do shipments leave?'),
        content: 'Gli ordini confermati entro le 12 partono in giornata, dal lunedì al venerdì.',
        open: true,
    },
    {
        id: 'resi',
        title: tr('How do the returns work?'),
        content: 'Hai 30 giorni per richiedere il reso dalla tua area riservata.',
    },
    { id: 'pagamenti', title: tr('What payments do you accept?') },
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
        label: tr('General'),
        icon: 'box',
        indicator: productName.value === initialProductName ? undefined : 'changes',
    },
    { id: 'commerce', label: tr('Price and availability'), icon: 'tag' },
    { id: 'organization', label: tr('Organization'), icon: 'settings' },
    { id: 'variants', label: tr('Variants'), icon: 'cart', count: productVariants.length },
    { id: 'delete', label: tr('Removal'), disabled: true },
]);
const priceMode = ref('discount');
const priceModes = [
    { value: 'discount', label: tr('Discount'), icon: 'trend-down', description: tr('Reduces price list') },
    { value: 'markup', label: tr('Markup'), icon: 'trend-up', description: tr('Increases price list') },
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
const appliedCompleted = ref(false);
const iconSearch = ref('');
const icons = (Object.keys(iconPaths) as IconName[]).sort();
const visibleIcons = computed(() =>
    icons.filter((name) => name.toLowerCase().includes(iconSearch.value.trim().toLowerCase())),
);

const sectionNav = [
    { label: tr('Components'), href: '/admin/components' },
    { label: tr('Icons'), href: '/admin/components#icone' },
    { label: tr('Filters'), href: '/admin/components#filtri' },
];

const pageSchemas = [
    {
        id: 'elenco',
        title: tr('List'),
        example: 'Prodotti, Ordini, Coupon',
        blocks: [
            'PageHeader · azione «Nuovo…» con ButtonLink primario',
            'PageNotices',
            'FilterForm e FilterActions per gli elenchi con ricerca sul server',
            'DataTable con testo empty, senza Card intorno (ha già la sua cornice)',
            'CatalogPager',
        ],
    },
    {
        id: 'scheda',
        title: tr('Editing card'),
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
        title: tr('Settings'),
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
        title: tr('Detail or instrument'),
        example: 'Ordine, Importazioni, Diagnostica',
        blocks: [
            'PageHeader con azioni sulla risorsa',
            'PageNotices',
            'EditorLayout o griglia di Card con icona',
            'Card tone="danger" per le azioni irreversibili',
        ],
    },
] as const;

const euro = new Intl.NumberFormat(formats.locale.value, { style: 'currency', currency: 'EUR' });
</script>

<template>
    <Head :title="tr('Components')" />

    <PageHeader
        :title="tr('Components')"
        :description="tr('Shared components and usage rules to build the panel pages evenly.')"
    />

    <Card
        id="schemi"
        :title="tr('Page diagrams')"
        :description="tr('Each page of the panel follows one of these four patterns, from top to bottom.')"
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
                {{ tr('Panel links and accents use colors') }} <code>mare-*</code>; <code>brand-*</code>
                {{ tr('is the color of the window.') }}
            </li>
            <li>
                {{
                    tr(
                        'The main cards have icon and description. A form that occupies the page saved by FormActionBar; a form inside a single Card saves with the button at the bottom of the Card.',
                    )
                }}
            </li>
            <li>
                {{ tr('Status Badge:') }} <code>cielo</code> {{ tr('for active or published,') }} <code>sabbia</code>
                {{ tr('to disable or draft,') }} <code>primary</code> {{ tr('for a special role (Predefinite),') }}
                <code>secondary</code> {{ tr('for neutral information.') }}
            </li>
            <li>
                {{ tr('Messages always pass by') }} <code>Alert</code> o <code>PageNotices</code
                >{{ tr(', never by handwritten colored paragraphs.') }}
            </li>
        </ul>
    </Card>

    <Card
        :title="tr('Header page')"
        :description="tr('Title, badge, description and actions of a card.')"
        icon="document"
    >
        <PageHeader
            :title="tr('Resellers')"
            back-href="/admin/components"
            back-label="Gruppi clienti"
            :description="tr('Prices reserved for retailers with discounts per quantity.')"
        >
            <template #badges>
                <Badge variant="primary" dot>{{ tr('Default') }}</Badge>
                <Badge variant="cielo" dot>{{ tr('Active phase') }}</Badge>
            </template>
            <template #actions>
                <Button variant="secondary" icon="pencil">{{ tr('Edit') }}</Button>
                <Button icon="check">{{ tr('Save') }}</Button>
            </template>
            <template #nav>
                <PageNav :label="tr('Group Sections')" :items="sectionNav" current="/admin/components" />
            </template>
        </PageHeader>
        <p class="text-sm text-zinc-600">
            {{ tr('Each page starts with') }} <code>PageHeader</code>{{ tr(', which is the title') }} <code>h1</code
            >{{ tr(': the top bar shows only the path. The slot') }} <code>#nav</code> {{ tr('host') }}
            <code>PageNav</code> {{ tr('for subsections.') }}
        </p>
    </Card>

    <Card
        :title="tr('Page Notices')"
        :description="tr('PageNotices collects confirmations, errors, unregistered cards and read-only access.')"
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
        :title="tr('Card with side column')"
        :description="
            tr(
                'EditorLayout supports the form to a summary column; FormActionBar remains at the bottom while you scroll.',
            )
        "
        icon="columns"
    >
        <EditorLayout>
            <div class="grid gap-3 rounded-xl border border-dashed border-zinc-300 p-4 text-sm text-zinc-600">
                {{ tr('Card of the module') }}
            </div>
            <FormActionBar message="Salva per applicare le modifiche." cancel-href="/admin/components">
                <Button icon="check">{{ tr('Save') }}</Button>
            </FormActionBar>
            <template #aside>
                <div class="rounded-xl border border-dashed border-zinc-300 p-4 text-sm text-zinc-600">
                    {{ tr('Summary and elimination') }}
                </div>
            </template>
        </EditorLayout>
    </Card>

    <div class="grid gap-6 lg:grid-cols-2">
        <Card :title="tr('Segmented control')" icon="sliders">
            <SegmentedControl v-model="priceMode" :label="tr('Type of variation')" :options="[...priceModes]" />
            <SegmentedControl
                v-model="viewMode"
                :label="tr('View')"
                :options="[
                    { value: 'grid', label: 'Griglia', icon: 'dashboard' },
                    { value: 'list', label: 'Elenco', icon: 'list' },
                ]"
            />
        </Card>
        <Card :title="tr('Empty state')" icon="layers">
            <EmptyState icon="layers" :title="tr('No band')" :description="tr('Add a band to start.')">
                <Button variant="secondary" icon="plus">{{ tr('Add band') }}</Button>
            </EmptyState>
        </Card>
    </div>

    <Card
        :title="tr('Dangerous zone')"
        :description="tr('Card with tone of danger for irreversible actions.')"
        icon="trash"
        tone="danger"
    >
        <div class="flex flex-wrap items-center gap-3">
            <Button variant="danger" icon="trash">{{ tr('Delete') }}</Button>
            <Button variant="danger-text">{{ tr('Cancel order') }}</Button>
        </div>
    </Card>

    <Card :title="tr('Buttons')">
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
                        {{ tr('Primary') }}
                    </Button>
                    <Button
                        :size="size.value"
                        variant="secondary"
                        icon="pencil"
                        @click="buttonStatus = 'Azione Modifica attivata.'"
                    >
                        {{ tr('Edit') }}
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
                        :aria-label="tr('Settings')"
                        @click="buttonStatus = 'Azione Impostazioni attivata.'"
                    />
                    <Button :size="size.value" disabled>{{ tr('Disabled') }}</Button>
                </div>
            </section>
        </div>
        <p v-if="buttonStatus" role="status" class="text-sm text-zinc-600">{{ buttonStatus }}</p>
        <ul class="grid gap-1.5 border-t border-zinc-100 pt-4 text-sm text-zinc-600">
            <li>
                <strong class="text-zinc-900">{{ tr('Primary') }}</strong
                >{{
                    tr(': the main action, one per area (Save, New..., Filter or Search in the filter bar of a list).')
                }}
            </li>
            <li>
                <strong class="text-zinc-900">{{ tr('Secondary') }}</strong
                >{{
                    tr(': support actions (Edit, Cancel, Columns, Other filters, search within a module or selector).')
                }}
            </li>
            <li>
                <strong class="text-zinc-900">{{ tr('Sky and sand') }}</strong
                >{{ tr(': only as a state accent, never to save.') }}
            </li>
            <li>
                <strong class="text-zinc-900">{{ tr('Danger') }}</strong
                >{{ tr(': irreversible cancellations and cancellations.') }}
            </li>
            <li>
                <strong class="text-zinc-900">{{ tr('Text') }}</strong>{{ tr(': Online actions in rows and tables.') }}
            </li>
        </ul>
    </Card>

    <Card :title="tr('Link to button')" :description="tr('Same variants of Button, for actions opening a page.')">
        <div class="flex flex-wrap items-center gap-3">
            <ButtonLink href="/admin/components#icone" icon="plus">{{ tr('New group') }}</ButtonLink>
            <ButtonLink href="/admin/components#icone" variant="secondary" icon="layers">{{
                tr('Go to icons')
            }}</ButtonLink>
        </div>
    </Card>
    <Card :title="tr('Table')">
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

    <Card id="paginazione" :title="tr('Page')">
        <CatalogPager :page="pagination" :label="tr('Sample Page')" preserve-state />
    </Card>

    <Card title="Toast">
        <div class="flex flex-wrap items-center gap-3">
            <Button icon="check" @click="toast.success('Modifiche salvate.')"> {{ tr('Success') }} </Button>
            <Button variant="cielo" icon="info" @click="toast.info('Nuova promozione disponibile per il weekend.')">
                {{ tr('Information') }}
            </Button>
            <Button variant="sabbia" icon="warning" @click="toast.warning('Scorte basse: restano 3 ombrelloni.')">
                {{ tr('Notice') }}
            </Button>
            <Button variant="secondary" icon="close" @click="toast.error('Impossibile salvare. Riprova tra poco.')">
                {{ tr('Error') }}
            </Button>
        </div>
    </Card>

    <Card title="Badge">
        <div class="flex flex-wrap items-center gap-3">
            <Badge variant="primary">{{ tr('Sea') }}</Badge>
            <Badge variant="cielo">{{ tr('Heavens') }}</Badge>
            <Badge variant="sabbia">{{ tr('Sand') }}</Badge>
            <Badge variant="secondary">{{ tr('Sandals') }}</Badge>
            <Badge variant="primary" dot>{{ tr('Completed') }}</Badge>
            <Badge variant="cielo" dot>{{ tr('In working') }}</Badge>
            <Badge dot>{{ tr('Draft') }}</Badge>
        </div>
    </Card>

    <Card :title="tr('Alerts')">
        <div class="grid gap-3">
            <Alert>{{ tr('To install the modules configure the log on the server.') }}</Alert>
            <Alert tone="success">{{ tr('Customer group saved.') }}</Alert>
            <Alert tone="warning">{{ tr('Packing is not available at the moment.') }}</Alert>
            <Alert tone="error">
                <strong class="font-semibold">{{ tr('Unsuccessful operation') }}</strong>
                <span>{{ tr('Check the configuration and try again.') }}</span>
                <template #actions><Button size="sm" variant="sabbia">{{ tr('Retry') }}</Button></template>
            </Alert>
        </div>
    </Card>

    <div class="grid gap-6 lg:grid-cols-2">
        <Card title="Tooltip">
            <div class="flex flex-wrap items-center gap-4 py-8">
                <Tooltip v-slot="{ describedBy }" text="Crea un nuovo ordine">
                    <Button icon="plus" :aria-describedby="describedBy">{{ tr('New') }}</Button>
                </Tooltip>
                <Tooltip v-slot="{ describedBy }" text="Impostazioni del negozio" placement="bottom">
                    <Button
                        variant="sabbia"
                        icon="settings"
                        :aria-label="tr('Settings')"
                        :aria-describedby="describedBy"
                    />
                </Tooltip>
            </div>
        </Card>

        <Card title="Dropdown">
            <div class="flex flex-wrap items-start gap-4 pb-36">
                <Dropdown :label="tr('Actions')" :items="orderActions" @select="dropdownStatus = `Scelto: ${$event}`" />
                <Dropdown
                    :label="tr('Other')"
                    variant="cielo"
                    :items="orderActions"
                    @select="dropdownStatus = `Scelto: ${$event}`"
                />
            </div>
            <p v-if="dropdownStatus" role="status" class="text-sm text-zinc-600">{{ dropdownStatus }}</p>
        </Card>
    </div>

    <Card id="tabs" :title="tr('Tab navigation')">
        <form
            class="flex min-w-0 flex-col gap-4"
            @input="productCheck = ''"
            @submit.prevent="productCheck = 'I campi dell’esempio sono validi.'"
        >
            <Tabs v-model="productTab" :label="tr('Sample Product Sections')" :items="productTabs">
                <template #panel-general>
                    <div class="grid gap-3 sm:grid-cols-2">
                        <FormInput
                            id="tab-product-name"
                            :label="tr('Product Name')"
                            :value="productName"
                            required
                            @input="productName = ($event.target as HTMLInputElement).value"
                        />
                        <FormInput id="tab-product-code" :label="tr('Model')" value="SHOPPER-COTONE" readonly />
                    </div>
                </template>
                <template #panel-commerce>
                    <div class="grid gap-3 sm:grid-cols-2">
                        <FormInput
                            id="tab-product-price"
                            :label="tr('Unit price (€)')"
                            :value="productPrice"
                            inputmode="decimal"
                            required
                            @input="productPrice = ($event.target as HTMLInputElement).value"
                        />
                        <FormInput
                            id="tab-product-stock"
                            :label="tr('Stock')"
                            type="number"
                            value="42"
                            min="0"
                            required
                        />
                    </div>
                </template>
                <template #panel-organization>
                    <div class="grid gap-3 sm:grid-cols-2">
                        <FormInput id="tab-product-category" :label="tr('Category')" value="Accessori" readonly />
                        <FormSelect
                            id="tab-product-status"
                            v-model="productStatus"
                            :label="tr('Status')"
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
                <Button type="submit" variant="cielo">{{ tr('Check for example') }}</Button>
                <p v-if="productCheck" role="status" class="text-sm text-zinc-600">{{ productCheck }}</p>
            </div>
        </form>
    </Card>

    <Card title="Accordion">
        <Accordion :items="faq" exclusive>
            <template #item-pagamenti>
                {{ tr('Card, bank transfer and') }} <Badge variant="cielo">PayPal</Badge>
            </template>
        </Accordion>
    </Card>

    <div class="grid gap-5 lg:grid-cols-2">
        <Card id="switch" title="Switch">
            <div class="flex flex-col gap-2">
                <FormSwitch v-model="notifications" :label="tr('Email notifications')" />
                <FormSwitch :model-value="true" :label="tr('System notices')" disabled />
                <FormSwitch :model-value="false" :label="tr('SMS notifications')" disabled />
            </div>
        </Card>
        <Card title="Checkbox">
            <div class="grid gap-4 text-sm">
                <label class="flex items-center gap-2"
                    ><FormCheckbox v-model="confirmed" /> {{ tr('Confirm the selection') }}</label
                >
                <label class="flex items-center gap-2"><FormCheckbox danger /> {{ tr('Delete the draft') }}</label>
                <label class="flex items-center gap-2 text-zinc-500"
                    ><FormCheckbox checked disabled /> {{ tr('Compulsory option') }}</label
                >
            </div>
        </Card>
    </div>
    <Card :title="tr('Input fields')">
        <div class="grid gap-5 sm:grid-cols-2 xl:grid-cols-3">
            <FormInput id="example-input" :label="tr('Name')" placeholder="Mario Rossi" />
            <FormInput
                id="example-input-invalid"
                label="Email"
                type="email"
                value="mario@"
                error="Inserisci un indirizzo email valido."
            />
            <FormInput id="example-input-disabled" :label="tr('Client code')" value="CL-001" disabled />
            <FormInput id="example-input-suffix" :label="tr('Discount')" suffix="%" inputmode="decimal" value="12,50" />
            <FormInput id="example-input-quantity" :label="tr('Minimum amount')" suffix="pz" type="number" value="10" />
        </div>
    </Card>

    <Card title="Select">
        <div class="grid gap-5 sm:grid-cols-2 xl:grid-cols-3">
            <FormSelect
                id="example-select"
                v-model="orderStatus"
                :label="tr('Order status')"
                :options="orderStatusOptions"
                :hint="`Selezione corrente · ${orderStatus}`"
            />
            <FormSelect
                id="example-select-disabled"
                model-value="Bozza"
                :label="tr('Order status (disabled)')"
                :options="orderStatusOptions"
                disabled
            />
        </div>
    </Card>

    <div class="grid gap-5 lg:grid-cols-2">
        <Card :title="tr('Multiple selection')">
            <FormMultiSelect
                id="demo-statuses"
                v-model="selectedStatuses"
                :label="tr('Order statuses')"
                :options="orderStatusOptions"
                :size="3"
                :hint="selectedStatuses.join(', ')"
                :error="selectedStatuses.length ? undefined : 'Seleziona almeno uno stato.'"
            />
        </Card>
        <Card :title="tr('Multi-line text')">
            <div class="grid gap-4">
                <FormTextarea
                    id="demo-notes"
                    v-model="notes"
                    :label="tr('Notes')"
                    :rows="3"
                    :hint="notes.length + ' / 100'"
                    :error="notes.length > 100 ? 'Usa al massimo 100 caratteri.' : undefined"
                />
                <FormTextarea
                    id="demo-disabled"
                    :label="tr('Notes archived')"
                    value="Ordine consegnato."
                    disabled
                    :rows="2"
                />
            </div>
        </Card>
        <Card title="Password" :description="tr('Just use test data.')">
            <div class="grid gap-4"><PasswordFields /></div>
        </Card>
        <Card :title="tr('File selection')" :description="tr('The file remains on the device.')">
            <FormFile :label="tr('Annex PDF')" accept="application/pdf" />
        </Card>
    </div>
    <Card :title="tr('Text editor')">
        <RichEditor
            id="demo-editor"
            v-model="description"
            :label="tr('Product Description')"
            rich
            :limit="2000"
            :rows="5"
        />
    </Card>
    <Card id="filtri" :title="tr('Filter actions')">
        <form
            class="grid gap-4"
            @submit.prevent="
                appliedCompleted = completedOnly;
                filteredOrders = completedOnly ? orders.filter((order) => order.status === 'Completato') : orders;
            "
        >
            <FilterActions
                :dirty="completedOnly !== appliedCompleted"
                v-model="filtersOpen"
                :count="Number(completedOnly)"
                reset-href="/admin/components#filtri"
            />
            <label v-show="filtersOpen" id="advanced-filters" class="flex items-center gap-2 text-sm"
                ><FormCheckbox v-model="completedOnly" /> {{ tr('Only completed orders') }}</label
            >
            <p aria-live="polite" class="text-sm">
                {{ tr('Orders found ·') }} {{ filteredOrders.length }} {{ tr('of [2]') }} {{ orders.length }}
            </p>
        </form>
    </Card>
    <div class="grid gap-5 lg:grid-cols-2">
        <Card
            :title="tr('Image selection')"
            :description="tr('The selection only updates the miniature test. The library is that of the store.')"
        >
            <ImageField v-model="productImage" :label="tr('Product image')" />
        </Card>
        <Card :title="tr('Product Miniature')" :description="tr('Switch to the thumbnail or select it to enlarge it.')">
            <div class="flex items-center gap-3 text-sm">
                <ProductThumbnail :src="previewUrl(productImage)" name="Prodotto di prova" /> {{ tr('Test product') }}
                <ProductThumbnail src="" name="Senza foto" /> {{ tr('Without photos') }}
            </div>
        </Card>
        <Card :title="tr('Color samples')">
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
        <Card :title="tr('Color Selector')">
            <div class="grid gap-4">
                <ColorChoices v-model="color" name="demo-color" :label="tr('Colour')" :values="colors" />
                <ColorChoices
                    model-value="2"
                    name="demo-fixed"
                    :label="tr('Color blocked')"
                    :values="colors"
                    disabled
                />
            </div>
        </Card>
    </div>
    <Card id="icone" :title="tr('Icons')">
        <FormInput
            id="icon-search"
            :value="iconSearch"
            @input="iconSearch = ($event.target as HTMLInputElement).value"
            type="search"
            :label="tr('Search by name')"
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
        <p v-if="!visibleIcons.length" class="text-sm">{{ tr('No icon found.') }}</p>
    </Card>
</template>
