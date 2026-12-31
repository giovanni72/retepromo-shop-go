import type { CatalogCard } from '../../types/catalog';

export function bestTier(product: Pick<CatalogCard, 'tiers' | 'price_cents'>) {
    return product.tiers?.reduce<(typeof product.tiers)[number] | undefined>((best, tier) => {
        if (tier.price_cents > product.price_cents && product.tiers?.[0]?.quantity !== 1) return best;
        return !best || tier.price_cents < best.price_cents ? tier : best;
    }, undefined);
}
