import { router } from '@inertiajs/vue3';
import { onMounted, ref, watch, type Ref } from 'vue';

type Summary = { revision: number; attempt: string; refund: string; cancellation: boolean };
type CheckState = 'idle' | 'checking' | 'time-limit' | 'unavailable';

const interval = 3_000;
const timeLimit = 120_000;
const requestTimeout = 5_000;

export function useOrderPaymentStatus(
    endpoint: Readonly<Ref<string>>,
    active: Readonly<Ref<boolean>>,
    current: () => Summary,
) {
    const state = ref<CheckState>('idle');

    onMounted(() => {
        watch(
            [endpoint, active],
            ([url, shouldCheck], _, cleanup) => {
                state.value = shouldCheck ? 'checking' : 'idle';
                if (!shouldCheck) return;

                const deadline = Date.now() + timeLimit;
                let timer: ReturnType<typeof setTimeout> | undefined;
                let request: AbortController | undefined;
                let cancelReload: (() => void) | undefined;
                let stopped = false;
                let failures = 0;

                function stop() {
                    stopped = true;
                    clearTimeout(timer);
                    request?.abort();
                    cancelReload?.();
                }

                function schedule() {
                    timer = setTimeout(check, Math.min(interval, Math.max(0, deadline - Date.now())));
                }

                async function check() {
                    if (stopped) return;
                    if (Date.now() >= deadline) {
                        state.value = 'time-limit';
                        return;
                    }
                    if (document.hidden) {
                        schedule();
                        return;
                    }
                    request = new AbortController();
                    const timeout = setTimeout(
                        () => {
                            request?.abort();
                            cancelReload?.();
                        },
                        Math.min(requestTimeout, Math.max(0, deadline - Date.now())),
                    );
                    try {
                        const response = await fetch(url, {
                            headers: { Accept: 'application/json' },
                            credentials: 'same-origin',
                            cache: 'no-store',
                            redirect: 'error',
                            signal: request.signal,
                        });
                        if (!response.ok) throw new Error('Payment status unavailable');
                        const result = (await response.json()) as Summary;
                        if (
                            !Number.isSafeInteger(result.revision) ||
                            typeof result.attempt !== 'string' ||
                            typeof result.refund !== 'string' ||
                            typeof result.cancellation !== 'boolean'
                        ) {
                            throw new Error('Invalid payment status');
                        }
                        if (stopped) return;
                        const previous = current();
                        if (
                            result.revision !== previous.revision ||
                            result.attempt !== previous.attempt ||
                            result.refund !== previous.refund ||
                            result.cancellation !== previous.cancellation
                        ) {
                            const loaded = await new Promise<boolean>((resolve) => {
                                let success = false;
                                router.reload({
                                    only: ['order', 'onlinePayment', 'onlineRefund'],
                                    onCancelToken: (token) => {
                                        cancelReload = () => token.cancel();
                                    },
                                    onSuccess: () => {
                                        success = true;
                                    },
                                    onFinish: () => {
                                        cancelReload = undefined;
                                        resolve(success);
                                    },
                                });
                            });
                            if (!loaded) throw new Error('Order summary unavailable');
                        }
                        failures = 0;
                    } catch {
                        if (!stopped && ++failures >= 3) {
                            state.value = 'unavailable';
                            return;
                        }
                    } finally {
                        clearTimeout(timeout);
                        request = undefined;
                    }
                    if (!stopped) schedule();
                }

                window.addEventListener('pagehide', stop);
                cleanup(() => {
                    window.removeEventListener('pagehide', stop);
                    stop();
                });
                schedule();
            },
            { immediate: true },
        );
    });

    return state;
}
