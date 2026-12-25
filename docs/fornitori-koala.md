# Fornitori del centrale e compatibilità KoalaShop

Il pannello riunisce i 19 fornitori del programma di sincronizzazione Koala e cinque integrazioni presenti nelle utility. Basic comprende JHK e Workteam. James Ross corrisponde a JRC. Siggi serve solo per scaricare il file.

## Percorso di verifica

1. Aprire Fornitori, scegliere la scheda, configurare la connessione o un file e attivare il fornitore. Le chiavi di accesso vanno inserite nella configurazione protetta. Evitare URL con credenziali.
2. Acquisire il catalogo nell'area fornitore. Per gli otto cataloghi con download diretto si può lasciare vuoto il file. Per TopTex scaricare il JSON per marchio e pagina, quindi caricarlo nel pannello.
3. Controllare i modelli con problemi, associare il marchio locale e acquisire separatamente le giacenze. Se il file comprende entrambi i dati usare lo stesso file nelle due operazioni. Verificare sempre data e provenienza del listino prima di confermarlo.
4. Selezionare un modello, l'IVA e i campi da importare. Verificare i conteggi della simulazione e le corrispondenze SKU. La conferma crea la bozza. Per una verifica delle immagini occorre anche eseguire il relativo trasferimento.
5. Confrontare le quantità delle varianti collegate con una seconda acquisizione, incluse le quantità esplicitamente a zero. Per i nuovi connettori una variante assente dal feed resta distinta da una a zero. Un catalogo parziale non rimuove i prodotti omessi.

## Fonti

I file indicati per gli ZIP devono trovarsi alla radice dell'archivio. Nella colonna giacenze, la presenza di un protocollo indica un connettore disponibile nel codice. L'esito sul singolo account richiede una verifica separata.

| Fornitore | Catalogo e prezzi | Giacenze e condizioni |
|---|---|---|
| Camac | API e listino confermato | API dedicata |
| Innova | CSV ordinario e integrazione Gildan | FTP |
| Roly | Catalogo dedicato | Accesso distinto da Stamina |
| Stamina | Catalogo dedicato | Accesso distinto da Roly |
| Basic | Download diretto per codice marchio o prodotti.json | HTTPS, massimo una richiesta ogni 60 minuti |
| Imaco | ZIP catalogo.csv e schede.json | HTTPS, CSV disponibilità |
| James Ross | Download diretto o products.json, sconto cliente esplicito | HTTPS, JSON |
| Logica | GIACENZE.csv | Stesso CSV |
| Makito | Download diretto o ZIP alldatafile_ita.xml e pricefile.xml | HTTPS, XML |
| Portwest | product_sheet.csv | HTTPS pubblico, CSV |
| Promit | Download diretto o listino_promit.json | HTTPS, JSON, verificare abilitazione IP |
| Rossini | ZIP prodotti.csv, stocks.csv e listino.csv. Opzionali chef.csv e health.csv | FTP, CSV. I due listini aggiuntivi usano il netto in colonna 12 |
| Silan | silan_master_file_full.csv | HTTPS, CSV sku e qty |
| Silicon | Download diretto o XML prodotti | HTTPS pubblico, XML |
| Sipec | Download diretto o database_anagrafiche_articoli.json | HTTPS, JSON |
| Socim | ZIP articoli.xml, abbigliamento.csv, antinf.csv, calzature.csv, metaxuno.csv e xild.csv. Facoltativo note.xml per le descrizioni | HTTPS, XML. Per le immagini usare le credenziali del portale separate da quelle API |
| SOL'S | products.json elaborato da Koala | FTP, CSV |
| Stricker | Download diretto o ZIP products_IT.json e optionals_IT.json | HTTPS, JSON |
| Torregrossa | Download diretto paginato o products.json | HTTPS, JSON con data e numero righe |
| GP Italia | feed.json, sconto cliente esplicito | Nessun flusso giacenze dedicato |
| Isacco | ZIP catalog.json, colors.json e sizes.json | Nessun flusso giacenze dedicato |
| Malfini | xml_feed.xml | Stesso XML |
| TopTex | Esportazione HTTPS per marchio e pagina, JSON con products, prices e stock | Caricare lo stesso JSON. Solo magazzino toptex |
| Siggi | Nessuna importazione prodotti | Download SFTP FTDB2X*.CSV con chiave host verificata |

Per James Ross lo sconto si applica al prezzo sfuso. Nella prova sulla 8000 è stato scelto il 64%, mentre per GP Italia è stato usato lo 0%. Sono valori di prova da verificare prima di un nuovo import.

Per Promit configurare separatamente l'utente del listino e quello delle giacenze. Anche se il catalogo si scarica, il servizio delle disponibilità può richiedere l'abilitazione dell'IP del server.

Per Socim la pagina di accesso del portale è fissa. Il modulo mantiene la sessione per cinque minuti per scaricare le immagini dello stesso account. I dati del portale restano separati da quelli del servizio giacenze.

Per Siggi configurare nella policy privata del modulo la destinazione transfer della scheda e il valore host_key fornito tramite un canale attendibile. Non disabilitare la verifica SSH. Per i trasferimenti FTP in chiaro valutare l'esposizione delle credenziali sulla rete prima di configurare gli accessi.

## Copertura delle prove

- TestSupplierKoalaArchives verifica in un database di prova l'importazione di una bozza per catalogo, il prezzo, i minimi, le confezioni, lo stato e il collegamento delle immagini con file simulati. Impostando KOALA_PAIRED_DIR si verificano anche le giacenze delle varianti dei 17 cataloghi compatibili con file omonimi senza estensione. I file locali sono campioni, anche parziali. Per TopTex e Torregrossa sono stati usati esempi simulati.
- TestKoalaSnapshots confronta le giacenze con mappe SKU del programma Koala. Le risposte HTML e i messaggi di accesso negato non costituiscono campioni validi.
- TestSupplierOnlineCatalogs e TestSupplierTopTexExport simulano le risposte HTTP. TestSupplierPublicFeeds effettua download reali di Portwest e Silicon se TEST_PUBLIC_SUPPLIER_FEEDS vale 1.
- Per ripetere le prove con archivi privati, KOALA_CATALOG_DIR deve contenere un file per identificativo fornitore senza estensione. KOALA_STOCK_DIR indica la cartella sincro. KOALA_EXPECTED indica la cartella con le mappe di confronto JSON. Tenere questi dati fuori dal repository.

La lettura riuscita di un archivio non garantisce che ogni modello sia importabile, che le foto siano disponibili o che il fornitore accetti le credenziali attuali.
