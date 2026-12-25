import { usePage } from '@inertiajs/vue3';
import { computed } from 'vue';

import { useStoreLanguage, withoutLanguage } from '../../composables/storeLanguage';
import type { CatalogFilters, TaxonomyChoice } from '../../types/catalog';

export type CategoryColumn = { category: TaxonomyChoice; descendants: CategoryColumn[] };
export type CategoryGroup = {
    category: TaxonomyChoice;
    columns: CategoryColumn[];
    nested: boolean;
    brands?: boolean;
    href?: string;
    multiple?: boolean;
};

export function useCatalogMenu() {
    const page = usePage();
    const { path, locale } = useStoreLanguage();
    const current = computed(() => page.url.split(/[?#]/, 1)[0] || '/');
    const local = computed(() => withoutLanguage(current.value));
    const filters = computed(() => page.props.filters as CatalogFilters | undefined);
    const activeCategory = computed(() => /^\/catalog\/([^/]+)$/.exec(local.value)?.[1] || filters.value?.category);
    const brandPage = computed(() => local.value === '/brands' || local.value.startsWith('/brands/'));
    const brands = computed(() => page.props.catalogNavigation?.brands ?? []);
    const moreBrands = computed(() => page.props.catalogNavigation?.more_brands ?? false);
    const photos = computed(() => page.props.catalogNavigation?.category_photos ?? {});
    const groups = computed(() => {
        const categories = page.props.catalogNavigation?.categories ?? [];
        const bySlug = new Map(categories.map((c) => [c.slug, c]));
        const children = new Map<string, TaxonomyChoice[]>();
        for (const c of categories) {
            const key = c.parent_slug ?? '';
            if (!children.has(key)) children.set(key, []);
            children.get(key)!.push(c);
        }
        function column(category: TaxonomyChoice): CategoryColumn {
            return { category, descendants: (children.get(category.slug) ?? []).map(column) };
        }
        const result: CategoryGroup[] = [];
        const items = page.props.catalogNavigation?.menu;
        if (!items) {
            for (const category of children.get('') ?? []) {
                const columns = (children.get(category.slug) ?? []).map(column);
                result.push({ category, columns, nested: columns.some((c) => c.descendants.length > 0) });
            }
            result.push({ brands: true, category: { slug: '', name: '', depth: 0 }, columns: [], nested: false });
        } else {
            for (const item of items) {
                const name = locale.value === 'en' && item.english ? item.english : item.label;
                if (item.kind !== 'categories') {
                    result.push({
                        category: { slug: '', name, depth: 0 },
                        brands: item.kind === 'brands',
                        href: item.href,
                        columns: [],
                        nested: false,
                    });
                    continue;
                }
                const roots = item.slugs.flatMap((slug) => bySlug.get(slug) ?? []);
                if (!roots.length) continue;
                const multiple = roots.length > 1;
                const columns = (multiple ? roots : (children.get(roots[0].slug) ?? [])).map(column);
                result.push({
                    category: { ...roots[0], name },
                    multiple,
                    columns,
                    nested: multiple || columns.some((c) => c.descendants.length > 0),
                });
            }
        }
        return result;
    });

    function categoryHref(slug: string) {
        return path('/catalog/' + encodeURIComponent(slug));
    }

    function groupHref(group: CategoryGroup) {
        return group.href ? path(group.href) : categoryHref(group.category.slug);
    }
    function brandHref(slug: string) {
        return path('/brands/' + encodeURIComponent(slug));
    }

    function isCurrent(href: string) {
        return current.value === href ? 'page' : undefined;
    }

    function selected(group: CategoryGroup) {
        const slug = activeCategory.value;
        function matches(c: CategoryColumn): boolean {
            return c.category.slug === slug || c.descendants.some(matches);
        }
        return slug === group.category.slug || group.columns.some(matches);
    }

    return { groups, brands, moreBrands, photos, brandPage, groupHref, categoryHref, brandHref, isCurrent, selected };
}
