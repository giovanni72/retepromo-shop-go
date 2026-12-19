# Cosa tenere di Shop 2

[Roadmap](README.md) · [Confronto con Shop Go](confronto.md)

Il 19 dicembre 2026 sono state escluse **28 voci** dal trasferimento in Shop Go. Le altre **18 sono incluse nel piano F0**. Gli ID originali sono conservati per le prossime selezioni. Le esclusioni lasciano intatte le funzioni esistenti in Go.

La colonna finale identifica il punto di partenza in Shop 2. I percorsi sono relativi a `app/` salvo quelli che iniziano per `routes/` o `resources/`. I criteri descrivono cosa controllare durante lo sviluppo delle voci selezionate. Per le escluse sono conservati come riferimento storico.

## Clienti e vendite B2B

| ID | Stato | Funzione candidata | Prova di accettazione | Evidenza Shop 2 |
|---|---|---|---|---|
| 01 | Esclusa | Prezzo concordato per cliente e variante | Due clienti sullo stesso SKU vedono il proprio importo fino all’ordine | `Livewire/Admin/CustomerDetail.php`, `Models/CustomerVariantPrice.php` |
| 02 | Esclusa | Sconti individuali oltre alle fasce di gruppo | Un caso con promozione, coupon e deroga produce il totale concordato una sola volta | `Models/CustomerDiscount.php`, `Services/Pricing/FuturaPricingStrategy.php` |
| 03 | Esclusa | Strategie di prezzo specifiche per insegna | Confrontare esempi reali delle regole Futura, Gadjek e Torregrossa e mantenere solo quelle richieste | `Services/Pricing/` |
| 04 | Esclusa | Comando cliente per mostrare o nascondere i prezzi scontati | Cambiare visualizzazione senza alterare importi o IVA nel carrello | `Livewire/Frontend/PriceToggle.php` |
| 05 | Pianificata | Agenti commerciali associati ai clienti | Assegnare e sostituire un agente nel negozio corretto | `Livewire/Admin/AgentManager.php` |
| 06 | Pianificata | Accesso amministrativo come cliente | Consentire l’accesso autorizzato, registrarlo e ripristinare la sessione operatore | `routes/admin.php`, `routes/web.php` |
| 07 | Esclusa | Carrelli multipli nominati | Creare, duplicare, rinominare e cambiare carrello senza perdere righe o allegati | `Livewire/Frontend/Pages/MyCartsPage.php` |

## Configurazione e preventivi

| ID | Stato | Funzione candidata | Prova di accettazione | Evidenza Shop 2 |
|---|---|---|---|---|
| 08 | Pianificata | Gruppi di stampa salvati dal cliente | Riutilizzare un gruppo e impedire la cancellazione se ha righe collegate | `Services/PrintingGroupService.php` |
| 09 | Implementata in F1 | Preventivo PDF dalla scheda prodotto | Quantità, stampa, impianto e IVA coincidono con il calcolo visualizzato | `Livewire/Frontend/ProductConfigurator.php` |
| 10 | Implementata in F1 | Riepilogo PDF del carrello | Stampare il carrello corrente con quantità e totali aggiornati | `Livewire/Frontend/Pages/CartPage.php` |
| 11 | Pianificata | Invito a richiedere un preventivo personalizzato | Raggiungere il canale commerciale da ogni configuratore abilitato | `resources/views/components/frontend/configurator-quote-banner.blade.php` |
| 12 | Pianificata | Posizionamento grafico del logo prima dell’ordine | Spostare la grafica su più posizioni e cambiare colore conservando l’anteprima | `Livewire/Frontend/PositionerMockup.php` |
| 13 | Esclusa | Variante della procedura guidata a passi | Verificare che i passi desiderati manchino davvero in Go e che il totale resti identico | `Livewire/Frontend/StepProductConfigurator.php` |
| 14 | Esclusa | Prodotti tipografici con carte, formati, colori e finiture | Riprodurre un preventivo tipografico campione fino all’ordine | `Livewire/Frontend/TypographyConfigurator.php`, `Services/TypographyService.php` |

## Ordini, logistica e contabilità

| ID | Stato | Funzione candidata | Prova di accettazione | Evidenza Shop 2 |
|---|---|---|---|---|
| 15 | Implementata in F1 | Ordine scaricabile in PDF | Solo i soggetti autorizzati scaricano i dati della revisione corretta | `routes/admin.php`, `routes/web.php` |
| 16 | Implementata in F1 | Documenti commerciali allegati all’ordine | Caricare, classificare e scaricare il file corretto con permessi verificati | `Services/OrderDocumentService.php` |
| 17 | Pianificata | PayPal | Una sola acquisizione anche al ritorno ripetuto e gestione dell’annullamento | `Services/PayPalService.php` |
| 18 | Esclusa | Zone e supplementi di spedizione a peso | Verificare destinazione, soglia gratuita e costo sotto e sopra 1 kg | `Models/ShippingMethod.php`, `Livewire/Admin/ShippingZoneManager.php` |
| 19 | Esclusa | Aggiornamenti automatici dai corrieri BRT e Poste | Un evento ripetuto non genera una seconda consegna o notifica | `Services/Shipping/Tracking/` |
| 20 | Esclusa | Trasferimento ordini a Fatture in Cloud | Verificare anagrafica, IVA, pagamenti e reinvio dello stesso ordine | `Services/FattureInCloud/FattureInCloudOrderImporter.php` |
| 21 | Esclusa | Esportazione XML degli ordini | Il sistema destinatario legge un ordine con varianti, stampa e imposte | `Services/XmlExportService.php`, `routes/admin.php` |

## Cataloghi esterni, scambio dati e integrazioni

