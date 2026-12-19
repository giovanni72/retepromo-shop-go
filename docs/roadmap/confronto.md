# Confronto funzionale tra Shop 2 e Shop Go

[Roadmap](README.md) · [Elenco delle decisioni](selezione.md)

**Stato delle decisioni** · Il confronto conserva anche le funzionalità escluse per documentare le differenze tra i prodotti. Per lo stato di ogni ID consultare la [scheda aggiornata](selezione.md).

## Perimetro

Rilevazione del 19 dicembre 2026 sui due rami locali main, puliti prima della redazione.

| Applicazione | Revisione | Fonti di ingresso |
|---|---|---|
| RetePromo Shop 2 | `b997dfa480ea10137c29a61c234739340de33f0f` | `config/modules.php`, `routes/{admin,web,customer,api}.php`, componenti Livewire, servizi e test nel repository retepromo-shop2 |
| RetePromo Shop Go | `e40e232565c0297a5d080874792829ea3167f4bd` | [Amministrazione](../../routes/web.go), [catalogo](../../routes/admin_catalog.go), [negozio](../../routes/shop.go), [API](../../routes/api.go), [moduli](../../modules), [test](../../tests/feature) e [audit D](../audit/macrofase-d.md) |

Il confronto segue l’azione compiuta da cliente o operatore. **Coperta** indica un flusso corrispondente osservabile nel codice. **Parziale** indica una base riutilizzabile con differenze. **Alternativa** indica che Go risolve il bisogno in altro modo. **Senza riscontro** indica che non è stato trovato un percorso equivalente nelle superfici esaminate. I numeri rimandano alla [scheda di selezione](selezione.md), dove sono riportate le sorgenti specifiche di Shop 2.

Analisi statica di repository. Non sono stati verificati i moduli attivi per singolo cliente, il traffico, il reale utilizzo delle funzioni o la parità grafica. I test citati documentano i comportamenti previsti. In questo confronto non sono stati rieseguiti. La configurazione predefinita di un modulo in Shop 2 non basta per dedurne la necessità commerciale in Go.

## Tutti i 17 interruttori di Shop 2

| Chiave in config/modules.php | Riscontro in Go | Decisioni |
|---|---|---|
| distributors | Senza riscontro. [Koala](../../modules/koala-import) e [Catalogo centrale](../../modules/central-catalog) hanno sorgenti differenti dai due distributori | 22, 23 |
| newsletters | Senza riscontro. [Email del negozio](../../handlers/admin/emailsettings) e [ricevute](../../support/checkout/receipts.go) coprono messaggi operativi. Newsletter esclusa | 36 |
| backups | Alternativa. [Recupero negozio](../../cmd/shop-recovery) e [recupero rete](../../cmd/network-recovery) sono strumenti operativi. Gestione dal pannello esclusa | 46 |
| api_tokens | Senza riscontro. [API](../../routes/api.go) espone versione e webhook di pagamento. Mancano nel file gli endpoint B2B v1 | 32 |
| fatture_in_cloud | Senza riscontro. [Fiscalità](../../support/fiscal) e ricevute interne non attestano un collegamento al gestionale | 20 |
| multi_cart | Parziale. [Fusione al login](../../handlers/shop/cartmerges) e [recupero carrello](../../tests/feature/shop_cart_merge_recovery_test.go) coprono il passaggio ospite-cliente | 07 |
| data_import | Parziale. [Import Koala](../../support/koalaimport) per articoli, tassonomie, colori e immagini, con [gestione code](../../tests/feature/koala_queue_test.go). La sincronizzazione separata delle giacenze è esclusa | 28 |
| torregrossa_sync | Senza riscontro. Importazioni, disponibilità e invio degli ordini esclusi | 24–27 |
| typography | Senza riscontro. Il [configuratore](../configuratore.md) copre la stampa su articoli. La scelta dei font della vetrina è estranea alla tipografia di prodotto | 14 |
| customizations | Coperta per listini, codici, esclusioni, quantità, allegati e mockup. [Flussi verificati in D4](../audit/macrofase-d.md). Valutare solo le estensioni | 08–13 |
| popups | Coperta. [Editor](../../handlers/admin/popups) e [registrazione visualizzazioni](../../handlers/shop/popupviews) | Conservare |
| coupons | Coperta. [Editor](../../handlers/admin/coupons), [calcolo](../../support/coupons) e regole di cumulo della [guida](../guida-negozio.md) | Conservare |
| multi_store | Alternativa. [Rete SaaS](../negozi.md) con domini, processi, database e moduli per negozio. [Catalogo centrale](../catalogo-condiviso.md) autonomo | Conservare il modello Go |
| agents | Senza riscontro. [Clienti](../../handlers/admin/customerdirectory) e [ruoli amministrativi](../../handlers/admin/roles) non rappresentano la relazione cliente-agente | 05 |
| live_chat | Senza riscontro. Chat interna esclusa (38). È pianificato il collegamento WhatsApp (39) | 38, 39 |
| reviews | Senza riscontro. La [conferma della bozza grafica](../../handlers/configurator/mockups) ha una finalità diversa dal giudizio post-vendita | 37 |
| ai_seo | Parziale. [Sitemap e robots](../../handlers/shop/discovery), [URL canonici](../../resources/js/components/catalog/StorePageHead.vue) e [regole di indicizzazione](../../support/storefront/policy.go) già presenti | 45 |

## Flussi che attraversano più moduli

