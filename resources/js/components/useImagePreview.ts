import { ref, watch } from 'vue';

export function useImagePreview(maxSize: number) {
    const position = ref<{ left: string; top: string; width: string; height: string }>();

    function show(event: Event) {
        const rect = (event.currentTarget as HTMLElement).getBoundingClientRect();
        const gap = 12;
        const { clientWidth: width, clientHeight: height } = document.documentElement;
        const right = width - rect.right;
        const below = height - rect.bottom;
        const horizontal = Math.max(right, rect.left);
        const vertical = Math.max(below, rect.top);
        const beside = horizontal >= Math.min(maxSize, height - 2 * gap) + 2 * gap || horizontal >= vertical;
        const size = Math.min(maxSize, width - 2 * gap, height - 2 * gap, (beside ? horizontal : vertical) - 2 * gap);
        if (size <= 0) return;
        const center = (start: number, length: number, limit: number) =>
            Math.max(gap, Math.min(start + (length - size) / 2, limit - size - gap));
        const left = beside
            ? right >= rect.left
                ? rect.right + gap
                : rect.left - gap - size
            : center(rect.left, rect.width, width);
        const top = beside
            ? center(rect.top, rect.height, height)
            : below >= rect.top
              ? rect.bottom + gap
              : rect.top - gap - size;
        position.value = { left: left + 'px', top: top + 'px', width: size + 'px', height: size + 'px' };
    }

    function hide() {
        position.value = undefined;
    }

    function dismiss(event: KeyboardEvent) {
        if (event.key === 'Escape') hide();
    }

    watch(position, (value, _, cleanup) => {
        if (!value) return;
        window.addEventListener('keydown', dismiss);
        window.addEventListener('scroll', hide, true);
        window.addEventListener('resize', hide);
        cleanup(() => {
            window.removeEventListener('keydown', dismiss);
            window.removeEventListener('scroll', hide, true);
            window.removeEventListener('resize', hide);
        });
    });
    return { position, show, hide };
}
