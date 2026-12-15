import type { IconName } from './icons';

export interface TabItem {
    id: string;
    label: string;
    icon?: IconName;
    count?: number;
    indicator?: 'changes' | 'error';
    disabled?: boolean;
}
