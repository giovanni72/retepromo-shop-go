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
    slug: string;
    name: string;
    name_en: string;
    header_menu: boolean;
    footer_menu: boolean;
};
