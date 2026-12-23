import { interfaceText as t } from '../../composables/interfaceText.ts';
export type PhotoPresentation = {
    width: number;
    height: number;
    sources?: { profile: 'small' | 'thumbnail' | 'card' | 'detail' | 'large'; width: number; height: number }[];
};

const localImage = /^(\/catalog-media\/\d+)\/(?:original|thumbnail)$/;

const layouts = {
    tile: {
        sizes: '(max-width: 639px) calc((100vw - 3rem) / 2), (max-width: 1023px) calc((100vw - 5rem) / 3), (max-width: 1151px) calc((100vw - 6rem) / 4), 264px',
        last: 'card',
        legacy: 'thumbnail',
    },
    detail: {
        sizes: '(max-width: 767px) calc(100vw - 2rem), (max-width: 1023px) calc((100vw - 5rem) * 0.535), (max-width: 1151px) calc((100vw - 6.5rem) * 0.535), 560px',
        last: 'large',
        legacy: 'original',
    },
    banner: {
        sizes: '(max-width: 639px) calc(100vw - 2rem), (max-width: 1199px) calc(100vw - 3rem), 1152px',
        last: 'large',
        legacy: 'original',
    },
    promotion: {
        sizes: '(max-width: 767px) calc(100vw - 2rem), (max-width: 1151px) calc((100vw - 4.25rem) / 2), 542px',
        last: 'large',
        legacy: 'original',
    },
    preview: { sizes: '(max-width: 639px) 64px, 80px', last: 'card', legacy: 'thumbnail' },
    headerLogo: { box: [168, 64], last: 'card', legacy: 'original' },
    logo: { box: [96, 36], last: 'card', legacy: 'original' },
    brand: { box: [80, 48], last: 'card', legacy: 'thumbnail' },
    brandTile: { box: [96, 40], last: 'card', legacy: 'thumbnail' },
    compactBrand: { box: [56, 32], last: 'card', legacy: 'thumbnail' },
} as const;

const [logoWidth, logoHeight] = layouts.headerLogo.box;
export const storeLogoLabel = () =>
    t('Logo (dimensioni consigliate: :a × :b px)', 'Logo (recommended size: :a × :b px)', {
        a: logoWidth * 3,
        b: logoHeight * 3,
    });

export type PhotoLayout = keyof typeof layouts;

export function photoAttributes(url: string, layout: PhotoLayout, photo?: PhotoPresentation) {
    if (/^\/catalog-shared\/v1\/[a-f0-9]{64}\/original$/.test(url)) {
        const profile = layout === 'preview' ? 'thumbnail' : layouts[layout].last;
        return { src: url.replace(/original$/, profile) };
    }
    const root = localImage.exec(url)?.[1];
    if (!root || !photo) return { src: root && layouts[layout].legacy === 'thumbnail' ? root + '/thumbnail' : url };
    const { width, height } = photo;
    const config = layouts[layout];
    const { last, legacy } = config;
    if (!photo.sources?.length) return { src: root + '/' + legacy, width, height };

    const candidates = new Map<number, string>();
    for (const candidate of photo.sources) {
        candidates.set(candidate.width, root + '/' + candidate.profile);
        if (candidate.profile === last) break;
    }
    // The fallback should suit the slot even when srcset is unsupported.
    const sizes =
        'box' in config
            ? `${Math.ceil(Math.min(width, config.box[0], (config.box[1] * width) / height))}px`
            : config.sizes;
    const start = layout === 'preview' || 'box' in config ? 0 : 1;
    const sources = [...candidates];
    return {
        src: (sources[start] ?? sources[0])?.[1] ?? url,
        srcset: sources.map(([pixels, file]) => `${file} ${pixels}w`).join(', '),
        sizes,
        width,
        height,
    };
}
