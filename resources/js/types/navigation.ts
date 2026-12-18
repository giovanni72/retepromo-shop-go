import type { IconName } from '../components/icons';

export type NavItem = {
    label: string;
    href: string;
    icon?: IconName;
    exact?: boolean;
    matches?: readonly string[];
    excludes?: readonly string[];
};

export type NavGroup = {
    label: string;
    icon: IconName;
    children: NavItem[];
};

export function isNavItemActive(item: NavItem, url: string): boolean {
    const path = url.split('?')[0];
    if (item.excludes?.some((prefix) => path === prefix || path.startsWith(`${prefix}/`))) return false;
    return (
        path === item.href ||
        item.matches?.includes(path) === true ||
        (!item.exact && item.href !== '/' && path.startsWith(`${item.href}/`))
    );
}

export function activeNavItem<T extends NavItem>(items: readonly T[], url: string): T | undefined {
    return items.filter((item) => isNavItemActive(item, url)).sort((a, b) => b.href.length - a.href.length)[0];
}
