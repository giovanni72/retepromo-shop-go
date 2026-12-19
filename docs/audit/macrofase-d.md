# Macrofase D · Preparazione del pilota

[Indice](README.md) · [Misure precedenti](macrofase-c.md) · 19 dicembre 2026

Le prove usano la VM Ubuntu 24.04 ARM64 di OrbStack con 17 CPU logiche, un cluster PostgreSQL 16 separato su loopback, shared_buffers 1 GiB, JIT e parallelismo della singola query disattivati. Binari Go compilati per Linux ARM64. Nessuna attivazione nella preview. Le verifiche sui commit riguardano il codice locale. Il ramo main è pubblicato senza tag e con esclusione della CI su push.

## D1 · Prima pagina del catalogo

La migrazione 000131 aggiunge un indice su stato, ordinamento, nome minuscolo e ID. In [listingPage](../../support/storefront/listing.go) il conteggio e la lettura ordinata possono usare piani distinti sullo stesso snapshot. Il conteggio esatto verifica ancora la visibilità di tutti i prodotti. Il percorso si applica alla prima pagina senza filtri, senza traduzione inglese e con tabella dei colori vuota. Negli altri casi si conserva la selezione materializzata che condivide il lavoro con le faccette. Un solo colore registrato esclude l'ottimizzazione per quel catalogo.

**Audit.** Passati 18 test di vetrina su Ubuntu, inclusa la nuova regressione su ordinamento, parità, bozza esclusa, totale e pagina oltre il limite. Con auto_explain su 10.000 prodotti il ramo ordinato ha letto 21 righe tramite catalog_products_public_order. L'indice aggiunge costi di spazio e scrittura. La migrazione va pianificata con scritture ferme su ogni database. Prima dell'attivazione verificare la compatibilità del binario di rientro con la nuova migrazione secondo la [procedura B](consolidamento.md).

## D2 · Confronto della prima pagina

[BenchmarkPublicCatalog](../../tests/feature/catalog_benchmark_test.go) sul sorgente 38b8f5e con il solo benchmark aggiunto, su 01dda38 e sulla correzione D2. Eseguire il binario Linux di tests/feature con `-test.run '^$' -test.bench '^BenchmarkPublicCatalog$/^100000$' -test.benchtime=100x`, sostituendo la taglia e usando un database di test distinto per ogni misura. Dieci varianti per prodotto, 20 categorie, ANALYZE, un GET di riscaldamento e 100 GET sequenziali per cella. Tempi in ms del client feature, inclusi controlli su totale, primo e ventunesimo prodotto. Asset Vite assenti nel banco di prova, con avvisi su entrambe le versioni. Il test esclude SSR, rete, concorrenza e download degli asset. I tempi HTTP della fase C appartengono a un altro protocollo.

| Prodotti | P50 base | P95 base | P99 base | P95 D1 | P50 D2 | P95 D2 | P99 D2 |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 1.000 | 3,74 | 7,32 | 7,86 | 8,57 | 4,13 | 8,46 | 11,36 |
| 10.000 | 12,59 | 17,98 | 18,55 | 22,76 | 13,29 | 18,98 | 19,78 |
| 50.000 | 41,90 | 47,31 | 49,82 | 39,49 | 34,55 | 40,88 | 41,92 |
| 100.000 | 89,60 | 94,47 | 96,57 | 71,46 | 67,77 | 74,58 | 76,27 |

**Audit e correzione.** D1 penalizzava i cataloghi piccoli. D2 riserva il nuovo piano a una stima PostgreSQL di almeno 50.000 righe. Le statistiche possono essere datate e contano anche le bozze. Influenzano solo il piano. I totali reali restano esatti. Il P95 finale migliora del 21% a 100.000 e del 14% a 50.000. Rimane circa 1 ms aggiuntivo nei due casi piccoli. Una serie per taglia, con preparazioni parzialmente sovrapposte sulla VM, non isola variazioni di questa entità. Ripetere sul catalogo reale prima di estendere il piano ai colori. Passati i 18 test di regressione e 1.200 richieste verificate. Gli ID delle fixture sono espliciti per tollerare sequenze già avanzate.

## D3 · Pool per dominio

Un processo HTTP con GOMAXPROCS=2 e DB_MAX_CONNECTIONS variabile sulla VM. Database dedicato di 1.000 prodotti e 10.000 varianti. Dodici client Go su loopback, mix Inertia 30% lista, 20% ricerca, 40% scheda e 10% carrello. Un secondo di riscaldamento e otto di misura, riavvio a ogni riga. Verificati stato 200, JSON e componente. Il conteggio delle connessioni PostgreSQL subito dopo ogni finestra coincide col limite impostato.

