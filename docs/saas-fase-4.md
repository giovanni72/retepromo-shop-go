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
