import { computed, ref, nextTick, useTemplateRef } from 'vue';
type Mode = 'neutral' | 'print';
type Step = 'supply' | 'quantity' | 'print' | 'review';

export function useConfiguratorSteps(minimum: () => number | null, ready: () => boolean) {
    const initialMode = (): Mode | null => (minimum() === null ? 'neutral' : null);
    const mode = ref<Mode | null>(initialMode());
    const initialStep = (): Step => (minimum() === null ? 'quantity' : 'supply');
    const step = ref<Step>(initialStep());
    const steps = computed<Step[]>(() => {
        const visible: Step[] = minimum() === null ? [] : ['supply'];
        visible.push('quantity');
        if (mode.value === 'print') visible.push('print', 'review');
        return visible;
    });
    const stepIndex = computed(() => Math.max(0, steps.value.indexOf(step.value)));
    const stepNames = computed<Record<Step, [string, string]>>(() => ({
        supply: ['Fornitura', 'Supply'],
        quantity: ['Colori e quantità', 'Colours and quantities'],
        print: ['Stampa', 'Printing'],
        review: ['File e conferma', 'Artwork and confirmation'],
    }));
    const configurator = useTemplateRef<HTMLElement>('configurator');
    const stepHeading = useTemplateRef<HTMLElement>('stepHeading');
    async function goToStep(next: Step) {
        step.value = next;
        await nextTick();
        stepHeading.value?.focus({ preventScroll: true });
        configurator.value?.scrollIntoView({ block: 'start' });
    }
    function choose(kind: Mode) {
        mode.value = kind;
        void goToStep('quantity');
    }
    function advance() {
        if (ready()) void goToStep(steps.value[stepIndex.value + 1] ?? step.value);
    }
    function back() {
        void goToStep(steps.value[stepIndex.value - 1] ?? 'quantity');
    }
    return { initialMode, initialStep, mode, step, steps, stepIndex, stepNames, choose, goToStep, back, advance };
}
