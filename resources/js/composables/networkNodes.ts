import { interfaceText as t } from './interfaceText.ts';
import { ref, watch } from 'vue';

export function shopCount(count: number) {
    return count + (count === 1 ? ' ' + t('negozio', 'store') : ' ' + t('negozi', 'stores'));
}

export function useArchiveRefresh(
    props: { node: string; moves: { id: string; source: string; step: string }[] },
    refresh: (signal: AbortSignal) => void,
) {
    const opened = ref(false);
    const purging = ref(false);
    const completed = () =>
        props.moves
            .filter((move) => move.source === props.node && move.step === 'done')
            .map((move) => move.id)
            .sort((a, b) => a.localeCompare(b))
            .join(',');
    watch([opened, purging, completed], ([visible, deleting], _, cleanup) => {
        if (!visible || deleting) return;
        const controller = new AbortController();
        cleanup(() => controller.abort());
        refresh(controller.signal);
    });
    return { opened, purging };
}
