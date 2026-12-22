<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { nextTick, onMounted, ref, watch } from 'vue';
import { clearLog, consoleLog, restoreLog } from '../../composables/shopConsole';
import Button from '../Button.vue';

const tr = useInterfaceLanguage(messagesIT);
const box = ref<HTMLElement>();
const tones = { ok: 'text-green-800', info: 'text-mare-800', error: 'text-red-700' };
const names = { ok: 'ok', info: 'info', error: 'errore' };

onMounted(restoreLog);
watch(consoleLog, async () => {
    await nextTick();
    if (box.value) box.value.scrollTop = box.value.scrollHeight;
});
</script>

<template>
    <section class="border-t border-zinc-300 bg-zinc-50" aria-labelledby="shop-console-log">
        <div class="flex items-center justify-between gap-3 px-4 pt-2">
            <h2 id="shop-console-log" class="font-semibold text-zinc-900">Output</h2>
            <Button v-if="consoleLog.length" variant="text" size="sm" @click="clearLog">{{ tr('Clear') }}</Button>
        </div>
        <div
            ref="box"
            role="log"
            tabindex="0"
            aria-labelledby="shop-console-log"
            class="h-24 overflow-y-auto px-4 pt-1 pb-2 font-mono text-xs leading-5"
        >
            <p v-if="!consoleLog.length" class="text-zinc-600">{{ tr('No operation at this session.') }}</p>
            <p v-for="entry in consoleLog" :key="entry.id" class="break-words">
                <span class="text-zinc-600">{{ entry.at }}</span>
                {{ ' ' }}<span :class="tones[entry.tone]">{{ names[entry.tone] }}</span> {{ entry.text }}
            </p>
        </div>
    </section>
</template>
