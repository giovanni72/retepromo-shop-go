import { ref } from 'vue';

export type ToastVariant = 'success' | 'info' | 'warning' | 'error';

export interface ToastOptions {
    /** Milliseconds before it closes by itself. */
    duration?: number;
}

export interface Toast extends Required<ToastOptions> {
    id: number;
    variant: ToastVariant;
    message: string;
}

const maxVisible = 3;
const defaultDurations: Record<ToastVariant, number> = { success: 4000, info: 4000, warning: 6000, error: 8000 };

let nextId = 1;

export const toasts = ref<Toast[]>([]);

export function showToast(variant: ToastVariant, message: string, options: ToastOptions = {}) {
    toasts.value.push({
        id: nextId++,
        variant,
        message,
        duration: options.duration ?? defaultDurations[variant],
    });
    if (toasts.value.length > maxVisible) toasts.value.shift();
}

export function dismissToast(id: number) {
    toasts.value = toasts.value.filter((toast) => toast.id !== id);
}

export const toast = {
    success: (message: string, options?: ToastOptions) => showToast('success', message, options),
    info: (message: string, options?: ToastOptions) => showToast('info', message, options),
    warning: (message: string, options?: ToastOptions) => showToast('warning', message, options),
    error: (message: string, options?: ToastOptions) => showToast('error', message, options),
};
