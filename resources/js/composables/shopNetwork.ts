import type { Store } from './shopProvisioning';
import type { FleetRow } from './fleetDirectory';

export type Tone = 'error' | 'warning' | 'info';
export type Issue = { tone: Tone; text: string };
export type ShopEntry = {
    domain: string;
    name: string;
    node: string;
    status: string;
    tone: Tone | 'ok';
    email: string;
    plan: string;
    commercial: string;
    ends: string;
    modules: string[];
    issues: Issue[];
    local?: Store;
    remote?: FleetRow;
};
export type Backup = { kind: string; finished: string | null; verified: string | null };
type NodeLike = { id: string; name: string; online: boolean; status: string; alerts: string[]; backups?: Backup[] };

export function fleetStatus(row: Pick<FleetRow, 'moving' | 'stale' | 'storefront' | 'status'>) {
    if (row.moving) return 'Trasferimento';
    if (row.stale) return 'Da verificare';
    if (row.storefront === 'suspended') return 'Sospeso';
    if (row.storefront === 'maintenance') return 'Manutenzione';
    return (
        (
            {
                active: 'Attivo',
                setup: 'Da configurare',
                assisted: 'Assistenza',
                unavailable: 'Indisponibile',
            } as Record<string, string>
        )[row.status] || 'Da verificare'
    );
}

export const shopTabs = ['panoramica', 'negozi', 'infrastruttura', 'spazio', 'backup', 'attivita'] as const;
export type ShopTab = (typeof shopTabs)[number];
export type ShopView = { id: ShopTab; label: string; error?: boolean; disabled?: boolean };

const statuses: Record<Store['status'], string> = {
    setup: 'Da configurare',
    assisted: 'Da consegnare',
    active: 'Configurato',
    unavailable: 'Non disponibile',
};

export type ShopsView = { tab: ShopTab; shop: string; section: string; node: string };

export function readShopsUrl(url: string): ShopsView {
    const query = new URL(url, 'http://localhost').searchParams;
    const tab = query.get('tab') as ShopTab | null;
    const shop = query.get('negozio') ?? '';
    const node = shop ? '' : (query.get('nodo') ?? '');
    return {
        tab: shop ? 'negozi' : node ? 'infrastruttura' : tab && shopTabs.includes(tab) ? tab : 'panoramica',
        shop,
        section: (shop && query.get('sezione')) || 'generale',
        node,
    };
}

export function shopsUrl(path: string, view: ShopsView) {
    const query = new URLSearchParams();
    const shop = view.tab === 'negozi' ? view.shop : '';
    const node = view.tab === 'infrastruttura' ? view.node : '';
    if (node) query.set('nodo', node);
    else if (view.tab !== 'panoramica' && !shop) query.set('tab', view.tab);
    if (shop) query.set('negozio', shop);
    if (shop && view.section !== 'generale') query.set('sezione', view.section);
    const search = query.toString();
    return search ? path + '?' + search : path;
}

export function backupOutcome(backup: Backup): 'ok' | 'running' | 'error' {
    if (backup.kind === 'repository') return 'error';
    if (!backup.finished) return 'running';
    return backup.verified === backup.finished ? 'ok' : 'error';
}

function contractIssue(commercial: string): Issue[] {
    if (commercial === 'Scaduto') return [{ tone: 'error', text: 'Contratto scaduto' }];
    if (commercial === 'In scadenza') return [{ tone: 'warning', text: 'Contratto in scadenza' }];
    return [];
}

function storefrontIssue(storefront: string): Issue[] {
    if (storefront === 'suspended') return [{ tone: 'info', text: 'Vetrina sospesa' }];
    if (storefront === 'maintenance') return [{ tone: 'info', text: 'Vetrina in manutenzione' }];
    return [];
}

export function storeIssues(store: Store): Issue[] {
    if (store.removal) return [{ tone: 'warning', text: 'Eliminazione da completare' }];
    const issues: Issue[] = [];
    if (store.status === 'unavailable') issues.push({ tone: 'error', text: 'Negozio non disponibile' });
    if (store.database.failure) issues.push({ tone: 'error', text: 'Aggiornamento database non riuscito' });
    if (store.paypalPackageBlocked || store.paypalUnavailable)
        issues.push({ tone: 'error', text: 'PayPal non operativo' });
    if (store.stripePackageBlocked || store.stripeUnavailable)
        issues.push({ tone: 'error', text: 'Stripe non operativo' });
    issues.push(...contractIssue(store.commercial));
    if (store.planAnomaly) issues.push({ tone: 'warning', text: store.planAnomaly });
    if (store.overLimit) issues.push({ tone: 'warning', text: 'Limite contrattuale superato' });
    if (['active', 'assisted'].includes(store.status) && store.healthAt && !store.smtpReady)
        issues.push({ tone: 'warning', text: 'Invio email da configurare' });
    if (store.status === 'assisted') issues.push({ tone: 'info', text: 'Da consegnare al cliente' });
    if (store.status === 'setup') issues.push({ tone: 'info', text: 'In attesa del setup del cliente' });
    issues.push(...storefrontIssue(store.storefront));
    return issues;
}

