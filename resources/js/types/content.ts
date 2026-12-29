export type PageBody = {
    id: number;
    slug: string;
    name: string;
    body: string;
    rich: boolean;
    seo_title: string;
    seo_description: string;
    name_en: string;
    body_en: string;
    rich_en: boolean;
    seo_title_en: string;
    seo_description_en: string;
    published: boolean;
    header_menu: boolean;
    footer_menu: boolean;
    sort_order: number;
    revision: number | null;
};
export type NavigationPage = {
    roles: string;
    slug: string;
    name: string;
    name_en: string;
    header_menu: boolean;
    footer_menu: boolean;
};

export type InformationTemplate = {
    kind: string;
    version: number;
    body: string;
    body_en: string;
};
export type Requirement = {
    kind: string;
    page_id: number;
    page_name: string;
    revision: number;
    version: number;
    published: boolean;
    missing: string[];
    changes?: string[];
    images?: boolean;
};
export type InformationCoverage = { items: Requirement[]; ready: number; required: boolean };
export type SaleTerms = {
    title: string;
    revision: number;
    locale: string;
    body: string;
    rich: boolean;
    digest: string;
    accepted_at?: string;
};