| Bisogno | Shop 2 | Shop Go e confine della scelta |
|---|---|---|
| Gestire il prodotto | ProductForm, ProductManager, ProductOptionManager, AttributeManager, ManufacturerColorManager | [Catalogo](../../routes/admin_catalog.go) con attributi, categorie, marchi, varianti, operazioni massive e colori. Preservare SKU, foto, quantità minima e multipli. I flussi in uscita 30–31 sono distinti dall’import |
| Cercare e acquistare | CategoryProducts, ManufacturerProducts, SearchResults, ProductDetail | [Vetrina](../../handlers/shop/products), [ricerca](../../tests/feature/shop_search_test.go) e [colori](../../tests/feature/shop_product_colors_test.go). Confrontare campioni con varianti esaurite prima di chiedere ulteriori filtri |
| Determinare il prezzo | PriceService, CustomerDiscount, CustomerVariantPrice e strategie per store | [Gruppi](../../support/customergroups) e [guida prezzi](../guida-negozio.md) coprono fasce, ospiti, ricarichi e promozioni sulla merce. Le tre modalità IVA di Go sono indipendenti dall’inserimento prezzi. Le scelte 01–04 riguardano eccezioni o presentazione |
| Configurare una stampa | ProductConfigurator, StepProductConfigurator, PositionerMockup e OrderMockupService | Go ha [passi guidati](../../modules/product-configurator/ui/useConfiguratorSteps.ts), [calcolo per configurazione](../../support/cart/print_plan.go) e [revisione dopo l’ordine](../../tests/feature/order_mockups_test.go). Un gruppo salvato dal cliente (08) e il posizionamento prima dell’acquisto (12) sono due estensioni previste in F3. La variante 13 è esclusa |
| Richiedere un’offerta | Banner dei tre configuratori verso la pagina contatti, generateQuotePdf e generateCartPdf | [Calcola preventivo](../../modules/product-configurator/ui/QuoteLink.vue) porta al calcolatore locale. [Bozze amministrative](../../handlers/admin/orderdrafts) e preventivi calcolati non coprono necessariamente l’invio di una richiesta commerciale. F2 collega 11 e 40 ai documenti 09–10 |
| Gestire l’account | CustomerDashboard, CustomerForm, CustomerGroupManager e impersonazione | [Account](../../routes/shop.go) con profilo, indirizzi, fatturazione, ordini e recupero credenziali. Il reset assistito ha uno scopo diverso dall’accesso come cliente (06) |
| Concludere l’acquisto | CheckoutPage, StripeController, PayPalController e ShippingService | [Checkout](../../support/checkout) con ospite configurabile, bonifico, contrassegno, ritiro, corriere, gratuità e [Stripe](../../modules/stripe). La scritta PayPal nella pagina di esempi UI non attesta un gateway disponibile. PayPal (17) è pianificato, la voce 18 è esclusa |
| Gestire un ordine | OrderDetail, OrderModificationService, OrderStatusManager e OrderDocumentService | [Ordini assistiti e revisioni](../../tests/feature/admin_order_drafts_test.go), [stati e tracciamento](../../support/checkout/operations.go), [rimborsi](../../support/checkout/refunds.go). Separare PDF, documenti esterni, tracking automatico e gestionali (15–16, 19–21) |
| Collegare sistemi esterni | API v1, export prodotti, stock CSV e comandi di sincronizzazione | [Import amministrativo](../../handlers/admin/catalogimportjobs), [catalogo condiviso](../../tests/feature/shared_catalog_test.go) e connettori Go già disponibili. Tra le voci 22–32 è pianificata solo l’esportazione del catalogo (30) |
| Misurare le vendite | AnalyticsDashboard, ConversionLedger, AnalyticsReports e Google Consent Mode | La [dashboard vendite](../../handlers/admin/dashboard/sales.go) legge gli ordini. Escluso il trasferimento da Shop 2 delle funzioni di consenso e misurazione GA4 (33–35) |
| Pubblicare contenuti | BannerManager, PageContentManager, HomepageLayoutManager, MenuCustomLinkManager e FaqManager | [Banner](../../handlers/admin/homebanners), [pagine informative](../../handlers/admin/informationpages) e [presentazione](../../handlers/admin/storepresentation) già presenti. Sono pianificate le voci 40 e 42–44. Esclusa la homepage a sezioni (41) |
| Amministrare e diagnosticare | UserGroupManager, UserManager, StorageManager, BackupManager | Go ha [amministratori](../../handlers/admin/administrators), [permessi](../../support/adminaccess), [media](../../support/media), [registro operazioni](../../support/operationlog) e [diagnostica](../../handlers/admin/diagnostics). La voce 46 riguarda solo la gestione da pannello |

## Vincoli da conservare durante lo sviluppo

- Il configuratore prodotto comprende i mockup. Le regole e la schermata arrivano dal modulo, mentre sessioni, permessi, file e persistenza restano al negozio.
- Catalogo centrale, import Koala, configuratore e Stripe mantengono cicli di attivazione distinti. Un’eventuale integrazione per un solo cliente non va attivata implicitamente negli altri negozi.
- Per prezzi e carrello confrontare ospite, cliente e gruppo. Controllare anche il valore monetario della riga, le quantità aggregate e il ricalcolo dopo una variazione del catalogo. Mantenere separati merce, stampa e impianto.
- Per ogni flusso selezionato verificare lingua, autorizzazioni, isolamento tra negozi e comportamento a modulo disabilitato. Registrare quali differenze rispetto a Shop 2 sono volute.