export function rowIssues(row: FleetRow): Issue[] {
    const issues: Issue[] = [];
    if (row.moving) issues.push({ tone: 'info', text: 'Trasferimento in corso' });
    else if (row.stale) issues.push({ tone: 'warning', text: 'Dati del nodo non aggiornati' });
    if (row.status === 'unavailable') issues.push({ tone: 'error', text: 'Negozio non disponibile' });
    issues.push(...contractIssue(row.commercial));
    if (row.planAnomaly) issues.push({ tone: 'warning', text: row.planAnomaly });
    if (row.overLimit) issues.push({ tone: 'warning', text: 'Limite contrattuale superato' });
    if (row.space?.limit && row.space.used >= row.space.limit)
        issues.push({ tone: 'warning', text: 'Quota media esaurita' });
    if (row.status === 'assisted') issues.push({ tone: 'info', text: 'Assistenza in corso' });
    if (row.status === 'setup') issues.push({ tone: 'info', text: 'In attesa del setup del cliente' });
    issues.push(...storefrontIssue(row.storefront));
    return issues;
}

export function nodeIssues(node: NodeLike): Issue[] {
    if (!node.online) return [{ tone: 'error', text: node.name + ' irraggiungibile' }];
    const issues: Issue[] = node.alerts.map((alert) => ({ tone: 'warning' as const, text: node.name + ' · ' + alert }));
    if (node.status !== 'active') issues.push({ tone: 'info', text: node.name + ' in svuotamento' });
    if ((node.backups ?? []).some((backup) => backupOutcome(backup) === 'error'))
        issues.push({ tone: 'error', text: node.name + ' · backup programmato non riuscito' });
    return issues;
}

function worst(issues: Issue[]): ShopEntry['tone'] {
    for (const tone of ['error', 'warning', 'info'] as const)
        if (issues.some((issue) => issue.tone === tone)) return tone;
    return 'ok';
}

function fromStore(store: Store): ShopEntry {
    const issues = storeIssues(store);
    return {
        domain: store.domain,
        name: store.name,
        node: store.nodeId,
        status: store.removal ? 'Eliminazione in sospeso' : statuses[store.status],
        tone: worst(issues),
        email: store.email,
        plan: store.contract.plan,
        commercial: store.commercial,
        ends: store.contract.ends,
        modules: store.modules,
        issues,
        local: store,
    };
}

function fromRow(row: FleetRow, local?: Store): ShopEntry {
    if (local) return { ...fromStore(local), node: row.node, remote: row };
    const issues = rowIssues(row);
    return {
        domain: row.domain,
        name: row.name || row.domain,
        node: row.node,
        status: fleetStatus(row),
        tone: worst(issues),
        email: row.email,
        plan: row.contract.plan,
        commercial: row.commercial,
        ends: row.contract.ends,
        modules: row.modules ?? [],
        issues,
        remote: row,
    };
}

export function shopEntries(stores: Store[], rows: FleetRow[]): ShopEntry[] {
    const local = new Map(stores.map((store) => [store.domain, store]));
    const entries = rows.map((row) => fromRow(row, row.node === 'local' ? local.get(row.domain) : undefined));
    const listed = new Set(entries.map((entry) => entry.domain));
    return [...stores.filter((store) => !listed.has(store.domain)).map(fromStore), ...entries];
}

export function planVersion(entry: ShopEntry) {
    const sub = (entry.remote ?? entry.local)?.contract.subscription;
    return sub ? 'revision:' + sub.offer.planId + ':' + sub.offer.revision : '';
}

export function filterEntries(entries: ShopEntry[], filter: string, search: string, labels: Record<string, string>) {
    const needle = search.trim().toLowerCase();
    return entries.filter((entry) => {
        const source = entry.remote ?? entry.local;
        if (filter === 'trial' && !source?.contract.trial) return false;
        if (filter === 'renewal' && !source?.contract.pending) return false;
        if (filter === 'excess' && !source?.overLimit) return false;
        if (filter === 'anomaly' && !source?.planAnomaly && !entry.remote?.stale) return false;
        if (filter.startsWith('revision:') && planVersion(entry) !== filter) return false;
        if (filter === 'attention' && !entry.issues.some((issue) => issue.tone !== 'info')) return false;
        if (filter === 'errors' && entry.tone !== 'error') return false;
        if (filter === 'due' && !['Scaduto', 'In scadenza'].includes(entry.commercial)) return false;
        if (filter.startsWith('status:') && entry.status !== filter.slice(7)) return false;
        return [
            entry.domain,
            entry.name,
            entry.email,
            entry.plan,
            entry.commercial,
            entry.ends,
            ...entry.modules.map((id) => labels[id] ?? id),
            ...entry.issues.map((issue) => issue.text),
        ]
            .join(' ')
            .toLowerCase()
            .includes(needle);
    });
}

export function groupByNode(entries: ShopEntry[], nodes: { id: string; name: string }[]) {
    const groups = nodes.map((node) => ({ id: node.id, name: node.name, known: true, entries: [] as ShopEntry[] }));
    for (const entry of entries) {
        const id = entry.node || 'local';
        let group = groups.find((item) => item.id === id);
        if (!group) {
            group = { id, name: id === 'local' ? 'Nodo locale' : id, known: false, entries: [] };
            groups.push(group);
        }
        group.entries.push(entry);
    }
    return groups;
}

export function overdueFullBackups(domains: string[], reports: (Backup & { domain: string })[], now = Date.now()) {
    if (!reports?.length) return [];
    const current = new Set(
        reports
            .filter((b) => b.kind === 'full' && b.verified && Date.parse(b.verified) >= now - 26 * 3600000)
            .map((b) => b.domain),
    );
    return (domains ?? []).filter((domain) => !current.has(domain));
}

export function latestBackup(backups: (Backup & { domain: string })[], domain: string) {
    return backups
        .filter((backup) => backup.domain === domain && backup.finished && backupOutcome(backup) === 'ok')
        .reduce<string>((last, { finished }) => (finished && finished > last ? finished : last), '');
}
