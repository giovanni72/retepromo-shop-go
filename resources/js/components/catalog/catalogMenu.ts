import { usePage } from '@inertiajs/vue3';
import { computed } from 'vue';

import { useStoreLanguage, withoutLanguage } from '../../composables/storeLanguage';
import type { CatalogFilters, TaxonomyChoice } from '../../types/catalog';

export type CategoryLink = TaxonomyChoice & { ancestors: string };
export type CategoryColumn = { category: TaxonomyChoice; descendants: CategoryLink[] };
export type CategoryGroup = { category: TaxonomyChoice; columns: CategoryColumn[]; nested: boolean };

export function useCatalogMenu() {
    const page = usePage();
    const { path } = useStoreLanguage();
    const current = computed(() => page.url.split(/[?#]/, 1)[0] || '/');
    const local = computed(() => withoutLanguage(current.value));
    const filters = computed(() => page.props.filters as CatalogFilters | undefined);
    const activeCategory = computed(() => /^\/catalog\/([^/]+)$/.exec(local.value)?.[1] || filters.value?.category);
    const brandPage = computed(() => local.value === '/brands' || local.value.startsWith('/brands/'));
    const brands = computed(() => page.props.catalogNavigation?.brands ?? []);
    const moreBrands = computed(() => page.props.catalogNavigation?.more_brands ?? false);
    const photos = computed(() => page.props.catalogNavigation?.category_photos ?? {});
    const groups = computed(() => {
        const result: CategoryGroup[] = [];
        const ancestors: string[] = [];
        let group: CategoryGroup | undefined;
        let column: CategoryColumn | undefined;
        for (const category of page.props.catalogNavigation?.categories ?? []) {
            ancestors.length = category.depth;
            if (category.depth === 0) {
                group = { category, columns: [], nested: false };
                result.push(group);
                column = undefined;
            } else if (category.depth === 1 && group) {
                column = { category, descendants: [] };
                group.columns.push(column);
            } else if (column && group) {
                column.descendants.push({ ...category, ancestors: ancestors.slice(2).join(' / ') });
                group.nested = true;
            }
            ancestors.push(category.name);
        }
        return result;
    });

    function categoryHref(slug: string) {
        return path('/catalog/' + encodeURIComponent(slug));
    }

    function brandHref(slug: string) {
        return path('/brands/' + encodeURIComponent(slug));
    }

    function isCurrent(href: string) {
        return current.value === href ? 'page' : undefined;
    }

    function selected(group: CategoryGroup) {
        const slug = activeCategory.value;
        return (
            slug === group.category.slug ||
            group.columns.some(
                ({ category, descendants }) => category.slug === slug || descendants.some((item) => item.slug === slug),
            )
        );
    }

    return { groups, brands, moreBrands, photos, brandPage, categoryHref, brandHref, isCurrent, selected };
}
