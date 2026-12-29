import type { PhotoPresentation } from '../components/catalog/photos';
import '@inertiajs/core';

import type { NavigationPage } from './content';
import type { StoreNavigation } from './catalog';
import type { ToastVariant } from '../components/toast';
import type { RegionalDateOptions } from '../composables/regionalDate';
import type { StoreLanguages, StoreLocale } from '../composables/storeLanguage';

declare module '@inertiajs/core' {
    export interface InertiaConfig {
        flashDataType: {
            toast?: string | { type?: ToastVariant; message: string };
        };
        sharedPageProps: {
            name: string;
            status?: string | null;
            admin?: { name: string; avatar: string; owner: boolean };
            adminLocale?: string;
            adminLanguages?: Record<string, string>;
            adminCsrfToken?: string;
            supportShop?: string;
            centralCatalogEnabled?: boolean;
            koalaEnabled?: boolean;
            suppliersEnabled?: boolean;
            managedShop?: boolean;
            firstSteps?: {
                operator: boolean;
                assisted: boolean;
                welcomed: boolean;
                hidden: boolean;
                logoSkipped: boolean;
                taxesVerified: boolean;
            };
            shopNetwork?: boolean;
            centralSite?: string;
            catalogOperator?: { name: string; panel: string; canEdit: boolean };
            configuratorViews?: { digest: string; version: string } | null;
            configuratorState?: 'absent' | 'disabled' | 'ready' | 'incompatible' | 'unreachable';
            errorJournalEnabled?: boolean;
            adminPermissions?: string[];
            returnCount?: number;
            customer?: boolean;
            assistance?: { name: string; email: string; admin: string; csrf: string };
            popups?: import('./popups').Popup[];
            cartQuantity?: number;
            cartLineCount?: number;
            storeRegional?: RegionalDateOptions;
            contentNavigation?: NavigationPage[];
            pageEditions?: StoreLocale[];
            aiSearch?: boolean;
            catalogNavigation?: StoreNavigation;
            storeBranding?: { logo: string; favicon: string; logo_photo?: PhotoPresentation };
            storeBuildVersion?: string;
            storeLocale?: StoreLocale;
            languageNames?: Record<string, string>;
            languageRTL?: boolean;
            languageFallback?: string;
            phrases?: Record<string, Record<string, string> | null>;
            storeLanguages?: StoreLanguages;
            storeStyle?: {
                assistant_avatar?: string;
                assistant_mode?: 'search';
                assistant_name?: string;
                theme_id: string;
                palette: string;
                typography: string;
                density: string;
            };
            storeContact?: {
                legalName: string;
                email: string;
                phone: string;
                address: string;
                postalCode: string;
                city: string;
                region: string;
                country: string;
            };
        };
        layoutProps: {
            title?: string;
        };
    }
}
