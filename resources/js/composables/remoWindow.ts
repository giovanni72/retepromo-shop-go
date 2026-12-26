import { computed, nextTick, onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from 'vue';
import { panelPosition } from '../types/adminRemo';

type Mode = 'closed' | 'bar' | 'talk' | 'expanded' | 'mini';

export function useRemoWindow() {
    const trigger = useTemplateRef<HTMLButtonElement>('trigger');
    const panel = useTemplateRef<HTMLElement>('panel');
    const input = useTemplateRef<HTMLTextAreaElement>('input');
    const mode = ref<Mode>('closed');
    const conversation = computed(() => mode.value === 'talk' || mode.value === 'expanded');
    let anchor: { x: number; y: number } | undefined;
    let drag: { x: number; y: number; pointer: number } | undefined;

    function bounds() {
        const header = trigger.value?.closest('header')?.getBoundingClientRect();
        const viewport = window.visualViewport;
        const left = Math.max(header?.left ?? 0, viewport?.offsetLeft ?? 0);
        const right = Math.min(
            header?.right ?? window.innerWidth,
            (viewport?.offsetLeft ?? 0) + (viewport?.width ?? window.innerWidth),
        );
        const top = Math.max(header?.bottom ?? 0, viewport?.offsetTop ?? 0);
        const bottom = (viewport?.offsetTop ?? 0) + (viewport?.height ?? window.innerHeight);
        return { left, bottom, width: right - left, height: bottom - top };
    }
    function fit() {
        const el = panel.value;
        if (!el) return;
        const area = bounds();
        el.style.maxWidth = area.width - 16 + 'px';
        el.style.maxHeight = area.height - 16 + 'px';
        const pos = panelPosition(area, { width: el.offsetWidth, height: el.offsetHeight }, anchor);
        el.style.left = area.left + pos.left + 'px';
        el.style.top = area.bottom - pos.bottom + 'px';
    }
    function center() {
        anchor = undefined;
        fit();
    }
    function startDrag(e: PointerEvent) {
        if (!panel.value || e.button !== 0 || !e.isPrimary) return;
        const r = panel.value.getBoundingClientRect();
        drag = { x: r.left + r.width / 2 - e.clientX, y: r.bottom - e.clientY, pointer: e.pointerId };
        (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    }
    function move(e: PointerEvent) {
        if (drag?.pointer !== e.pointerId) return;
        const area = bounds();
        anchor = {
            x: (e.clientX + drag.x - area.left) / area.width,
            y: (area.bottom - e.clientY - drag.y) / area.height,
        };
        fit();
    }
    function endDrag() {
        drag = undefined;
    }
    function change(next: Mode, focus = false) {
        const inside = panel.value?.contains(document.activeElement);
        mode.value = next;
        void nextTick(() => {
            if (next === 'closed') {
                if (inside) trigger.value?.focus({ preventScroll: true });
                return;
            }
            fit();
            if (focus) input.value?.focus({ preventScroll: true });
            else if (inside && document.activeElement === document.body) panel.value?.focus({ preventScroll: true });
        });
    }
    function keydown(e: KeyboardEvent) {
        if (
            !trigger.value ||
            e.defaultPrevented ||
            e.isComposing ||
            document.querySelector('dialog[open], [aria-modal="true"]:not([hidden])')
        )
            return;
        const target = e.target as HTMLElement;
        const inside = panel.value?.contains(target);
        if (!inside && (target.isContentEditable || target.closest('input,textarea,select'))) return;
        if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
            e.preventDefault();
            change('talk', true);
        } else if (e.key === 'Escape' && mode.value !== 'closed') {
            if (target.closest('select')) return;
            e.preventDefault();
            if (inside) target.blur();
            change(conversation.value && input.value ? 'bar' : 'closed');
            if (inside) trigger.value.focus({ preventScroll: true });
        }
    }

    watch(
        panel,
        (el, _, onCleanup) => {
            if (!el) return;
            const observer = new ResizeObserver(fit);
            observer.observe(el);
            const header = trigger.value?.closest('header');
            if (header) observer.observe(header);
            window.addEventListener('resize', fit);
            window.visualViewport?.addEventListener('resize', fit);
            window.visualViewport?.addEventListener('scroll', fit);
            fit();
            onCleanup(() => {
                observer.disconnect();
                window.removeEventListener('resize', fit);
                window.visualViewport?.removeEventListener('resize', fit);
                window.visualViewport?.removeEventListener('scroll', fit);
            });
        },
        { flush: 'post' },
    );
    onMounted(() => window.addEventListener('keydown', keydown));
    onBeforeUnmount(() => window.removeEventListener('keydown', keydown));
    return { mode, conversation, change, center, startDrag, move, endDrag };
}