| ID | Stato | Funzione candidata | Prova di accettazione | Evidenza Shop 2 |
|---|---|---|---|---|
| 22 | Esclusa | Importazione e aggiornamento Camac | Ripetere un lotto senza duplicare prodotti o varianti | `Services/Distributors/CamacApiService.php` |
| 23 | Esclusa | Importazione e aggiornamento Basic | Ripetere un lotto senza perdere le modifiche locali previste | `Services/Distributors/BasicApiService.php` |
| 24 | Esclusa | Flussi Torregrossa FTP web_art e web_full | Riprendere un file interrotto e riconciliare SKU e quantità | `Console/Commands/SyncWebArt.php`, `Console/Commands/ImportProductVariantsFromWebFull.php` |
| 25 | Esclusa | Stock TH Clothes | Aggiornare solo gli SKU riconosciuti e segnalare gli scarti | `Console/Commands/ImportThClothesStocks.php` |
| 26 | Esclusa | Invio ordini Torregrossa via FTP | Riprovare un invio fallito senza duplicare l’ordine | `Services/TorregrossaOrderExportService.php`, `Services/TorregrossaFtpExportService.php` |
| 27 | Esclusa | Importazione listini e sconti cliente da file | Convalidare cliente, variante e valuta, riconciliare con 01 o 02 | `Console/Commands/ImportCustomerVariantPrices.php`, `Console/Commands/ImportCustomerDiscounts.php` |
| 28 | Esclusa | Sincronizzazione delle sole giacenze varianti Koala | Simulare SKU mancanti e conservare prezzi e testi | `Console/Commands/SyncKoalaVariantStock.php` |
| 29 | Esclusa | Importazione storica da Magento | Migrare un campione senza doppioni, solo se esiste ancora una sorgente | `Console/Commands/ImportMagentoProducts.php` |
| 30 | Pianificata | Esportazione prodotti CSV, JSON o XML per cliente | Confrontare formati, prodotti visibili e prezzi autorizzati | `Services/ProductExportService.php` |
| 31 | Esclusa | File giacenze CSV scaricabile | Verificare freschezza, autorizzazioni e righe per variante | `Console/Commands/GenerateStocksFile.php`, `routes/web.php` |
| 32 | Esclusa | API B2B con token cliente | Autorizzare e revocare accesso a catalogo, stock, ordini e PDF del cliente | `routes/api.php`, `Livewire/Admin/CustomerApiTokenManager.php` |

## Marketing e assistenza

| ID | Stato | Funzione candidata | Prova di accettazione | Evidenza Shop 2 |
|---|---|---|---|---|
| 33 | Esclusa | Preferenze cookie e consenso al tracciamento | Verificare rifiuto, modifica, revoca e comportamento dei tag | `Livewire/Frontend/CookieBanner.php`, `resources/views/components/google-consent-mode.blade.php` |
| 34 | Esclusa | Eventi e-commerce e conversioni GA4 | Separare gli store e verificare un solo acquisto per ordine | `Services/Analytics/ShoppingEvents.php`, `Services/Analytics/ConversionLedger.php` |
| 35 | Esclusa | Dashboard di riconciliazione GA4 e ordini | Evidenziare differenze di importo e ordini assenti per singolo negozio | `Livewire/Admin/AnalyticsDashboard.php`, `Services/Analytics/AnalyticsReports.php` |
| 36 | Esclusa | Newsletter, disiscrizioni e statistiche di apertura e clic | Un destinatario disiscritto resta escluso dalla campagna successiva | `Livewire/Admin/NewsletterManager.php`, `Services/NewsletterTrackingService.php` |
| 37 | Pianificata | Recensioni post-consegna e moderazione | Inviare un invito e moderare recensioni di ordine e prodotti | `Services/ReviewRequestService.php`, `Livewire/Admin/Reviews/` |
| 38 | Esclusa | Chat interna con operatore e allegati | Verificare separazione delle conversazioni e accesso agli allegati | `Livewire/Frontend/LiveChatWidget.php`, `Livewire/Admin/ChatDashboard.php` |
| 39 | Pianificata | Collegamento WhatsApp | Aprire il contatto configurato per il negozio corretto | `Livewire/Frontend/WhatsappChat.php` |
| 40 | Pianificata | Pagina contatti con modulo di richiesta | Verificare validazione, destinatario del negozio ed esito inviato al cliente | `Livewire/Frontend/Pages/ContactPage.php` |

## Contenuti e strumenti

| ID | Stato | Funzione candidata | Prova di accettazione | Evidenza Shop 2 |
|---|---|---|---|---|
| 41 | Esclusa | Homepage a sezioni riordinabili | Personalizzare l’ordine dei blocchi per negozio | `Livewire/Admin/HomepageLayoutManager.php` |
| 42 | Pianificata | Collegamenti personalizzati nel menu | Inserire e ordinare una destinazione interna e una esterna | `Livewire/Admin/MenuCustomLinkManager.php` |
| 43 | Pianificata | FAQ gestite dal pannello | Pubblicare e riordinare domande senza intervenire sui template | `Livewire/Admin/FaqManager.php` |
| 44 | Pianificata | Area download per il cliente | Pubblicare un file e verificare che la visibilità segua i permessi | `Services/DownloadAreaService.php`, `Livewire/Frontend/Pages/DownloadAreaPage.php` |
| 45 | Pianificata | SEO avanzata con dati strutturati e file llms.txt | Esporre solo contenuti pubblici del dominio nella lingua corretta | `Services/Seo/SchemaBuilder.php`, `routes/web.php` |
| 46 | Esclusa | Programmazione e gestione backup dal pannello | Verificare stato, esito e accesso per negozio prima di concedere operazioni di ripristino | `Livewire/Admin/ScheduledBackupManager.php`, `Services/BackupService.php` |
