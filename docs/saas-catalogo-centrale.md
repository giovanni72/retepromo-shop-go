# Catalogo centrale nel pannello SaaS

## Consultazione

Apri **Catalogo centrale → Prodotti** nel pannello operatori. Il catalogo è consultabile anche senza permessi di pubblicazione. Il selettore raggruppa i marchi disponibili nel catalogo centrale. All’apertura hanno precedenza i cataloghi con elenchi importati. Selezionando un marchio si apre il catalogo di provenienza con il filtro già applicato. La lista condivisa propone 25, 50, 100 o 500 prodotti e salva le colonne centrali nel browser.

- **Prodotti** mostra immagini, modello, varianti, categoria, marchio, costo netto rivenditore, listino netto di riferimento e disponibilità indicativa. Per i prodotti con varianti, la disponibilità è la somma delle varianti attive. Il costo e il listino della riga sono quelli della scheda base.
- **Negozi** nella tabella apre le associazioni dell'articolo. Sono contate le offerte abilitate e non ritirate del nodo corrente, comprese le bozze. Sono distinti stato del negozio, stato della scheda e revisione locale. Il controllo esclude i negozi in preparazione e segnala eventuali letture incomplete. Un prodotto scollegato è privato e non figura tra le associazioni.
- **Categorie** mostra la gerarchia importata. **Marchi** apre i prodotti del marchio. **Colori** consente di consultare le palette. Lo storico riporta le revisioni pubblicate.
- **Listini e varianti** dà accesso ai prezzi per SKU, colore e taglia. **Libreria immagini** permette di sfogliare le copertine e aprire la galleria della scheda.
- **Storico revisioni** distingue le ultime 50 importazioni e correzioni pubblicate. Le date sono in UTC.

## Correzione di una scheda

1. Apri un prodotto per accedere alle schede di modifica. Se appare **Sola lettura**, controlla la configurazione dell'operatore.
2. Modifica nome e descrizione italiani, categoria, costo o listino. Gli importi sono netti nella valuta del fornitore. Sono accettati punto e virgola come separatori decimali. Gli importi delle varianti sono indipendenti da quelli della scheda base. Un listino vuoto può impedire il calcolo dei prezzi basati sullo sconto.
3. Controlla il riepilogo, scegli **Verifica modifiche** e **Conferma pubblicazione**. Ogni ulteriore modifica richiede di confermare nuovamente. Se una pubblicazione concorrente ha cambiato la revisione del fornitore, ricarica la scheda prima di riprovare.
4. Verifica lo storico. Le sincronizzazioni dei singoli negozi applicano la nuova revisione rispettando assortimenti, personalizzazioni locali e politiche di prezzo. Nel pannello **Negozi** puoi verificare **Risorse e sincronizzazione** e avviare **Sincronizza una pagina**. Per la logica di approvazione consulta la [guida ai prezzi](saas-fase-5.md).

Una correzione pubblica una revisione completa e riutilizza i riferimenti agli oggetti esistenti. Non cambia la data della rilevazione delle scorte. Le revisioni precedenti rimangono consultabili dal sistema per le offerte già collegate e i ripristini. L'identificativo tecnico della correzione registra l'impronta dell'operatore e un codice casuale. Nella demo il certificato del proxy è condiviso.

## Importazioni Koala

Prima di abilitare la coda esegui `catalog:init` con il ruolo di migrazione per aggiungere la tabella delle richieste. Configura `CATALOG_IMPORT_SUPPLIERS` con i codici autorizzati separati da spazi sia per l’operatore sia per il processo di importazione. I profili privati sono esclusivi del secondo processo. Imposta `CATALOG_IMPORT_ROOT` a una directory assoluta 0700 con un file 0600 per fornitore denominato `CODICE.json`, secondo il [formato del connettore](saas-fase-3.md). Usa il modulo firmato attivo e il ruolo di scrittura del catalogo. Esegui `catalog:process-imports` periodicamente, ad esempio ogni minuto. Il comando estrae una richiesta per volta. Ogni profilo può avere una sola richiesta in corso. Per ridurre il rischio di ritiri involontari configura il conteggio atteso nel profilo.

