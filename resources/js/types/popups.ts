export type Popup = {
    id: number;
    revision: number;
    kind: 'modal' | 'slide' | 'fixed' | 'banner';
    title: string;
    body: string;
    media_id: number | null;
    href: string;
    tone: 'light' | 'ocean' | 'amber' | 'red' | 'green';
    delay: number;
    expires_at?: number;
};
export type PopupEntry = Popup & {
    active: boolean;
    priority: number;
    starts: string;
    ends: string;
    targets: string;
    title_en: string;
    body_en: string;
};
