<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import type { Issue } from '../../composables/shopNetwork';
import Icon from '../Icon.vue';

const tr = useInterfaceLanguage(messagesIT);
defineProps<{ name: string; domain: string; url?: string; issues: Issue[] }>();
const tones = { error: 'text-red-700', warning: 'text-amber-800', info: 'text-mare-800' };
</script>

<template>
    <header class="flex flex-wrap items-center gap-x-4 gap-y-2 border-b border-zinc-300 px-4 py-3">
        <div class="min-w-0 grow basis-64">
            <div class="flex flex-wrap items-baseline gap-x-3">
                <h2 class="text-base font-semibold break-words text-zinc-950">{{ name || domain }}</h2>
                <a
                    v-if="url"
                    :href="url"
                    target="_blank"
                    rel="noreferrer"
                    class="inline-flex items-center gap-1 font-mono text-[13px] break-all text-mare-800 hover:underline"
                    >{{ domain }} <Icon name="external" size="sm"
                /></a>
                <span v-else class="font-mono text-[13px] break-all text-zinc-600">{{ domain }}</span>
            </div>
            <p v-if="!issues.length" class="text-green-800">{{ tr('No problem') }}</p>
            <p v-for="issue in issues" v-else :key="issue.text" :class="tones[issue.tone]">{{ issue.text }}</p>
        </div>
        <div class="flex flex-wrap items-center gap-2"><slot /></div>
    </header>
</template>
