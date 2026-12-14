# Fase 7 · Matrice di porting da RetePromo Shop 2

Confronto del 14 dicembre 2026 con il repository PHP locale `retepromo-shop2` al commit `650d30f2`. Inventario di 137 sorgenti Livewire e 110 file di servizi PHP, con verifica delle rotte admin, cliente, web e API. La matrice raggruppa le funzioni commerciali. Non equivale a una certificazione di parità o a una migrazione dei dati.

**Completa** indica che è disponibile il flusso specifico indicato. **Parziale** identifica una differenza da colmare. **Assente** indica che nel progetto Go esaminato manca un flusso equivalente. **Da riprogettare** identifica dipendenze dal vecchio modello di gestione o da contratti esterni. Le voci aperte restano lavoro di prodotto dopo il collaudo del nucleo vendibile. I nomi delle prove si riferiscono a `tests/feature/*_test.go`, salvo indicazione diversa.

| Ordine | Funzione Shop 2 | Stato | Corrispondenza Go, prova o lavoro residuo |
|---|---|---|---|
| 1 | Categorie, produttori, opzioni, attributi, colori, varianti e schede | Completa | Catalogo locale, `catalog_taxonomy`, `catalog_attribute_editor`, `catalog_options`, `catalog_variant_commerce`, `catalog_product_details` |
| 1 | Galleria, miniature, media e documenti | Parziale | Media locali e archivio comune verificati in `catalog_media` e `internal/platform/catalog_test.go`. Completare area download e pubblicazione documenti riservati |
| 1 | Ricerca, filtri, menu, prodotti correlati | Parziale | `shop_search`, `shop_taxonomy_pages`. Resta la gestione editoriale dei correlati e del menu avanzato |
| 2 | Costo, ricarico, prezzo fisso, sconto, quantità e IVA | Completa | `support/offerpricing`, `catalog_taxes`, `catalog_tax_zones` e prova integrata fase 5 |
| 2 | Strategie Futura, Gadjek e Torregrossa | Da riprogettare | Trasformare i criteri proprietari in regole e confrontare importi campione prima di importare i listini PHP |
| 2 | Coupon, sconti di gruppo, soglie | Completa | `customer_groups`, `admin_coupon_editor`, `shop_free_shipping` |
| 3 | Iscrizione, accesso, verifica, assistenza reset, anagrafiche, indirizzi e gruppi | Completa | `customer_auth`, `customer_fields`, `customer_email`, `customer_assisted_reset`, `admin_customer_records`, `shop_checkout_details` |
| 3 | Agenti e clienti associati | Assente | Definire visibilità ordini e attribuzione delle provvigioni per negozio |
| 3 | Ruoli e accessi amministrativi | Completa | `admin_access`, `admin_account`, `admin_password_reset` |
| 3 | Cambio store nel back office PHP | Da riprogettare | Il pannello centrale opera sul registro. Nessun accesso implicito ai dati dei commercianti |
| 4 | Carrello, mini carrello, varianti ordinarie, unione ospite e utente | Completa | `shop_cart`, `shop_cart_merge_recovery`, `shop_guest_cart_expiration` e prova su tre domini |
| 4 | Carrelli multipli salvati e gruppi stampa cliente | Assente | Definire duplicazione, scadenze, proprietà e ricalcolo delle configurazioni archiviate |
| 5 | Checkout ospite e registrato, indirizzi, paese e ricalcolo | Completa | `shop_checkout`, `shop_checkout_details`, `shop_checkout_native`, `shop_checkout_methods` |
| 6 | Ordini, revisioni, archivio, stati, spedizione e annullamento | Completa | `admin_order_archive`, `admin_order_drafts`, `admin_order_fulfillment`, `shop_order_references` |
| 6 | PDF commerciali, bozze grafiche e approvazione mockup | Parziale | Allegati ordine e ricevute presenti. Mancano il ciclo completo di revisione grafica e le esportazioni Shop 2 |
| 7 | Bonifico, contrassegno e registrazione incasso | Completa | `admin_manual_payments`, conferma fornitore e conservazione importi |
| 7 | Carta, rimborso, riconciliazione e webhook | Parziale | `shop_online_payments`, `shop_payment_elements`, `shop_payment_leases`. Gateway simulati. Serve associare le credenziali reali per singolo negozio. Nessuna chiave di pagamento centrale condivisa |
| 7 | PayPal | Assente | Implementare un modulo distinto e provarlo in sandbox |
| 7 | Consegna, ritiro, soglie e tracking | Parziale | `admin_checkout_method_revisions`, `admin_order_fulfillment`. Restano integrazioni dirette con i corrieri PHP |
| 8 | SMTP, conferme, avvisi ordine, pagamento e spedizione | Completa | `admin_smtp`, `admin_email_settings`, `auth_mail_queue`. Nessun invio reale nel collaudo |
| 8 | Chat, WhatsApp, recensioni, newsletter e tracciamento | Assente | Integrare separatamente per negozio, con destinatari e consensi dedicati |
| 9 | Quantità per variante, stampa per posizione, tecniche, formato, scaglioni e grafica | Completa | Pacchetto `product-configurator`, `product_customizations`, `configurator_module` e prova firmata |
| 9 | Tipografia con carte, finiture e formati, posizionatore mockup | Assente | Moduli separati dal configuratore abbigliamento |
| 10 | Preventivo neutro o stampato e inserimento nel carrello | Completa | `modules/product-configurator/ui`, prova firmata con due taglie e allegato per negozio |
| 10 | Bozze ordine amministrative e revisione | Completa | `admin_order_drafts`, `admin_order_drafts_native` |
| 10 | Preventivi salvati, riapertura e modifica in linea | Parziale | Confrontare `ConfiguratorCartEditService` e `MultiCartService` con il flusso di nuova configurazione |
| 11 | Importazione Koala, aggiornamenti, esclusioni, prezzi e immagini | Da riprogettare | Implementato il modello centrale delle fasi 3–5. Prima dell'uso commerciale riconciliare il feed reale con gli ID articolo e variante |
| 11 | Basic, Camac, TH Clothes, esportazioni Torregrossa, FTP e XML | Assente | Adattatori centrali in lettura separati dalle esportazioni private di ogni negozio |
| 12 | SEO, URL, indicizzazione e sitemap | Parziale | `handlers/shop/discovery`, sitemap multi-dominio verificata. Confrontare redirect storici, dati strutturati e SEO assistita |
| 13 | Pagine informative, banner, identità, homepage e lingue | Parziale | `information_pages`, `home_banners`, `storefront_languages`. Mancano editor layout completo, FAQ, popup e contatti equivalenti |
| 13 | Consensi cookie e strumenti esterni | Da riprogettare | Inventario degli strumenti del negozio e impostazioni prima di abilitare tracciamento |
| 14 | Dashboard, registro eventi e diagnostica | Parziale | `admin_dashboard`, `admin_operations`, `diagnostics`. Verificare report commerciali ed export rispetto ai clienti pilota |
| 14 | Backup, manutenzione, sincronizzazioni e risorse | Da riprogettare | Nuova gestione operatore verificata nelle fasi 2 e 6. Pianificazione periodica e politiche di conservazione da configurare per ambiente |
| 15 | API cliente in lettura, token, prodotti, categorie, marchi, ordini PDF e disponibilità | Assente | `routes/api.go` espone versione e webhook. Serve un contratto compatibile con `routes/api.php` e autorizzazioni per cliente |
| 15 | Fatture in Cloud e fatturazione commerciante | Assente | Credenziali e documenti separati dalla futura fatturazione degli abbonamenti SaaS |

