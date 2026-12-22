<script setup lang="ts">
import { useGuideLanguage } from '../../composables/guideLanguage';
const guideText = useGuideLanguage();
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { Head } from '@inertiajs/vue3';
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue';
import Icon from '../../components/Icon.vue';
import { chapters as sourceChapters } from './shopGuide';
const chapters = computed(() => guideText(sourceChapters));

const tr = useInterfaceLanguage(messagesIT);
const query = ref('');
const active = ref('');
const expanded = ref<string[]>([]);
const normalize = (text: string) => text.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
const results = computed(() => {
    const words = normalize(query.value.trim()).split(/\s+/);
    return chapters.value
        .map((c) => ({
            ...c,
            topics: c.topics.filter((t) => {
                const content = normalize([c.title, t.title, ...t.steps, t.note, t.example].join(' '));
                return words.every((w) => content.includes(w));
            }),
        }))
        .filter((c) => c.topics.length);
});
const ids = computed(() => results.value.flatMap((c) => c.topics.map((t) => t.id)));
const allOpen = computed(() => ids.value.every((id) => expanded.value.includes(id)));
function toggle(id: string) {
    expanded.value = expanded.value.includes(id) ? expanded.value.filter((i) => i !== id) : [...expanded.value, id];
}
async function jump() {
    const id = window.location.hash.slice(1);
    const chapter = chapters.value.find((c) => c.id === id || c.topics.some((t) => t.id === id));
    active.value = chapter?.id ?? '';
    if (!chapter) return;
    query.value = '';
    const topic = chapter.topics.find((t) => t.id === id) ?? chapter.topics[0];
    if (topic && !expanded.value.includes(topic.id)) toggle(topic.id);
    await nextTick();
    const target = document.getElementById(id);
    target?.focus({ preventScroll: true });
    target?.scrollIntoView();
}
function navigate(id: string) {
    if (window.location.hash === '#' + id) void jump();
    else window.location.hash = id;
}
onMounted(() => {
    window.addEventListener('hashchange', jump);
    void jump();
});
onUnmounted(() => window.removeEventListener('hashchange', jump));
</script>
<template>
    <Head :title="tr('SaaS Guide · Store management')" />
    <main class="min-h-screen bg-[#f6f7f5] pb-24 text-zinc-900">
        <header class="bg-[#103c40] text-white">
            <div class="mx-auto max-w-6xl px-5 py-9 sm:px-10 sm:py-12">
                <div class="flex items-center gap-2 text-xs font-semibold tracking-widest text-teal-200 uppercase">
                    <Icon name="book-open" /> {{ tr('RetePromo · Operating Manual') }}
                </div>
                <h1 class="mt-5 text-4xl font-semibold tracking-tight sm:text-5xl">{{ tr('SaaS Guide') }}</h1>
                <p class="mt-3 text-teal-50">{{ tr('Management of shops, nodes and infrastructure') }}</p>
                <div
                    class="mt-7 flex max-w-2xl items-center gap-3 rounded-xl bg-white px-4 text-zinc-800 focus-within:ring-4 focus-within:ring-teal-300"
                >
                    <Icon name="search" /><input
                        v-model="query"
                        type="search"
                        :aria-label="tr('Search the guide')"
                        :placeholder="tr('Search for a procedure, command or error…')"
                        class="min-w-0 flex-1 bg-transparent py-4 outline-none"
                    />
                </div>
                <div class="mt-4 flex flex-wrap gap-x-5 gap-y-2 text-sm text-teal-100">
                    <a
                        v-for="link in [
                            { id: 'creazione', title: 'Creare un negozio' },
                            { id: 'server', title: 'Preparare un VPS' },
                            { id: 'agente', title: 'Aggiungere un nodo' },
                            { id: 'trasferimento', title: 'Trasferire un negozio' },
                        ]"
                        :key="link.id"
                        :href="'#' + link.id"
                        class="underline underline-offset-4 hover:text-white"
                        @click.prevent="navigate(link.id)"
                        >{{ guideText(link.title) }}</a
                    >
                </div>
            </div>
        </header>
        <div
            class="mx-auto grid max-w-6xl items-start gap-8 px-5 pt-9 sm:px-10 lg:grid-cols-[16rem_minmax(0,1fr)] lg:gap-14"
        >
            <nav :aria-label="tr('Index of chapters')" class="lg:sticky lg:top-6">
                <h2 class="mb-3 text-xs font-bold tracking-widest text-zinc-500 uppercase">
                    {{ tr('Index of chapters') }}
                </h2>
                <a
                    v-for="(chapter, i) in chapters"
                    :key="chapter.id"
                    :href="'#' + chapter.id"
                    :aria-current="active === chapter.id ? 'location' : undefined"
                    class="flex gap-3 rounded-lg px-3 py-2.5 text-sm font-medium hover:bg-white aria-current:bg-teal-100 aria-current:text-teal-950"
                    @click.prevent="navigate(chapter.id)"
                    ><span class="font-mono text-teal-700">0{{ i + 1 }}</span>{{ chapter.title }}</a
                >
                <a href="#" class="mt-4 block border-t border-zinc-200 pt-4 text-sm text-teal-800">{{
                    tr('↑ Back to search')
                }}</a>
            </nav>
            <div class="min-w-0">
                <div class="mb-6 flex items-center justify-between gap-2 text-sm">
                    <span role="status" class="text-zinc-600"
                        >{{ results.length }} {{ tr('Chapters ·') }} {{ ids.length }}
                        {{ ids.length === 1 ? 'argomento' : 'argomenti' }}</span
                    >
                    <button
                        v-if="ids.length"
                        class="cursor-pointer font-semibold text-teal-800 hover:underline"
                        @click="expanded = allOpen ? [] : ids"
                    >
                        {{ allOpen ? tr('Close it all') : tr('Expand everything') }}
                    </button>
                </div>
                <div v-if="!ids.length" class="rounded-xl bg-white p-6">
                    {{ tr('No results. Try less words.') }}
                    <button class="cursor-pointer text-teal-800 underline" @click="query = ''">
                        {{ tr('Azzera research') }}
                    </button>
                </div>
                <section
                    v-for="chapter in results"
                    :id="chapter.id"
                    :key="chapter.id"
                    tabindex="-1"
                    class="mb-12 scroll-mt-6 outline-none"
                >
                    <h2 class="text-2xl font-semibold tracking-tight">{{ chapter.title }}</h2>
                    <p class="mt-2 mb-5 text-sm leading-6 text-zinc-600">{{ chapter.intro }}</p>
                    <div class="divide-y divide-zinc-200 overflow-hidden rounded-xl border border-zinc-200 bg-white">
                        <article
                            v-for="topic in chapter.topics"
                            :id="topic.id"
                            :key="topic.id"
                            tabindex="-1"
                            class="scroll-mt-6 outline-none"
                        >
                            <h3>
                                <button
                                    class="flex w-full cursor-pointer items-center justify-between gap-4 px-5 py-5 text-left font-semibold hover:bg-teal-50 focus-visible:outline-offset-[-3px] aria-expanded:text-teal-800"
                                    :aria-expanded="expanded.includes(topic.id)"
                                    :aria-controls="'steps-' + topic.id"
                                    @click="toggle(topic.id)"
                                >
                                    {{ topic.title
                                    }}<Icon
                                        name="chevron-down"
                                        class="shrink-0"
                                        :class="{ 'rotate-180': expanded.includes(topic.id) }"
                                    />
                                </button>
                            </h3>
                            <div
                                v-show="expanded.includes(topic.id)"
                                :id="'steps-' + topic.id"
                                class="px-5 pb-6 leading-7 wrap-anywhere text-zinc-700"
                            >
                                <ol class="list-decimal space-y-3 pl-6 marker:font-semibold marker:text-teal-700">
                                    <li v-for="step in topic.steps" :key="step" class="pl-1">{{ step }}</li>
                                </ol>
                                <pre
                                    v-if="topic.example"
                                    class="mt-5 overflow-auto rounded-lg bg-[#123338] p-4 text-sm leading-6 text-teal-50"
                                ><code>{{topic.example}}</code></pre>
                                <p
                                    v-if="topic.note"
                                    class="mt-5 rounded-lg border-l-4 border-amber-500 bg-amber-50 p-4 text-sm leading-6 text-amber-950"
                                >
                                    {{ topic.note }}
                                </p>
                                <a
                                    :href="'#' + topic.id"
                                    class="mt-5 inline-block text-sm font-medium text-teal-800 underline underline-offset-4"
                                    @click.prevent="navigate(topic.id)"
                                    >{{ tr('Direct links to the topic') }}</a
                                >
                            </div>
                        </article>
                    </div>
                </section>
            </div>
        </div>
    </main>
</template>
