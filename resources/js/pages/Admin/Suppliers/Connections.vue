<script setup lang="ts">
import { computed, ref, toRaw } from 'vue';
import { router } from '@inertiajs/vue3';
import Card from '../../../components/Card.vue';
import Button from '../../../components/Button.vue';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import labels from '../../../../translations/ui/suppliers.json';
const tr = useInterfaceLanguage(labels);
type Config = {
    api: string;
    portal: string;
    protocol: string;
    host: string;
    port: number;
    paths: Record<string, string>;
    sources: Record<string, string[]>;
};
export type SupplierCard = {
    id: string;
    name: string;
    revision: number;
    active: boolean;
    settings: { website: string; contact: string; phone: string; email: string; notes: string };
    config: Config;
    present: string[];
    checks: Record<string, { status: 'ok' | 'failed' | 'unavailable'; at: string }>;
};
const props = defineProps<{
    remoteSources: Record<string, { Endpoint: string; Keys: string[] | null }>;
    fileSources: Record<string, { Name: string }>;
    initialId: string;
    cards: SupplierCard[];
}>();
const defaults: Record<string, string> = {
    socim: 'https://b2b.socim.it/Web/views/web/webuplogin.jsf',
    camac: 'https://action-wear.com/customer/account/login/',
    innova: 'https://www.innovativewear.com/users/sign_in',
};
const stockURLs: Record<string, string> = {
    roly: 'https://www.roly.es/mvc/Download/Stock',
    stamina: 'https://stamina-shop.com/mvc/Download/StockStm',
};
function fresh(id = ''): SupplierCard {
    const endpoint = props.remoteSources[id]?.Endpoint ?? '';
    const ftp = /^(s?ftp):/.test(endpoint);
    return {
        id,
        name:
            props.fileSources[id]?.Name ??
            (id === 'camac'
                ? 'Camac'
                : id === 'innova'
                  ? 'Innovative Wear'
                  : id === 'roly'
                    ? 'Roly'
                    : id === 'stamina'
                      ? 'Stamina'
                      : ''),
        revision: 0,
        active: true,
        settings: { website: '', contact: '', phone: '', email: '', notes: '' },
        config: {
            api: Object.hasOwn(stockURLs, id) ? stockURLs[id] : ftp ? '' : endpoint,
            portal: defaults[id] ?? '',
            protocol: ftp ? (id === 'siggi' ? 'sftp' : 'ftp') : '',
            host: ftp ? new URL(endpoint).hostname : '',
            port: ftp ? (id === 'siggi' ? 22 : 21) : 0,
            paths: {},
            sources: {},
        },
        present: [],
        checks: {},
    };
}
function copy(card: SupplierCard) {
    const next = structuredClone(toRaw(card));
    next.config.paths ??= {};
    next.config.sources ??= {};
    return next;
}
const options = computed(() => [
    ...props.cards,
    ...['camac', 'innova', 'roly', 'stamina', ...Object.keys(props.fileSources)]
        .filter((id) => !props.cards.some((c) => c.id === id))
        .map((id) => fresh(id)),
    fresh(),
]);
const initial = props.cards.find((c) => c.id === props.initialId) ?? fresh(props.initialId);
const item = ref(copy(initial));
const preset = ref(true);
const portalURL = computed(() => (Object.hasOwn(defaults, item.value.id) ? defaults[item.value.id] : ''));

const innova = computed(() => item.value.id === 'innova');
const remote = computed(() => props.remoteSources[item.value.id]);
const gor = computed(() => Object.hasOwn(stockURLs, item.value.id));
const camac = computed(() => item.value.id === 'camac');
const cfg = computed(() => item.value.config);
const fileVersion = ref(0);
const busy = ref(false),
    error = ref(false),
    saved = ref(false),
    dirty = ref(false);
const secrets = ref<Record<string, string>>({}),
    remove = ref<string[]>([]);