## Prova su più negozi

- `bash scripts/test-store-pair.sh` ripete l'intera suite funzionale su due database PostgreSQL effimeri. Verifica le funzioni della base. Il test di isolamento usa invece lo stesso processo gateway con tre domini e ruoli PostgreSQL distinti.
- `bash scripts/test-platform.sh` prova i tre negozi senza pacchetto. `bash scripts/test-platform-module.sh` compila e firma un pacchetto di test con chiave effimera, verifica firma e manifest, lo installa in una directory temporanea e avvia il processo separato. Richiede Go, Node, OpenSSL, Docker e strumenti PostgreSQL compatibili. Il test non tocca il registro dei moduli installato dall'operatore.
- Il primo negozio acquista una variante ordinaria e riceve 404 sul preventivo. Il secondo e il terzo usano lo stesso pacchetto autorizzato separatamente dal pannello. Verificano il rifiuto della versione obsoleta, il preventivo neutro per 30 e 20 pezzi, la serigrafia sul fronte e il caricamento di due file di prova omonimi con contenuti differenti. Entrambi aggiungono anche una variante ordinaria e concludono il checkout. Gli ordini restano sospesi per conferma del fornitore. Nessun movimento di giacenza condiviso.

## Audit del 14 dicembre 2026

Nel primo allestimento il test riattivava direttamente in SQL una variante esclusa. Sostituito quel passaggio con la verifica della persistenza dell'esclusione dopo due sincronizzazioni e la riabilitazione tramite il servizio del catalogo. Ripetuti entrambi gli scenari, con modulo e senza modulo, con race detector e PostgreSQL 17. Superati anche la suite generale, vet e le due esecuzioni indipendenti della suite funzionale. I casi speciali che richiedono ambienti esterni restano separati. La matrice contiene 35 gruppi funzionali e indica esplicitamente le lacune rispetto al progetto PHP. I file e le chiavi usati per firmare il modulo sono temporanei. Nessun aggiornamento dei moduli installati.
