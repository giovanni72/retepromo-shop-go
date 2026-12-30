import type { CatalogCard } from './catalog';
import type { PhotoPresentation } from '../components/catalog/photos';

export type Slide = {
    id: number;
    image: string;
    alt: string;
    href: string;
    width: number;
    height: number;
    photo: PhotoPresentation;
};

export type Copy = { title: string; text: string; button: string; href: string; alt: string };
export type CopyIssue = { section: number; tile: number | null; locale: string; field: string; message: string };
export type Translations = Record<string, Copy>;
export type Tile = { copy: Translations; image: number; mobile: number };
export type Kind = 'banners' | 'products' | 'categories' | 'brands' | 'columns' | 'faq' | 'divider';
export type Section = {
    fallback?: string;
    names?: Record<string, string>;
    kind: Kind;
    copy: Translations;
    hidden: boolean;
    device: string;
    start: number;
    end: number;
    tone: string;
    layout: string;
    columns: number;
    limit: number;
    tiles: Tile[];
    banners: number[];
    products: string[];
    categories: string[];
    brands: string[];
    source: string;
    available: boolean;
    max_price: number;
};
export type RenderedBlock = Pick<Section, 'kind' | 'device' | 'tone' | 'layout' | 'columns'> & {
    position: number;
    copy: Copy;
    tiles?: {
        copy: Copy;
        image: string;
        mobile: string;
        mobile_photo?: PhotoPresentation;
        photo?: PhotoPresentation;
    }[];
    banners?: Slide[];
    cards?: CatalogCard[];
};
export type Mode = 'draft' | 'published' | 'scheduled' | 'standard' | 'template';
export type Version = {
    superseded: boolean;
    revision: number;
    mode: Mode;
    name: string;
    starts_at: number;
    ends_at: number;
    created_at: string;
};
export type HomeEditor = {
    visible_revision: number;
    timeline: Version[];
    initial_revision: number;
    page: number;
    more: boolean;
    prunable: number;
    server_time: number;
    revision: number;
    current: number;
    base: number;
    history: Version[];
};
export type Design = { name: string; sections: Section[] };
export type Choice = { id: number; slug: string; name: string; model?: string; depth?: number };
export type Options = {
    languages: { primary: string };
    categories: Choice[];
    brands: Choice[];
    banners: { id: number; label: string }[];
};

export function blankCopy(title = ''): Copy {
    return { title, text: '', button: '', href: '', alt: '' };
}
export function newTile(): Tile {
    return { copy: { it: blankCopy() }, image: 0, mobile: 0 };
}
export function section(kind: Kind, title = '', english = ''): Section {
    return {
        kind,
        copy: { it: blankCopy(title), en: blankCopy(english) },
        hidden: false,
        device: '',
        start: 0,
        end: 0,
        tone: '',
        layout: kind === 'banners' ? 'slider' : kind === 'divider' ? 'line' : '',
        columns: kind === 'banners' ? 2 : 4,
        limit: 8,
        tiles: kind === 'columns' || kind === 'faq' ? [newTile()] : [],
        banners: [],
        products: [],
        categories: [],
        brands: [],
        source: kind === 'products' ? 'catalog' : '',
        available: false,
        max_price: 0,
    };
}

export function localDate(seconds: number) {
    if (!seconds) return '';
    const date = new Date(seconds * 1000);
    return new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
}
export function seconds(value: string) {
    return value ? Math.floor(new Date(value).getTime() / 1000) : 0;
}
export const homePath = '/admin/content/home';
