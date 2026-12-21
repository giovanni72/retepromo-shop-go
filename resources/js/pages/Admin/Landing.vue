<script setup lang="ts">
import { Head, router, usePage } from '@inertiajs/vue3';
import { computed, onMounted, onUnmounted, ref } from 'vue';
import PageHeader from '../../components/PageHeader.vue';
import Button from '../../components/Button.vue';
import FormSwitch from '../../components/FormSwitch.vue';

type Content = {
    text: Record<string, string>;
    sections: { id: string; label: string; visible: boolean }[];
    faq: { question: string; answer: string }[];
    prices: number[];
    photo: string;
};
const props = defineProps<{
    landing: { draft: Content; published: Content; revision: number; publishedAt: string | null };
    original: Content;
}>();
const page = usePage();
const groups = [
    {
        id: 'hero',
        name: 'Apertura',
        fields: ['eyebrow', 'first', 'highlight', 'last', 'intro', 'cta', 'example', 'caption', 'subcaption', 'alt'],
    },
    { id: 'sections', name: 'Menu e sezioni', fields: [] },
    {
        id: 'piattaforma',
        name: 'Piattaforma',
        fields: ['platformLabel', 'platformTitle', 'step1', 'body1', 'step2', 'body2', 'step3', 'body3'],
    },
    {
        id: 'configuratore',
        name: 'Configuratore',
        fields: ['calcLabel', 'calcTitle', 'calcIntro', 'calcNote', 'sample', 'sampleNote'],
    },
    {
        id: 'piani',
        name: 'Piani e moduli',
        fields: [
            'plansLabel',
            'plansTitle',
            'plansBody',
            'proposal',
            'baseTitle',
            'baseBody',
            'modulesTitle',
            'modulesBody',
        ],
    },
    { id: 'faq', name: 'FAQ', fields: ['faqLabel', 'faqTitle'] },
    { id: 'demo', name: 'Contatti', fields: ['demoTitle', 'demoBody', 'contact', 'email'] },
    { id: 'seo', name: 'SEO e social', fields: ['title', 'description', 'socialTitle', 'socialDescription'] },
];
const labels: Record<string, string> = {
    eyebrow: 'Sopratitolo',
    first: 'Titolo · prima riga',
    highlight: 'Riga evidenziata',
    last: 'Ultima riga',
    intro: 'Presentazione',
    cta: 'Pulsante demo',
    example: 'Link al simulatore',
    caption: 'Didascalia foto',
    subcaption: 'Seconda riga',
    alt: 'Testo alternativo della foto',
    platformLabel: 'Sopratitolo',
    platformTitle: 'Titolo',
    step1: 'Passaggio 1',
    body1: 'Descrizione 1',
    step2: 'Passaggio 2',
    body2: 'Descrizione 2',
    step3: 'Passaggio 3',
    body3: 'Descrizione 3',
    calcLabel: 'Sopratitolo',
    calcTitle: 'Titolo',
    calcIntro: 'Presentazione',
    calcNote: 'Nota sui prezzi dimostrativi',
    sample: 'Prodotto di esempio',
    sampleNote: 'Dettagli e IVA',
    plansLabel: 'Sopratitolo',
    plansTitle: 'Titolo',
    plansBody: 'Presentazione',
    proposal: 'Link ai contatti',
    baseTitle: 'Offerta base',
    baseBody: 'Descrizione del negozio',
    modulesTitle: 'Moduli',
    modulesBody: 'Descrizione dei moduli',
    faqLabel: 'Sopratitolo',
    faqTitle: 'Titolo',
    demoTitle: 'Titolo',
    demoBody: 'Invito alla demo',
    contact: 'Pulsante email',
    email: 'Email commerciale',
    title: 'Titolo nei risultati di ricerca',
    description: 'Descrizione per i motori di ricerca',
    socialTitle: 'Titolo social',
    socialDescription: 'Descrizione social',
};
const costs = [
    'Prezzo unitario · 50 pezzi',
    'Prezzo unitario · 100 pezzi',
    'Prezzo unitario · 250 pezzi',
    'Stampa per colore e pezzo',
    'Impianto per colore',
];
const active = ref(groups[0]!);
const copy = (c: Content): Content => JSON.parse(JSON.stringify(c));
const draft = ref(copy(props.landing.draft));
const live = ref(copy(props.landing.published));
const revision = ref(props.landing.revision);
const saved = ref(JSON.stringify(draft.value));
const dirty = computed(() => saved.value !== JSON.stringify(draft.value));
const unpublished = computed(() => JSON.stringify(live.value) !== JSON.stringify(draft.value));
const busy = ref(false);
const notice = ref('');
const error = ref('');
const preview = ref('');
const modal = ref<HTMLDialogElement>();
const mobile = ref(false);
const photo = computed(() =>
    draft.value.photo
        ? 'data:image/jpeg;base64,' + draft.value.photo
        : page.props.centralSite + 'retepromo/gadget.webp',
);
let removeGuard: (() => void) | undefined;
function beforeLeave(e: BeforeUnloadEvent) {
    if (dirty.value) {
        e.preventDefault();
        e.returnValue = true;
    }
}
onMounted(() => {
    window.addEventListener('beforeunload', beforeLeave);
    removeGuard = router.on('before', () => !dirty.value || window.confirm('Uscire senza salvare le modifiche?'));
});
onUnmounted(() => {
    removeGuard?.();
    window.removeEventListener('beforeunload', beforeLeave);
});
function move<T>(list: T[], index: number, delta: number) {
    const item = list[index];
    if (item && index + delta >= 0 && index + delta < list.length) {
        list.splice(index, 1);
        list.splice(index + delta, 0, item);
    }
}
function restore(content: Content) {
    if (window.confirm('Sostituire il contenuto nell’editor? La pagina pubblica rimarrà invariata.')) {
        draft.value = copy(content);
        error.value = '';
        notice.value = 'Contenuto caricato nell’editor.';
    }
}
async function upload(e: Event) {
    const input = e.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    busy.value = true;
    error.value = '';
    notice.value = '';
    try {
        if (!['image/jpeg', 'image/webp', 'image/png'].includes(file.type) || file.size > 10000000) throw new Error();
        const img = await createImageBitmap(file);
        const canvas = document.createElement('canvas');
        const scale = Math.min(1, 1400 / Math.max(img.width, img.height));
        canvas.width = Math.round(img.width * scale);
        canvas.height = Math.round(img.height * scale);
        const ctx = canvas.getContext('2d')!;
        ctx.fillStyle = 'white';
        ctx.fillRect(0, 0, canvas.width, canvas.height);
        ctx.drawImage(img, 0, 0, canvas.width, canvas.height);
        img.close();
        for (const quality of [0.86, 0.72, 0.56, 0.4]) {
            const data = canvas.toDataURL('image/jpeg', quality).split(',')[1];
            if (data && data.length <= 640000) {
                draft.value.photo = data;
                return;
            }
        }
        throw new Error();
    } catch {
        error.value = 'Scegli una foto JPEG, PNG o WebP più piccola, fino a 10 MB.';
    } finally {
        busy.value = false;
    }
}
function setCost(i: number, event: Event) {
    const input = event.target as HTMLInputElement;
    draft.value.prices[i] = input.validity.valid ? Math.round(input.valueAsNumber * 100) : -1;
}
async function submit(action: 'draft' | 'publish' | 'preview') {
    if (action === 'publish' && !window.confirm('Pubblicare le modifiche sul sito RetePromo?')) return;
    notice.value = '';
    error.value = '';
    busy.value = true;
    try {
        const res = await fetch('/admin/landing', {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json',
                Accept: 'application/json',
                'X-CSRF-TOKEN': page.props.adminCsrfToken ?? '',
            },
            body: JSON.stringify({ action, revision: revision.value, content: draft.value }),
        });
        if (!res.headers.get('content-type')?.includes('application/json')) throw new Error();
        const data = await res.json();
        if (!res.ok) {
            error.value =
                ([409, 422].includes(res.status) && data.message) ||
                'Operazione non riuscita. Controlla la sessione e i campi.';
            return;
        }
        if (action === 'preview') {
            preview.value = data.html;
            modal.value?.showModal();
            return;
        }
        revision.value = data.revision;
        saved.value = JSON.stringify(draft.value);
        if (action === 'publish') live.value = copy(draft.value);
        notice.value = action === 'publish' ? 'Pagina pubblicata.' : 'Bozza salvata. Il sito pubblico non è cambiato.';
    } catch {
        error.value = 'Operazione non confermata. Verifica la connessione e la sessione.';
    } finally {
        busy.value = false;
    }
}
</script>