### Dal pannello SaaS

1. Apri **Importazioni Koala**. Esegui separatamente **Categorie**, **Marchi** e **Colori**. Ogni operazione sostituisce il rispettivo elenco centrale in una transazione. Una risposta vuota o non valida lascia intatto l’elenco precedente. I filtri di consultazione non limitano queste tre importazioni. La palette accetta fino a tre codici esadecimali validi per riga. I nomi di file delle texture vengono ignorati.
2. In **Prodotti e immagini** usa **Leggi prodotti da Koala**. La lettura prepara un’anteprima privata senza pubblicare. Una nuova lettura invalida la selezione precedente. Seleziona un marchio intero oppure cerca per modello, ID, nome o SKU e spunta i singoli prodotti anche su più pagine.
3. Scegli copertine, gallerie, immagini delle varianti e loghi. Per i singoli prodotti puoi caricare fino a dodici miniature per volta e deselezionare foto specifiche. Disattivare un gruppo conserva i file già associati. Il connettore attuale non fornisce l’ID categoria nelle righe prodotto. Puoi assegnare alla selezione una categoria importata oppure usare la mappatura del profilo. Le assegnazioni esplicite restano valide anche dopo il riallineamento completo.
4. Conferma **Importa prodotti** e verifica l’esito in **Ultime operazioni**. La pubblicazione selettiva conserva gli articoli non selezionati e la data delle loro scorte. Solo **Riallineamento completo** importa l’intero profilo ignorando i filtri e può ritirare i prodotti assenti. Verifica prima il conteggio atteso. In caso di errore controlla i log del processo dedicato.
5. Il profilo limita le schede prodotto con `brands`. Per acquisire l’intero elenco dei marchi e dei colori anche se il profilo copre un sottoinsieme dei prodotti, imposta esplicitamente `"all_terms": true`. La lettura delle categorie è globale per la sorgente. Il nome tecnico del profilo serve a distinguere le provenienze degli ID e delle revisioni.

### Dal negozio

In **Catalogo → Catalogo centrale** il negoziante può importare l’albero delle categorie, scegliere un marchio e importarlo anche senza prodotti. Se sono disponibili colori può importare la palette. Le categorie e i marchi già presenti con lo stesso collegamento mantengono le modifiche locali. Per ottenere la gerarchia originale importa l’albero prima dei prodotti. Le palette vengono aggiornate su richiesta. Il negoziante può selezionare schede, varianti e immagini condivise e confermare l’assortimento. La modalità automatica copre l’intero catalogo di provenienza, anche oltre il filtro corrente. I file restano centrali. Le esclusioni sono locali al negozio.

Per aggiornare un’installazione esistente, arresta il vecchio processo di importazione prima di accodare richieste selettive. Esegui `catalog:init`, aggiorna i permessi e applica lo schema dei negozi tramite `ensureOffers` per aggiungere `shop_offers.hidden_images`. Il lettore dei negozi richiede `SELECT` su `catalog_terms`. All’avvio il controllo del ruolo rifiuta anche un permesso di lettura su una sola colonna delle due tabelle private. Consulta i [permessi del lettore](saas-fase-3.md) prima di riavviare il gateway. Riserva `catalog_import_preview` e `catalog_import_requests` ai processi centrali. Aggiorna binari, pannello, bundle client e SSR insieme.

Le personalizzazioni editoriali registrate con la nuova scheda prevalgono sul feed successivo per gli articoli ancora presenti. Costi e listini seguono il fornitore salvo blocco esplicito nella sezione Sincronizzazione. Le giacenze importate tornano al dato del fornitore. I prodotti creati manualmente restano nel catalogo. Le bozze centrali ritirano le offerte al completamento della sincronizzazione. Gli ordini storici restano invariati.

## Installazione e permessi

Usa i processi separati descritti nella [fase 6](saas-fase-6.md). Aggiorna insieme binario dell'operatore, binario del pannello e asset. Il frontend è un'app Vue e Inertia dedicata che riutilizza il tema e i componenti dell'amministrazione dei negozi.

