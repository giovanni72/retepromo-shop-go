# Fase 4 · Assortimento e schede

## Configurazione e uso

Eseguire nuovamente `catalog:init` per gli indici di ricerca e `tenant:migrate ID` in manutenzione per le tabelle delle offerte. Configurare il ruolo di lettura tramite CATALOG_READER_URL. La mappa facoltativa `categories` nel JSON del fornitore associa gli ID articoli alle categorie commerciali. Il modulo Koala esistente non include questa relazione nella pagina prodotti.

Con il permesso products.write il negoziante usa **Catalogo → Catalogo fornitori**. La ricerca considera modello, titolo italiano e titolo inglese. La selezione multipla riguarda la pagina visibile. Anteprima e conferma salvano le preferenze di quel fornitore. Il caricamento automatico inserisce anche le novità, mantenendo le esclusioni. La modalità manuale conserva gli articoli già selezionati. Le varianti si possono escludere singolarmente.

I nuovi articoli entrano in bozza senza prezzo pubblico. I codici locali sono deterministici per sorgente, fornitore e ID originali. I prezzi del fornitore restano centrali. Il prezzo di vendita e le regole commerciali sono oggetto della fase 5. Per l'aggiornamento usare lo scheduler per negozio della fase 3. Ogni esecuzione elabora fino a 100 riferimenti per fornitore e salva il cursore con le modifiche della pagina. Un cambiamento delle dimensioni delle opzioni, per esempio da sola taglia a colore e taglia, richiede verifica della struttura locale prima di applicare il nuovo schema.

Il normale editor permette prodotti propri e modifiche locali. Il ripristino di un campo riabilita il dato ereditato o il valore predefinito locale. Nome, marchio e categoria hanno una proiezione locale per filtri, navigazione e ricerca. Descrizioni e foto comuni vengono recuperate per revisione e gruppo di ID. Un file può essere servito solo se associato alla revisione e all'articolo pubblicato. Il catalogo è necessario per leggere contenuti ereditati. Un errore di lettura non cancella le offerte.

Lo scollegamento richiede conferma esplicita e media.write. Copia nella libreria privata le immagini ereditate, mantiene i valori personalizzati, acquisisce le descrizioni e lascia un prodotto indipendente in bozza con codici locali. L'esclusione evita che la successiva sincronizzazione automatica lo ricrei. Conservare il backup del singolo negozio e il catalogo centrale secondo le procedure delle fasi precedenti.

## Ritiri e rientri

Un prodotto assente alla fine della sincronizzazione completa passa in bozza con offerta ritirata. Al rientro dello stesso articolo il negoziante decide quando ripubblicare la scheda. Una variante temporaneamente assente conserva la precedente esclusione se riappare con lo stesso ID. Se il rincaro interessa solo una variante esclusa, il blocco del suo prezzo lascia pubblicate le altre varianti sicure. Vedi le [prove di rientro e sottocosto](saas-fase-5.md).

## Audit del 14 dicembre 2026

Verificati permessi lato server, isolamento tra tre account con ID ed email coincidenti, assenza dei costi di prova nelle risposte pubbliche, conferma e versioni delle modifiche, ripetizione del job, ripristino dei campi, copia delle immagini e regressioni single. Correzioni apportate durante la fase includono lettura separata della versione del prodotto, aggiornamento delle varianti nuove, ripristino dei riferimenti di categoria e marchio, verifica dei prezzi in pubblicazione singola e massiva e gestione dei caratteri speciali nella ricerca.

Prove con PostgreSQL 17 effimero e connettore Koala simulato. `bash scripts/test-platform.sh` verifica il pannello via HTTP, prodotto manuale con esclusione, modalità automatica, tre nomi diversi per lo stesso articolo, lista, dettaglio, sitemap con indicizzazione abilitata solo nei test, nuova variante e nome locale preservato, ripristino e distacco. I prezzi pubblici della prova sono dati di test inseriti direttamente. Controlli generali con `go test ./...`, `go vet ./...`, `npm run types:check`, `npm run check` e `npm run build:ssr`. Nessun collaudo visivo su domini reali, nessuna attivazione commerciale.

## Worker per nodo

Per distribuire grandi cataloghi eseguire `tenant:sync` con lo stesso ambiente SaaS del processo di pianificazione, compreso `CATALOG_READER_URL`. Il comando termina quando ha smaltito le pagine pendenti dei negozi attivi e non scaduti sul nodo. Programmarlo periodicamente con un servizio separato. Una seconda esecuzione sullo stesso nodo esce senza duplicare il lavoro se la prima detiene ancora il lock PostgreSQL.

1. Aggiornare insieme applicazione e operatore. Per ogni database esistente usare `tenant:maintenance ID`, attendere il rilascio delle connessioni, eseguire il backup e `tenant:migrate ID`, quindi `tenant:activate ID`. Vedi la [procedura di recupero](saas-fase-2.md). Prima della migrazione resta disponibile il percorso completo senza riuso e senza contatori.
2. Avviare il worker con `TENANT_SYNC_WORKERS=3` (predefinito, da 1 a 8). Il limite vale per i negozi contemporanei sul singolo nodo. Ogni turno elabora fino a dieci pagine da 100 riferimenti per fornitore e poi rimette in coda il negozio se necessario. Tra due turni ricontrolla lo stato e rilascia le connessioni. Ridurre la concorrenza se la latenza delle vetrine o le connessioni PostgreSQL aumentano troppo.
3. Dopo la verifica del servizio, impostare `TENANT_SYNC_DEDICATED=true` nel solo processo che invoca `tenant:schedule ID`. Lo scheduler mantiene eventi e attività ordinarie. Lasciare in funzione anche `tenant:work ID` per la coda del negozio e il processo centrale di importazione. Per tornare alla modalità precedente rimuovere il flag e disattivare il servizio dedicato. Il comando manuale `tenant:reconcile ID` continua a elaborare una pagina.
4. In **Negozi → Risorse e fornitori** confrontare revisione locale completata e ultima centrale. Il cursore rappresenta l'ultimo ID attraversato, non il numero di prodotti. I contatori di `shop_sync_status` indicano riferimenti esaminati e offerte riutilizzate. Tra gli esaminati rientrano anche prodotti non selezionati. La durata comprende le attese tra pagine a partire dalla prima transazione. Ripetere l'ispezione per aggiornare la vista. In caso di errore controllare il log del servizio per negozio e fornitore. Il prossimo ciclo riparte dall'ultima pagina confermata.

### Quando si evita il ricalcolo

Il centro pubblica ancora una revisione completa e il negozio ne esamina tutte le pagine. Per le offerte attive già sincronizzate, `shop_offer_sync` confronta l'impronta del contenuto centrale, la revisione del prodotto locale, le versioni di selezione, regole e impostazioni fiscali e la modalità di approvazione. La prima elaborazione crea il riferimento. Le successive possono aggiornare in blocco i riferimenti di revisione senza riscrivere la scheda o ricalcolare i prezzi identici.

Prezzi sospesi, eccezioni sottocosto, proposte in attesa, prezzi manuali preesistenti e offerte ritirate richiedono il percorso completo. Una modifica alle regole azzera l'avanzamento e forza il ricalcolo. Ogni pagina conferma le modifiche e il cursore nella stessa transazione. Il ritiro degli articoli mancanti avviene soltanto alla chiusura della revisione.