function select(card: SupplierCard) {
    item.value = copy(card);
    preset.value = !!card.id;
    secrets.value = {};
    fileVersion.value++;
    remove.value = [];
    dirty.value = false;
    error.value = false;
    saved.value = false;
}
const names: Record<string, string> = {
    catalog: tr('supplier.Catalogue token'),
    stock: tr('supplier.Stock token'),
    prices: tr('supplier.access.price'),
    api_user: tr('supplier.access.user'),
    api_password: tr('supplier.access.password'),
    portal_user: tr('supplier.access.user'),
    portal_password: tr('supplier.access.password'),
    customer: tr('supplier.access.customer'),
    company: tr('supplier.access.company'),
    transfer_user: tr('supplier.access.user'),
    transfer_password: tr('supplier.access.password'),
    private_key: tr('supplier.access.key'),
    passphrase: tr('supplier.access.phrase'),
};
const fields = computed<Record<string, string[]>>((): Record<string, string[]> => {
    if (remote.value) {
        const channel = /^(s?ftp):/.test(remote.value.Endpoint) ? 'transfer' : 'api';
        const groups: Record<string, string[]> = { [channel]: remote.value.Keys ?? [] };
        if (item.value.id === 'promit') groups.api = [...groups.api, 'prices'];
        if (item.value.id === 'socim') groups.portal = ['portal_user', 'portal_password'];
        return groups;
    }
    if (gor.value) return { api: ['api_user', 'api_password'] };
    const groups: Record<string, string[]> = {};
    if (!innova.value)
        groups.api = camac.value ? ['catalog', 'stock'] : ['catalog', 'stock', 'prices', 'api_user', 'api_password'];
    groups.portal = ['portal_user', 'portal_password', 'customer', 'company'];
    if (!camac.value) groups.transfer = ['transfer_user', 'transfer_password', 'private_key', 'passphrase'];
    return groups;
});
const titles: Record<string, string> = {
    api: 'API',
    portal: tr('supplier.access.portal'),
    transfer: 'FTP / FTPS / SFTP',
    file: tr('supplier.access.file'),
    stock: tr('Stock'),
    prices: tr('Prices'),
};
const datasets: Record<string, string> = {
    catalog: tr('Catalogue'),
    stock: tr('Stock'),
    prices: tr('Prices'),
    images: tr('Images'),
    descriptions: tr('supplier.access.descriptions'),
    variants: tr('Variants'),
    pdf: 'PDF',
    arrivals: tr('supplier.access.arrivals'),
};
const available = computed(() => [
    'file',
    ...(cfg.value.api ? ['api'] : []),
    ...(cfg.value.portal ? ['portal'] : []),
    ...(cfg.value.protocol ? ['transfer'] : []),
]);
function removeSecret(k: string) {
    delete secrets.value[k];
    if (k === 'private_key') fileVersion.value++;
}
function protocol() {
    const c = cfg.value;
    c.port = c.protocol === 'sftp' ? 22 : c.protocol ? 21 : 0;
    if (!c.protocol) {
        c.host = '';
        c.paths = {};
    }
}
function updateSource(key: string, index: number, event: Event) {
    const list = cfg.value.sources[key] ?? [];
    list[index] = (event.target as HTMLSelectElement).value;
    cfg.value.sources[key] = list.filter(Boolean);
}
function checks(group: string) {
    if (remote.value) return ['basic', 'toptex'].includes(item.value.id) || !remote.value.Keys?.length ? [] : [group];
    if (gor.value) return ['api'];
    if (group === 'api') return camac.value ? ['api', 'stock'] : cfg.value.api ? ['api', 'stock', 'prices'] : [];
    if (group === 'portal') return cfg.value.portal && (camac.value || item.value.id === 'innova') ? ['portal'] : [];
    return (innova.value && cfg.value.protocol === 'ftp') || ['sftp', 'ftps'].includes(cfg.value.protocol)
        ? ['transfer']
        : [];
}
async function loadKey(event: Event) {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    delete secrets.value.private_key;
    if (!file) return;
    if (file.size === 0 || file.size > 32768) {
        input.value = '';
        error.value = true;
        return;
    }
    busy.value = true;
    try {
        secrets.value.private_key = await file.text();
    } catch {
        error.value = true;
        input.value = '';
    } finally {
        busy.value = false;
    }
}
function submit(channel = '') {
    if (busy.value) return;
    const { id, revision, active, name, settings, config } = item.value;
    if (
        !channel &&
        !revision &&
        preset.value === false &&
        (Object.hasOwn(stockURLs, id) || Object.hasOwn(defaults, id) || props.cards.some((c) => c.id === id))
    ) {
        error.value = true;
        return;
    }
    if (remote.value && !channel) {
        const fixed = fresh(id).config;
        config.api = fixed.api;
        config.protocol = fixed.protocol;
        config.host = fixed.host;
        config.port = fixed.port;
        config.paths = {};
        config.sources = {};
    }
    if (gor.value && !channel) {
        config.api = stockURLs[id];
        config.sources = {};
    }
    if (!channel)
        for (const k of Object.keys(config.sources))
            config.sources[k] = config.sources[k].filter((v) => available.value.includes(v));
    busy.value = true;
    saved.value = false;
    error.value = false;
    router.post(
        '/admin/suppliers/connections',
        channel
            ? { action: 'check', id, revision, channel }
            : {
                  action: 'save',
                  id,
                  revision,
                  active,
                  name,
                  settings,
                  config,
                  secrets: secrets.value,
                  remove: remove.value,
              },
        {
            preserveScroll: true,
            preserveState: true,
            onSuccess: () => {
                const c = props.cards.find((x) => x.id === id);
                if (c) {
                    select(c);
                    saved.value = !channel;
                } else error.value = true;
            },
            onError: () => {
                error.value = true;
            },
            onFinish: () => {
                busy.value = false;
                secrets.value = {};
                fileVersion.value++;
            },
        },
    );
}
</script>
<template>
    <div class="grid items-start gap-5 lg:grid-cols-[15rem_minmax(0,1fr)]">
        <aside class="grid gap-1 rounded-xl border border-zinc-200 bg-white p-2">
            <button
                v-for="c in options"
                :key="c.id"
                type="button"
                class="grid gap-1 rounded-lg px-3 py-3 text-left hover:bg-zinc-50"
                :class="(preset ? c.id === item.id : !c.id) ? 'bg-teal-50 text-teal-900' : ''"
                :disabled="busy"
                @click="select(c)"
            >
                <strong class="break-all">{{ c.name || '+ ' + tr('supplier.access.new') }}</strong>
                <small v-if="c.id"
                    >{{ c.id }} ·
                    {{ c.revision ? (c.active ? tr('Active') : tr('Suspended')) : tr('To set up') }}</small
                >
            </button>
        </aside>
        <form
            class="grid min-w-0 gap-4"
            autocomplete="off"
            @input="
                dirty = true;
                saved = false;
            "
            @submit.prevent="submit()"
        >
            <fieldset :disabled="busy" class="grid min-w-0 gap-4">
                <Card :title="item.name || tr('supplier.access.new')">
                    <p
                        v-if="!camac && !innova && !gor && !remote"
                        class="mb-4 rounded-lg bg-amber-50 p-3 text-amber-900"
                    >
                        {{ tr('supplier.access.innovaOther') }}
                    </p>
                    <div class="grid gap-4 sm:grid-cols-2">
                        <label
                            >{{ tr('supplier.access.code')
                            }}<input
                                v-model="item.id"
                                :disabled="preset"
                                required
                                pattern="[a-z][a-z0-9_\-]{1,39}"
                                maxlength="40"
                        /></label>
                        <label
                            >{{ tr('supplier.Supplier name') }}<input v-model="item.name" required maxlength="150"
                        /></label>
                        <label
                            >{{ tr('supplier.Contact person') }}<input v-model="item.settings.contact" maxlength="160"
                        /></label>
                        <label>{{ tr('Email') }}<input v-model="item.settings.email" type="email" /></label>
                        <label>{{ tr('Phone') }}<input v-model="item.settings.phone" maxlength="80" /></label>
                        <label
                            >{{ tr('supplier.access.website')
                            }}<input v-model="item.settings.website" type="url" placeholder="https://"
                        /></label>
                        <label class="sm:col-span-2"
                            >{{ tr('supplier.Internal notes')
                            }}<textarea v-model="item.settings.notes" maxlength="4096" rows="2" />
                        </label>
                        <label class="flex items-center gap-2"
                            ><input v-model="item.active" type="checkbox" />{{ tr('supplier.Active supplier') }}</label
                        >
                    </div></Card
                >
                <p class="text-zinc-600">{{ tr('supplier.access.hint') }}</p>
                <Card v-for="(keys, group) in fields" :key="group" :title="titles[group]">
                    <div class="grid gap-4 sm:grid-cols-2">
                        <template v-if="group === 'api'">
                            <p v-if="camac" class="sm:col-span-2">
                                action-wear.com · api.action-wear.com · {{ tr('supplier.Use catalogue token') }}
                            </p>
                            <label v-else class="sm:col-span-2"
                                >API URL<input
                                    v-model="cfg.api"
                                    :readonly="gor || !!remote"
                                    type="url"
                                    placeholder="https://"
                            /></label>
                        </template>
                        <template v-if="group === 'portal'">
                            <label
                                >URL<input
                                    v-model="cfg.portal"
                                    type="url"
                                    :readonly="!!portalURL && !!cfg.portal"
                                    placeholder="https://"
                            /></label>
                            <button
                                v-if="portalURL && !cfg.portal"
                                type="button"
                                class="text-left text-teal-800"
                                @click="
                                    cfg.portal = portalURL;
                                    dirty = true;
                                "
                            >
                                {{ portalURL }}
                            </button>
                            <a
                                v-else-if="cfg.portal && !dirty && item.revision"
                                class="self-end py-2 text-teal-800 underline"
                                :href="cfg.portal"
                                rel="noopener noreferrer"
                                target="_blank"
                                >{{ tr('supplier.access.open') }} ↗</a
                            >
                        </template>
                        <template v-if="group === 'transfer'">
                            <p v-if="remote" class="text-amber-900">
                                {{ remote.Endpoint }} {{ item.id === 'siggi' ? '' : tr('supplier.access.cleartext') }}
                            </p>
                            <template v-else-if="innova"
                                ><label
                                    >FTP<select
                                        v-model="cfg.protocol"
                                        @change="
                                            cfg.host = cfg.protocol ? 'ftp.innovaspa.it' : '';
                                            protocol();
                                        "
                                    >
                                        <option value="">—</option>
                                        <option value="ftp">ftp.innovaspa.it · 21</option>
                                    </select></label
                                >
                                <p v-if="cfg.protocol" class="text-amber-900">
                                    {{ tr('supplier.access.innovaFTP') }}
                                </p></template
                            >
                            <label v-else
                                >FTP / FTPS / SFTP<select v-model="cfg.protocol" @change="protocol">
                                    <option value="">—</option>
                                    <option v-for="p in ['sftp', 'ftps', 'ftp']" :key="p" :value="p">
                                        {{ p.toUpperCase() }}
                                    </option>
                                </select></label
                            >
                            <template v-if="cfg.protocol && !innova && !remote">
                                <label>Host<input v-model="cfg.host" required /></label
                                ><label
                                    >{{ tr('supplier.access.port')
                                    }}<input v-model.number="cfg.port" type="number" min="1" max="65535" required
                                /></label>
                                <p v-if="cfg.protocol === 'ftp'" class="text-amber-800">
                                    {{ tr('supplier.access.cleartext') }}
                                </p>
                                <label v-for="k in ['catalog', 'prices', 'stock', 'images']" :key="k"
                                    >{{ datasets[k] }}<input v-model="cfg.paths[k]" placeholder="/"
                                /></label>
                            </template>
                        </template>
                        <div
                            v-for="k in keys"
                            v-show="
                                item.present.includes(k) ||
                                group === 'api' ||
                                (group === 'portal'
                                    ? cfg.portal
                                    : cfg.protocol &&
                                      (cfg.protocol === 'sftp' || !['private_key', 'passphrase'].includes(k)))
                            "
                            :key="k"
                            class="grid gap-2"
                        >
                            <label
                                >{{ names[k]
                                }}<input
                                    v-if="k === 'private_key'"
                                    type="file"
                                    :key="fileVersion"
                                    :disabled="remove.includes(k)"
                                    @change="loadKey" />
                                <input
                                    v-else
                                    v-model="secrets[k]"
                                    type="password"
                                    :disabled="remove.includes(k)"
                                    autocomplete="new-password"
                                    :placeholder="item.present.includes(k) ? tr('Configured') : ''"
                                    maxlength="4096"
                            /></label>
                            <label v-if="item.present.includes(k)" class="flex items-center gap-2 text-xs"
                                ><input v-model="remove" type="checkbox" :value="k" @change="removeSecret(k)" />{{
                                    tr('Delete')
                                }}</label
                            >
                        </div>
                    </div>
                    <div
                        v-for="ch in checks(group)"
                        :key="ch"
                        class="mt-4 flex flex-wrap items-center gap-3 border-t border-zinc-100 pt-3"
                    >
                        <Button
                            type="button"
                            variant="secondary"
                            :disabled="!item.revision || dirty || busy"
                            @click="submit(ch)"
                            >{{ tr('Verify connection') }} · {{ titles[ch] }}</Button
                        >
                        <span
                            v-if="item.checks[ch]"
                            :class="item.checks[ch].status === 'ok' ? 'text-teal-800' : 'text-amber-800'"
                            >{{ tr(`supplier.access.${item.checks[ch].status}`) }} ·
                            {{ new Date(item.checks[ch].at).toLocaleString() }}</span
                        >
                    </div>
                </Card>
                <Card :title="tr('supplier.access.sources')">
                    <p v-if="camac">{{ tr('supplier.access.latest') }}</p>
                    <p v-else-if="item.id === 'toptex'">{{ tr('supplier.access.toptex') }}</p>
                    <p v-else-if="remote">{{ tr('supplier.access.autoFile') }}</p>
                    <p v-else-if="gor">{{ tr('supplier.access.gorFiles') }}</p>
                    <p v-else-if="innova">{{ tr('supplier.access.innovaFiles') }}</p>
                    <template v-else>
                        <div
                            v-for="(title, k) in datasets"
                            :key="k"
                            class="grid items-center gap-2 border-b border-zinc-100 py-2 sm:grid-cols-3"
                        >
                            <strong>{{ title }}</strong>
                            <label v-for="i in [0, 1]" :key="i"
                                >{{ i ? tr('supplier.access.extra') : tr('supplier.access.primary') }}
                                <select
                                    :value="cfg.sources[k]?.[i] ?? ''"
                                    :disabled="!!i && !cfg.sources[k]?.length"
                                    @change="updateSource(k, i, $event)"
                                >
                                    <option value="">—</option>
                                    <option
                                        v-for="v in available"
                                        :key="v"
                                        :value="v"
                                        :disabled="cfg.sources[k]?.[1 - i] === v"
                                    >
                                        {{ titles[v] }}
                                    </option>
                                </select></label
                            >
                        </div></template
                    >
                </Card>
            </fieldset>
            <div
                class="sticky bottom-2 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-zinc-200 bg-white p-3 shadow-sm"
                role="status"
            >
                <span v-if="error" class="text-red-700">{{ tr('supplier.access.problem') }}</span
                ><span v-else-if="saved" class="text-teal-800">{{ tr('supplier.access.saved') }}</span
                ><span v-else-if="dirty">{{ tr('supplier.access.saveFirst') }}</span>
                <Button type="submit" :disabled="busy">{{ tr('supplier.Save configuration') }}</Button>
            </div>
        </form>
    </div>
</template>
<style scoped>
@reference "../../../../css/app.css";
label:not(.flex) {
    @apply grid min-w-0 gap-1.5 font-medium;
}
input:not([type='checkbox']),
select,
textarea {
    @apply min-h-10 w-full min-w-0 rounded-lg border border-zinc-300 bg-white px-3 py-2 font-normal shadow-xs focus:outline-mare-600 disabled:bg-zinc-50;
}
input[type='checkbox'] {
    @apply size-4 accent-teal-700;
}
</style>