<template>
    <Head title="Sito RetePromo" />
    <PageHeader
        title="Sito RetePromo"
        description="Modifica la landing pubblica e controlla l’anteprima prima di pubblicare."
    />
    <div
        class="sticky top-16 z-10 my-5 flex flex-wrap items-center gap-2 rounded-xl border border-zinc-200 bg-white p-3 shadow-sm"
    >
        <div class="mr-auto px-2 text-sm">
            <strong>{{ dirty ? 'Modifiche da salvare' : unpublished ? 'Bozza salvata' : 'In linea' }}</strong> · rev.
            {{ revision }}
            <a
                :href="page.props.centralSite"
                target="_blank"
                rel="noopener noreferrer"
                class="ml-3 text-mare-800 underline"
                >Visita il sito ↗</a
            >
        </div>
        <Button variant="secondary" :disabled="busy" @click="submit('preview')">Anteprima</Button>
        <Button variant="secondary" :disabled="busy || !dirty" @click="submit('draft')">Salva bozza</Button>
        <Button :disabled="busy || !unpublished" @click="submit('publish')">Pubblica</Button>
        <p
            v-if="error || (notice && !dirty)"
            role="status"
            class="w-full px-2 text-sm"
            :class="error ? 'text-red-700' : 'text-mare-800'"
        >
            {{ error || notice }}
        </p>
    </div>
    <div class="grid items-start gap-5 lg:grid-cols-[14rem_minmax(0,1fr)]">
        <nav
            aria-label="Contenuti del sito"
            class="flex flex-wrap gap-1 rounded-xl border border-zinc-200 bg-white p-2 lg:flex-col"
        >
            <button
                v-for="group in groups"
                :key="group.id"
                type="button"
                class="rounded-lg px-3 py-2 text-left text-sm font-medium hover:bg-zinc-100"
                :aria-pressed="active.id === group.id"
                :class="active.id === group.id ? 'bg-mare-50 text-mare-800' : 'text-zinc-700'"
                @click="active = group"
            >
                {{ group.name }}
            </button>
        </nav>
        <fieldset :disabled="busy" class="grid min-w-0 gap-5 rounded-xl border border-zinc-200 bg-white p-5 sm:p-7">
            <h2 class="text-xl font-semibold">{{ active.name }}</h2>
            <div v-if="active.id === 'hero'" class="flex flex-wrap items-center gap-5">
                <img :src="photo" :alt="draft.text.alt" class="size-32 rounded-xl object-cover" />
                <div class="grid min-w-0 gap-2 text-sm">
                    <label class="font-medium"
                        >Foto di apertura<input
                            class="mt-2 block w-full max-w-64 text-xs file:mr-2 file:rounded-lg file:bg-zinc-100 file:p-2"
                            type="file"
                            accept="image/jpeg,image/png,image/webp"
                            @change="upload"
                    /></label>
                    <span class="text-xs text-zinc-500">JPEG, PNG o WebP · massimo 10 MB</span>
                    <Button v-if="draft.photo" size="sm" variant="text" @click="draft.photo = ''"
                        >Usa la foto originale</Button
                    >
                </div>
            </div>
            <div class="grid gap-4 sm:grid-cols-2" v-if="active.fields.length">
                <label
                    v-for="key in active.fields"
                    :key="key"
                    class="grid min-w-0 gap-1.5 text-sm font-medium"
                    :class="/intro|body|description|calcNote|alt/i.test(key) ? 'sm:col-span-2' : ''"
                    >{{ labels[key] }}
                    <textarea
                        v-if="/intro|body|description|calcNote/i.test(key)"
                        v-model="draft.text[key]"
                        class="form-field min-w-0"
                        rows="3"
                        maxlength="1000"
                    />
                    <input
                        v-else
                        v-model="draft.text[key]"
                        class="form-field min-w-0"
                        :type="key === 'email' ? 'email' : 'text'"
                        maxlength="1000"
                    />
                </label>
            </div>
            <template v-if="active.id === 'sections'">
                <p class="text-sm text-zinc-600">
                    L’ordine del menu segue quello delle sezioni. Apertura e contatti restano sempre visibili.
                </p>
                <div
                    v-for="(s, i) in draft.sections"
                    :key="s.id"
                    class="flex flex-wrap items-end gap-3 border-t border-zinc-200 pt-4"
                >
                    <label class="grid grow gap-1 text-sm font-medium"
                        >{{ groups.find((g) => g.id === s.id)?.name }} · voce del menu<input
                            class="form-field min-w-0"
                            v-model="s.label"
                            maxlength="30"
                    /></label>
                    <FormSwitch label="Visibile" v-model="s.visible" />
                    <Button
                        variant="secondary"
                        :disabled="i === 0"
                        :aria-label="'Sposta su ' + s.label"
                        @click="move(draft.sections, i, -1)"
                        >↑</Button
                    >
                    <Button
                        variant="secondary"
                        :disabled="i === draft.sections.length - 1"
                        :aria-label="'Sposta giù ' + s.label"
                        @click="move(draft.sections, i, 1)"
                        >↓</Button
                    >
                </div></template
            >
            <template v-if="active.id === 'configuratore'">
                <h3 class="font-semibold">Simulatore · importi dimostrativi in euro</h3>
                <div class="grid gap-4 sm:grid-cols-2">
                    <label class="grid min-w-0 gap-1 text-sm" v-for="(label, i) in costs" :key="label"
                        >{{ label
                        }}<input
                            type="number"
                            min="0"
                            max="10000"
                            required
                            step="0.01"
                            class="form-field min-w-0"
                            :value="draft.prices[i]! / 100"
                            @change="setCost(i, $event)"
                    /></label></div
            ></template>
            <template v-if="active.id === 'faq'">
                <div v-for="(item, i) in draft.faq" :key="i" class="grid gap-3 border-t border-zinc-200 pt-4">
                    <label class="grid min-w-0 gap-1 text-sm"
                        >Domanda {{ i + 1 }}<input v-model="item.question" class="form-field min-w-0" maxlength="200"
                    /></label>
                    <label class="grid min-w-0 gap-1 text-sm"
                        >Risposta<textarea v-model="item.answer" class="form-field min-w-0" rows="3" maxlength="1500" />
                    </label>
                    <div class="flex gap-2">
                        <Button
                            variant="secondary"
                            size="sm"
                            :disabled="i === 0"
                            aria-label="Sposta domanda su"
                            @click="move(draft.faq, i, -1)"
                            >↑</Button
                        ><Button
                            variant="secondary"
                            size="sm"
                            :disabled="i === draft.faq.length - 1"
                            aria-label="Sposta domanda giù"
                            @click="move(draft.faq, i, 1)"
                            >↓</Button
                        ><Button variant="danger-text" size="sm" @click="draft.faq.splice(i, 1)">Rimuovi</Button>
                    </div>
                </div>
                <Button
                    variant="secondary"
                    :disabled="draft.faq.length >= 30"
                    @click="draft.faq.push({ question: '', answer: '' })"
                    >Aggiungi domanda</Button
                >
            </template>
            <div class="flex flex-wrap gap-3 border-t border-zinc-200 pt-4">
                <Button variant="text" size="sm" @click="restore(live)">Riprendi versione pubblicata</Button
                ><Button variant="text" size="sm" @click="restore(original)">Carica contenuti iniziali</Button>
            </div>
        </fieldset>
    </div>
    <dialog
        ref="modal"
        aria-label="Anteprima landing"
        class="m-auto h-[92dvh] w-[96vw] max-w-none rounded-xl bg-zinc-100 backdrop:bg-black/50"
        @close="preview = ''"
    >
        <div class="flex h-16 items-center gap-3 bg-white px-4">
            <strong class="mr-auto">Anteprima</strong
            ><Button size="sm" variant="secondary" @click="mobile = !mobile">{{ mobile ? 'Desktop' : 'Mobile' }}</Button
            ><Button size="sm" @click="modal?.close()">Chiudi</Button>
        </div>
        <iframe
            v-if="preview"
            title="Sito in anteprima"
            sandbox="allow-scripts"
            :srcdoc="preview"
            class="mx-auto h-[calc(100%-4rem)] w-full bg-white"
            :class="mobile ? 'max-w-[390px]' : ''"
        />
    </dialog>
</template>