| Pool web | Richieste | req/s | P50 ms | P95 ms | P99 ms |
|---:|---:|---:|---:|---:|---:|
| 2 | 4.424 | 552 | 20,44 | 37,77 | 44,57 |
| 4 | 6.572 | 821 | 14,14 | 23,12 | 28,65 |
| 8 | 10.010 | 1.250 | 9,55 | 13,95 | 16,33 |
| 6 | 8.455 | 1.056 | 11,24 | 16,61 | 19,75 |
| 4 ripetuto | 6.861 | 856 | 13,49 | 22,36 | 27,30 |

**Audit.** Zero errori. Sei test Ubuntu superati su limiti, coda e isolamento, incluso TestPilotPoolBudget. La prova isola il pool web e non misura contesa tra 50 processi né il lavoro dei pool amministrativi. Mantenere 4 per i domini ordinari, provare 8 su un solo dominio caldo e confrontare P95, saturazione e attesa anche sugli altri domini. [Profilo del pilota](../negozi.md#profilo-del-pilota). Nessun cambiamento globale ai negozi esistenti.

## D4 · Configuratore prodotto e mockup

Binario Linux di tests/feature con -test.v e -test.count=101, selezionando con -test.run i cinque casi esatti della tabella. Esecuzione sequenziale su Ubuntu, database PostgreSQL del laboratorio, motore delle regole tramite socket locale, posta simulata. Scartata la prima esecuzione per caso. Il tempo Go copre preparazione, più richieste e asserzioni e ha risoluzione di 10 ms. I percentili si riferiscono a scenari completi, non al tempo di una singola chiamata o del browser.

| Scenario | Casi | P50 ms | P95 ms | P99 ms | Max ms |
|---|---:|---:|---:|---:|---:|
| TestConfiguratorModuleMatchesCatalog | 100 | 390 | 420 | 540 | 590 |
| TestConfiguratorNative | 100 | 100 | 110 | 150 | 180 |
| TestOrderMockupReview | 100 | 180 | 190 | 200 | 320 |
| TestConfiguratorPrintRuns | 100 | 170 | 190 | 230 | 260 |
| TestConfiguredQuoteAppliesDestinationTaxToNetPrintAndGoods | 100 | 50 | 60 | 70 | 80 |

**Audit.** Tutte le 505 esecuzioni di primo livello sono passate. La prova [mockup](../../tests/feature/order_mockups_test.go) copre invio, nuove versioni, conferma, link superati, riapertura, rimozione e cambio della revisione commerciale. La parità col catalogo è lo scenario più lungo ma comprende anche le condizioni di indisponibilità simulate. Nessuna deduzione sui tempi percepiti da questi test.

## D5 · Carico misto su Ubuntu

Cinque minuti continuativi. Vetrina su loopback con pool 4, GOMAXPROCS=2 e sei client con il mix D3. In parallelo quattro processi Linux ripetono in blocchi da dieci i casi elencati sotto. Ogni processo usa una base di test distinta sullo stesso PostgreSQL. Il test di coda accoda due messaggi, esegue queue:work fino a svuotamento e verifica consegne simulate e assenza di job falliti. Il test di import verifica ripresa e deduplicazione delle ricevute. Una sessione preliminare per processo è esclusa e tutti i blocchi avviati entro il termine sono inclusi.

| Scenario | Casi | P50 ms | P95 ms | P99 ms | Max ms |
|---|---:|---:|---:|---:|---:|
| TestOrderMockupReview | 1390 | 210 | 270 | 280 | 310 |
| TestCatalogSourceImportResumesAndDeduplicatesUsingSourceReceipts | 4990 | 60 | 90 | 90 | 120 |
| TestCheckoutOrderRechecksTotalAndCommitsOnlyOnce | 1760 | 160 | 220 | 240 | 310 |
| TestSharedWorkerDeliversAdminAndShopMail | 12170 | 20 | 50 | 60 | 70 |

**Audit.** 20.310 scenari completati, nessun blocco fallito. In parallelo la vetrina ha servito 217.533 richieste valide senza errori, 725,1 req/s, P50 7,92 ms, P95 13,20 ms e P99 16,83 ms. In 60 rilevazioni ogni circa cinque secondi il server web è passato da 36,5 MiB RSS dopo il primo intervallo a 37,6 MiB nell'ultimo, con massimo 38,8 MiB. Massimo di 13 connessioni client su tutto il cluster, 6 attive, esclusa la sonda. Durante la misura sono stati preparati anche il modulo Stripe e una sessione di test e sono stati copiati gli strumenti di ripristino.

La prova misura la contesa di CPU e I/O sulla stessa macchina. Le transazioni di test sono annullate a fine scenario. Restano da validare la crescita dello storico, i lock su articoli condivisi, l'accumulo delle code in un singolo negozio e il carico di almeno un'ora sulla VPS prima di assegnare 50 negozi stabili.

## D6 · Ordine con modulo Stripe installato

Sandbox temporanea dedicata con scadenza indicata al 26 dicembre 2026. Profilo CLI separato e [carta sintetica di test](https://docs.stripe.com/testing). Nessun addebito reale. È stato compilato per Linux sul Mac e avviato su Ubuntu il modulo Stripe del progetto, impacchettato come 1.0.0 di laboratorio, installato con verifica del manifest e abilitato in una directory privata. Il client dell'applicazione comunica sul socket Unix. Il negozio di prova era autonomo, senza dati o moduli di altri tenant.

1. Preparare una base vuota migrata e un modulo in modalità test secondo il [README](../../README.md). Usare credenziali e segreto webhook della stessa sandbox. Avviare il listener prima del checkout.
2. Riprendere la preparazione EUR del [test locale](../../tests/feature/shop_online_payments_test.go) in una copia isolata, usando il modulo reale al posto del gateway simulato e un database persistente di laboratorio. Attivare ritiro e carta, creare un cliente sintetico e ordinare due articoli da 12,20 €. Ripresentare il token di riepilogo e verificare un solo ordine.
3. Aprire il checkout ospitato in Chromium dopo il controllo di dominio, sessione di test e importo. Un primo controllo del banco di prova ammetteva solo il percorso /c/pay/. La sandbox ha usato /g/pay/. La prima sessione inutilizzata è stata fatta scadere prima della prova completata.
4. Inoltrare con Stripe CLI al ricevitore isolato, conservando corpo e firma originali. Ripresentare due volte checkout.session.completed attraverso il client HTTP di test alla rotta /api/payments/stripe/webhook e avviare la riconciliazione dopo ogni consegna. Ripetere per refund.created dopo la doppia richiesta amministrativa di rimborso.

| Controllo | Esito |
|---|---|
| Ordine e incasso | Un ordine, tentativo paid, EUR 2.440 centesimi e una ricevuta iniziale |
| Notifiche duplicate | Quattro risposte 204, due eventi persistiti |
| Rimborso | Un record nel negozio e un solo rimborso succeeded di 2.440 centesimi confermato anche tramite API Stripe |
| Stato finale | Pagamento ordine refunded, ordine cancelled, ricevuta di rimborso registrata |
| Stock | 6 → 4 → 6, due movimenti |

**Audit.** TestDSandbox superato nel banco temporaneo. Il tempo include l'attesa dell'operatore e non è una misura di latenza del provider. Gli eventi charge.refunded e refund.updated sono stati ricevuti dalla CLI ma non reiniettati in questo scenario. La prova copre il gestore dell'app e la deduplicazione. Restano esclusi ingresso HTTPS pubblico, consegna SMTP e instradamento del tenant SaaS gestito. Listener e modulo di laboratorio arrestati. Nessun identificativo di pagamento, payload o chiave è incluso nel repository.

## D7 · Monitoraggio del pilota

Il resoconto SaaS ogni 30 secondi conserva i campi esistenti. Il livello sale a WARN con almeno un rifiuto o fallback SSR, oppure con almeno 100 campioni e P95 di almeno 300 ms. La latenza è calcolata sui più recenti 2.048 campioni al massimo. Per i pool con budget positivo si segnala anche il margine pari a zero. La soglia temporale è una proposta per il pilota, da ricalibrare sul traffico reale. Le soglie riguardano il processo SaaS e includono percorsi diversi.

| Avviso nel registro | Prima verifica operativa |
|---|---|
| SaaS traffic con rejected positivo | Controllare dominio, attesa, limite di concorrenza e risposte 429 |
| SaaS traffic con ssr_fallbacks positivo | Controllare renderer, timeout, log e HTML effettivo |
| SaaS traffic con p95_us elevato | Confrontare P99, code e attesa dei pool su finestre consecutive e isolare il percorso lento |
| SaaS database pools con headroom nullo o negativo | Sospendere nuove assegnazioni e ricalcolare pool e riserva del nodo |

Il [workflow SaaS](../../.github/workflows/saas.yml) mantiene i trigger esistenti e la verifica alle 03:17 UTC. Aggiunti download e verifica dei moduli Go, npm run check e controllo delle variazioni dei file delle dipendenze dopo i test. La verifica di integrità non copre gli avvisi di sicurezza dei fornitori. Gli avvisi operativi restano nel registro locale, senza invii esterni.

**Audit.** In Ubuntu passati sei test su renderer, pressione, attesa e budget, compresi i limiti di 99/100 campioni e 299.999/300.000 microsecondi. Osservato WARN per una richiesta rifiutata. Passati anche il race detector mirato sul Mac, go mod verify, npm run check e la lettura YAML dei due job. La prima suite completa ha trovato un errore nella simulazione di aggiornamento di TestShopNetwork. D1 aveva aggiunto l'indice ma il test conservava la relativa migrazione nella ricostruzione del database storico. Corretto il caso di test per rimuovere entrambi e verificare la ricreazione dell'indice dopo l'aggiornamento.

Dopo la correzione sono passati go vet ./... e go test -count=1 ./... su 29 pacchetti con test, compresa la rete SaaS. Le prove condizionali che richiedono ambienti esterni mantengono i propri prerequisiti.

## D8 · Recupero del negozio con ordine rimborsato

In assenza di un host esterno autorizzato si è usata una seconda Ubuntu 24.04 ARM64 su OrbStack, 4 CPU e 8 GiB. La [prova C6](macrofase-c.md) copriva l'intera rete con un backup fisico. D8 verifica il ripristino logico del singolo negozio di D6 con [shop-recovery](../../cmd/shop-recovery), PostgreSQL 16.16 e un database vuoto da template0. La VM di destinazione aveva già binari e asset. Il cluster sorgente è stato arrestato prima del ripristino.

| Passaggio | Tempo osservato |
|---|---:|
| Backup e verifica integrata, tar di 931.840 byte | 71 ms per il backup e 2 ms per il tar |
| Estrazione, verifica e ripristino riuscito | 1 + 2 + 479 ms |
| Dall'estrazione riuscita al confronto SQL e media | 508 ms |
| Dall'estrazione riuscita alla lista e alla readiness | 706 ms |

Questi intervalli riguardano un archivio minimo. Escludono il primo tentativo, la preparazione, la reinstallazione del modulo e il ritorno operativo dei pagamenti. Non rappresentano il tempo di ripresa di un negozio commerciale.

**Audit dei dati.** Confrontati conteggi e impronte SHA-256 delle righe complete ordinate e serializzate in JSONB prima della copia, dopo il ripristino e dopo i controlli applicativi. Corrispondenza su tutte le nove tabelle.

| Contenuto | Righe |
|---|---:|
| migrations | 136 |
| shop_orders | 1 |
| shop_payment_attempts | 1 |
| shop_payment_events | 2 |
| shop_payment_refunds | 1 |
| shop_order_receipts | 2 |
| shop_order_stock_movements | 2 |
| catalog_products | 1 |
| media_files | 1 |

Controllata separatamente l'impronta dell'originale PNG di prova. Il campione copre l'archivio media del catalogo. Il recupero dei file di produzione e delle grafiche dei clienti richiede un esercizio dedicato.

**Due controlli da aggiungere alla procedura operativa.**

1. Verificare che pg_restore funzioni nell'ambiente ridotto usato dal servizio. Nel primo tentativo il client estratto localmente dipendeva da LD_LIBRARY_PATH e non trovava libpq. La destinazione era ancora vuota. Installate le librerie Ubuntu necessarie sulla sola VM temporanea, si è ripartiti dalla stessa copia verificata.
2. Verificare i pagamenti anche con readiness positiva. Il primo doctor segnalava l'assenza del metodo italiano. Reinstallato separatamente il pacchetto Stripe dopo confronto di impronta e manifest, ripristinata la configurazione di test e avviato il servizio. Secondo doctor con otto controlli OK. Lista, scheda prodotto e readiness verificate. Worker avviato fino a coda vuota, zero job pendenti e zero falliti. Nessun nuovo addebito e nessuna consegna esterna. Il pacchetto e le sue credenziali richiedono custodia separata dal backup del negozio.

## Decisione dopo D8

**Pilota controllato consigliato.** Definire le soglie sulla VPS candidata, ripetere il carico per almeno un'ora con dati persistenti, varianti colore e articoli condivisi. Verificare ripristino da un archivio esterno al Mac, tempi di indisponibilità e perdita massima ammissibile prima di estendere il servizio. La migrazione 000131 richiede una finestra di manutenzione e un binario di rientro compatibile. Le prove non autorizzano automaticamente il rilascio.

I servizi temporanei sono stati fermati e sono stati rimossi VM aggiuntiva, archivi locali e credenziali di test. La preview esistente risponde ready sulla porta 8000. Nessuna modifica applicata ai database della preview, nessuna attivazione di release e nessun canale di allarme esterno configurato.
