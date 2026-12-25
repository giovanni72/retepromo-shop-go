import { inject, provide, shallowReactive, type InjectionKey } from 'vue';
import type { ClassicQuote } from '../types/quoteTransfer';
import type { CatalogCard } from '../types/catalog';

export type AssistantProduct = Pick<CatalogCard, 'slug' | 'name' | 'image' | 'model' | 'brand_name'>;
type Dock = {
    host: HTMLElement | null;
    slug: string;
    selected: string;
    photo: string;
    classic: ClassicQuote | null;
    assist?: (item: AssistantProduct) => Promise<void>;
    showClassic?: () => Promise<void>;
    pending: boolean;
    error: string;
    country: string;
    printable: boolean;
};
const key: InjectionKey<Dock> = Symbol('remoDock');

export function provideRemoDock() {
    provide(
        key,
        shallowReactive<Dock>({
            host: null,
            slug: '',
            selected: '',
            photo: '',
            classic: null,
            pending: false,
            error: '',
            country: '',
            printable: false,
        }),
    );
}

export function useRemoDock() {
    return inject(key)!;
}
