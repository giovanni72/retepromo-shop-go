import type { IconName } from '../components/icons';

export type NavItem = {
    label: string;
    href: string;
    icon?: IconName;
    exact?: boolean;
};
