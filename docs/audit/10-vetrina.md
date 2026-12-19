# 10 · Vetrina, SEO e accessibilità

[Indice](README.md) · Chrome in profilo temporaneo sulla preview 0.4.0-dev.203

GET locali a 390 × 900 e 1.440 × 900, con risorse esterne bloccate. Home, /products, /products?page=2, /en/products, /cart e accesso admin hanno restituito una pagina finale 200 a entrambe le larghezze. Per ciascuna delle 12 osservazioni, larghezza documento pari alla finestra, un h1 e zero immagini senza attributo alt. Nessuna eccezione JavaScript osservata. Sul catalogo mobile si vedono due colonne e il pannello Filtri chiuso. L’intestazione del marchio e alcuni codici sono abbreviati a 390 px. Verificare che il dettaglio renda accessibile l’intero identificativo.

## Indicizzazione

- Canonical osservati per home, catalogo italiano e inglese. La seconda pagina punta a /products. Il backend [policy.go](../../support/storefront/policy.go) alle righe 159–164 esclude le query dall’indicizzazione ordinaria. Il [componente dei metadati](../../resources/js/components/catalog/StorePageHead.vue) usa il percorso base anche per gli alternati linguistici. È una scelta coerente con la politica attuale.
- [Discovery](../../handlers/shop/discovery/discovery.go) divide i prodotti in gruppi da 1.000, con limite e ordinamento per ID. Le prove [storefront_controls](../../tests/feature/storefront_controls_test.go) e [storefront_languages](../../tests/feature/storefront_languages_test.go) verificano robots, sitemap, disponibilità e lingue. Non è emerso markup JSON-LD nei sorgenti Vue esaminati. Valutarlo separatamente in base ai requisiti SEO.
- Build SSR riuscita e servizio SSR della preview raggiungibile. Questi esiti non certificano la resa di ogni pagina senza JavaScript.

## AUD-10-01 · Messaggio coupon in inglese

Quando lo sconto calcolato è zero e il coupon non è trattenuto, [discount.go](../../support/cart/discount.go) riga 20 assegna direttamente una frase italiana. Per il coupon indisponibile [cart.go](../../support/cart/cart.go) riga 518 sceglie la lingua. [Carrello](../../resources/js/pages/Shop/Cart/Index.vue) riga 354 e [minicarrello](../../resources/js/components/cart/MiniCart.vue) riga 253 mostrano il campo ricevuto. Anche il checkout lo propaga in support/checkout/quote.go. Rilievo statico, senza riproduzione browser di questo specifico coupon. Verificare in B un coupon valido su sole righe escluse, con entrambe le lingue e totale invariato.

**Limiti.** Il controllo dell’attributo alt non misura la qualità dei testi. Nessuna attestazione WCAG, prova completa con lettore di schermo o misura Core Web Vitals su traffico reale. Le visite sulla preview sono separate dai test funzionali del commit.