1. Esegui `npm run build:panel`. Installa `storage/platform/panel.js` e `storage/platform/panel.css` nella directory di lavoro di `platform:panel`. Il processo carica i file in memoria all'avvio e li serve dopo i controlli mTLS. Se il bundle JS è assente resta disponibile il pannello HTML essenziale per gestire i negozi. Gli inviti monouso vengono mostrati in una risposta HTML separata dalla cronologia Inertia.
2. Configura `CATALOG_READER_URL` sul solo operatore tra i due processi. Anche i servizi dei negozi continuano a usare il loro accesso di lettura. Non passare URL del database al processo HTTP del pannello.
3. Per consentire la pubblicazione, crea un ruolo PostgreSQL dedicato senza privilegi amministrativi, senza appartenenze ad altri ruoli e senza privilegi di creazione. Esempio per il database centrale, adattando i nomi all'ambiente.

```sql
GRANT CONNECT ON DATABASE retepromo_catalog TO catalog_editor;
GRANT USAGE ON SCHEMA public TO catalog_editor;
GRANT SELECT, INSERT ON catalog_events, catalog_entries, catalog_objects, catalog_attachments, catalog_files TO catalog_editor;
GRANT SELECT, INSERT(id,supplier,actor,options) ON catalog_import_requests TO catalog_editor;
GRANT SELECT ON catalog_import_preview,catalog_terms TO catalog_editor;
```

4. Imposta `CATALOG_EDITOR_URL` esclusivamente nel processo `platform:operator`, con lo stesso host, porta e database del lettore e con l'utente dedicato. L'operatore verifica i privilegi all'avvio. Non usare il proprietario o il ruolo di importazione. Tutti gli operatori autorizzati di quel servizio possono pubblicare. Ometti la variabile per mantenere la sola lettura.
5. Riavvia operatore e pannello. Accedi con il certificato autorizzato e verifica `/catalog`. Per l'ambiente locale consulta la [guida OrbStack](saas-orbstack.md).

## Gestione unificata e collaudo

La lista Prodotti usa lo stesso componente dei negozi. Alla selezione multipla segue un riepilogo dei modelli, poi la conferma dell’intera revisione. Per assegnare un marchio nuovo, crealo da Organizzazione su una scheda e pubblica la revisione. Potrai quindi assegnarlo ad altre schede. Categorie, marchi, taglie, colori e specifiche sono derivati dalle schede del fornitore. I valori privi di prodotti associati non costituiscono un archivio separato.

**Nuovo prodotto** e **Duplica prodotto** propongono una bozza nel catalogo del fornitore selezionato. Occorre un catalogo iniziale già importato. Seleziona Pubblicato nella scheda Organizzazione per distribuirla. Usa la bozza per ritirare un articolo senza cancellare revisioni e ordini. La conversione fra prodotto semplice e configurabile può richiedere la verifica delle opzioni nei negozi già collegati.

Per le immagini sono ammessi JPEG, PNG e WebP, fino a 12 file e 5 MiB complessivi per salvataggio. Il proxy deve accettare richieste JSON fino a 8 MiB. Le immagini sono deduplicate per contenuto. I dati dei negozi hanno precedenza per SEO, specifiche e correlati. Inserisci le specifiche una per riga nel formato «Materiale: Cotone». I correlati centrali usano codici modello dello stesso fornitore e sono mostrati solo per prodotti pubblici e abilitati nel negozio senza selezione o regola locale. Slug e categorie aggiuntive centrali rimangono informazioni redazionali. Ogni negozio controlla i propri URL e la navigazione.

Per il collaudo avvia `bash scripts/test-platform-module.sh` con Docker, pg_dump e pg_restore disponibili. Il test usa tre negozi isolati, un connettore di prova e un modulo firmato temporaneo. Verifica pubblicazione concorrente, aggiornamento del feed, nomi locali, bozze, selezioni, prezzi e ordini. La [demo Ubuntu](saas-orbstack.md) include il fornitore dimostrativo e il profilo Koala locale `test-fruit-loom`. Il test automatico utilizza dati isolati. Per controllare una revisione in ritardo consulta la [procedura di diagnosi](guida-piattaforma-saas.md).
