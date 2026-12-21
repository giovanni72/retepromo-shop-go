import { ref } from 'vue';

export type LogTone = 'ok' | 'info' | 'error';
export type LogEntry = { id: number; at: string; tone: LogTone; text: string };

const key = 'shop-console';
const limit = 50;

export const consoleLog = ref<LogEntry[]>([]);

function store() {
    try {
        sessionStorage.setItem(key, JSON.stringify(consoleLog.value));
    } catch {
        // The log also works without browser storage.
    }
}

/** Call only from browser actions, never with codes, passwords or links. */
export function logLine(tone: LogTone, text: string) {
    const id = (consoleLog.value.at(-1)?.id ?? 0) + 1;
    const at = new Date().toLocaleTimeString('it-IT');
    consoleLog.value = [...consoleLog.value, { id, at, tone, text }].slice(-limit);
    store();
}

export function restoreLog() {
    try {
        const saved: unknown = JSON.parse(sessionStorage.getItem(key) ?? '[]');
        if (Array.isArray(saved)) consoleLog.value = saved as LogEntry[];
    } catch {
        consoleLog.value = [];
    }
}

export function clearLog() {
    consoleLog.value = [];
    store();
}
