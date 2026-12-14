# Fase 3 · Catalogo centrale

## Importazione

Per avviare un'importazione dal pannello segui la [configurazione della coda Koala](saas-catalogo-centrale.md). Il profilo descritto qui è comune al comando diretto e al processo che esegue le richieste in coda. La pubblicazione centrale precede la [sincronizzazione separata dei negozi](saas-fase-4.md).

Con SHOP_MODE=saas riservare CATALOG_WRITER_URL al processo di importazione. Creare un database PostgreSQL dedicato retepromo_catalog (eventuale suffisso di ambiente), eseguire `laravel catalog:init` come proprietario e concedere a un ruolo separato CONNECT al database, USAGE sullo schema public e SELECT su `catalog_events`, `catalog_entries`, `catalog_objects`, `catalog_files`, `catalog_attachments`, `catalog_retirements`, `catalog_terms` e `catalog_shared_variants`. Revocare eventuali privilegi sulle tabelle private `catalog_import_preview` e `catalog_import_requests`, incluse le singole colonne. Usare quel ruolo in CATALOG_READER_URL. La creazione revoca i permessi PUBLIC sul database. Il gateway rifiuta la presenza di CATALOG_WRITER_URL. Con SHOP_MODE=single resta attivo il flusso autonomo esistente.

Il comando `laravel catalog:import-koala /percorso/privato/fornitore.json ID_OPERAZIONE` richiede il modulo Koala verificato e abilitato in SHOP_MODULE_ROOT. Aggiornare insieme il modulo e il binario che ne legge le risposte. Il connettore deve restituire product_configurable_id, ora presente come id nel protocollo. Le varianti senza ID vengono rifiutate dal catalogo centrale. Non sono stati installati o pubblicati pacchetti.

Il file JSON 0600 per ciascun fornitore contiene i seguenti campi.

| Campo | Valore |
| --- | --- |
| supplier | Codice stabile del fornitore assegnato dall'operatore |
| brands | Elenco completo degli ID dei marchi Koala associati a quel fornitore |
| currency | Codice valuta a tre lettere maiuscole. Il campo price di Koala deve rappresentare il costo netto rivenditore |
| expected_products | Conteggio indipendente atteso, se disponibile. Zero lascia il controllo alla paginazione |
| database | host, port, database, username, password, tls_mode impostato a verify_identity, language_id |
| files | host, port, username, password, root_directory, tls_mode required o implicit, passive, timeout_seconds |
| document_root e documents | Facoltativi. Directory privata assoluta e mappa da ID articolo a elenco di percorsi relativi dei documenti. Koala espone le immagini tramite il modulo |

Ogni esecuzione acquisisce un catalogo completo per fornitore. Omettere un marchio prima presente equivale a ritirarne i prodotti. Usare la stessa chiave operazione solo per ripetere una richiesta identica. Una nuova acquisizione richiede una nuova chiave. Non usare durante modifiche concorrenti della sorgente se serve un'istantanea coerente tra pagine. Il connettore legge pagine in transazioni distinte.

## Pubblicazione e recupero

La transazione di importazione serializza gli scrittori per ordinare gli eventi. Una pagina incompleta, un cursore incoerente, un file mancante o un costo invalido annullano l'intera acquisizione. La chiave logica combina sorgente, fornitore e ID articolo originale. L'ID originale di variante è relativo al prodotto. Lo SKU può cambiare. Le schede identiche e i file identici sono deduplicati per SHA-256. Gli originali, le miniature e gli allegati risiedono una sola volta nel database comune. Le versioni storiche restano disponibili. Il ripristino verifica le revisioni dichiarate nel backup anche sul database centrale.

Eseguire `laravel tenant:migrate ID` in manutenzione sugli store preesistenti. Con CATALOG_READER_URL, `laravel tenant:schedule ID` ogni minuto recupera gli eventi successivi e a mezzanotte UTC rilegge l'intera sequenza. `laravel tenant:reconcile ID` recupera anche eventuali lacune su richiesta. Ogni negozio riceve solo numero di revisione, sorgente, fornitore e data di consegna. L'applicazione delle preferenze di assortimento segue in fase 4.

## Audit del 14 dicembre 2026

Verificati isolamento del lettore, accesso al modulo, identità delle varianti, integrità della pubblicazione, conservazione storica, deduplicazione e ripetibilità. Correzioni apportate durante la fase comprendono recupero di eventi intermedi mancanti, separazione dei comandi di sospensione dal catalogo, controllo degli ID originali, verifica dei riferimenti al ripristino e disabilitazione delle rotte Koala locali nel gateway SaaS.

Prove con `bash scripts/test-platform.sh`, `go test ./...` e `go vet ./...`. PostgreSQL 17 effimero con tre negozi e catalogo reale di test. Connettore Koala simulato. Verificati interruzione alla seconda pagina, conteggio errato, ritiro di un articolo, accesso alla revisione precedente, prezzo decimale invariato, immagini e PDF duplicati, recupero di un evento rimosso e ripristino del negozio. Nessun accesso ai sistemi del fornitore. Restano da misurare sul volume reale durata della transazione, dimensioni del catalogo, log PostgreSQL e tempi di backup.
