# RetePromo Shop Go · Piano di implementazione SaaS

Decisioni del 14 dicembre 2026. Questo documento registra i criteri di uscita e lo stato di ogni fase. Aggiornare le caselle con prove, limiti e decisioni a ogni consegna. Pubblicazione Git e attivazione sono operazioni distinte.

## Stato del progetto al 14 dicembre 2026

La [guida operativa](guida-piattaforma-saas.md) descrive il sistema attuale. Le caselle registrano le verifiche di ciascuna fase nel relativo ambiente. La fase 7 consegna una matrice di confronto con Shop 2, con funzioni ancora da portare. Le fasi 8 e 9 documentano collaudi locali e simulazioni.

Dopo le nove fasi sono stati aggiunti la [gestione unificata dei prodotti e la coda Koala](saas-catalogo-centrale.md), il [profilo di prova su Ubuntu](saas-orbstack.md) e i [test di propagazione su tre negozi](saas-fase-5.md). Il riferimento per questi ultimi è il commit `b00ca12`.

## Procedura obbligatoria di chiusura di ogni fase

1. Verificare i criteri di uscita e aggiornare le caselle con evidenze e limiti. Rivedere il diff completo, inclusi file nuovi, configurazione, migrazioni e compatibilità in modalità single.
2. Eseguire un audit finale prima di ogni Git update. Controllare isolamento, permessi, credenziali, errori, concorrenza, recupero e regressioni pertinenti. Correggere tutti i problemi rilevati e ripetere audit e test interessati. Registrare esiti e correzioni nel documento di fase. Non pubblicare con rilievi irrisolti.
3. Verificare i file in staging, eseguire Git update senza versione o tag e controllare l’allineamento remoto. Se la sincronizzazione cambia il codice, ripetere l’audit prima del push. Passare alla fase successiva dopo la verifica. Nessun deploy implicito.

## Prodotto

Vendere a commercianti di abbigliamento e gadget personalizzati un negozio autonomo sul proprio dominio, con accesso immediato a prodotti, varianti, schede, immagini e listino rivenditori già caricati. Il commerciante sceglie assortimento e prezzi, acquista direttamente dai fornitori e gestisce i propri clienti. Primo lancio assistito con configuratore e ordini, abbonamenti amministrati manualmente.

## Architettura approvata

Un solo server Laravel Go con vetrina e amministrazione sulla stessa porta, domini verificati, cluster SSR Inertia condiviso. Nessun fork del framework e nessuna copia del software per commerciante. Tre responsabilità PostgreSQL distinte.

| Archivio | Responsabilità |
| --- | --- |
| retepromo_platform | ID immutabile del negozio, domini verificati e canonico, stato, riferimenti protetti alle credenziali, moduli, quote, versioni, audit, abbonamenti |
| retepromo_catalog | Fornitori, marchi, prodotti, varianti, codici originali, categorie, attributi, colori, taglie, traduzioni, listino costi unico, eventuali listini vendita, disponibilità datata, revisioni e riferimenti ai media |
| shop_000001 e successivi | Credenziali DB dedicate, identità, amministratori, clienti, offerte, personalizzazioni, prodotti privati, categorie, prezzi, carrelli, preventivi, ordini, SMTP, pagamenti, spedizioni, configuratore, cache e sessioni proprie |

I database negozio non hanno privilegi sugli altri negozi. Il catalogo è consultabile tramite un servizio con accesso in lettura. Solo l'importatore centrale scrive. File comuni deduplicati, file privati separati. Le informazioni del negozio si risolvono prima dell'autenticazione. Nessuna selezione del database da input del browser. Un dominio ignoto non ha negozio di ripiego.

## Fasi e criteri di uscita

### 0 · Punto di partenza

- [x] Registrare architettura e decisioni commerciali, documentare clustering e misure locali.
- [x] Pubblicare il checkpoint su main senza incremento versione o tag. Commit f0258d1 e 4cb298c, allineamento remoto verificato.

Prova Ubuntu OrbStack ARM64, due serie di 24 client, Nginx e applicazione limitati insieme, database esterni al gruppo. Con 8 CPU e 16 GiB Go con Node ha servito 260 risposte/s con P99 di 146 ms, PHP-FPM 108,5 con P99 di 313 ms. Picchi web rispettivamente 2452 e 328 MiB. Con 16 CPU e 32 GiB a 100 client, 315,9 contro 172,3 risposte/s. Differenze di catalogo e funzioni, serie brevi, singolo negozio. Queste prove non determinano il numero di abbonati sostenibile.

### 1 · Audit e contesto

- [x] Inventariare accessi a DB, servizi, autenticazione, cache, storage, sessioni, code, mail, webhook, pagamenti, moduli, aggiornamenti, backup e dipendenze SQL.
- [x] Introdurre SHOP_MODE=single predefinito e bloccare l’avvio di saas senza registro. TenantContext conserva ID e origine, mentre database, storage, configurazione e moduli restano nel contesto Laravel.
- [x] Attivare saas con selezione delle risorse dedicate dal registro della fase 2.
- [x] Verificare che il contesto preceda le sessioni dello shop e dell’admin, che rifiuti associazioni discordanti e che lo store singolo superi la suite.

[Audit della fase 1](saas-fase-1.md). Verifiche locali del 14 dicembre 2026 con PostgreSQL 17 isolato, go test ./..., go vet ./... e go test -race ./support/tenancy ./bootstrap superate. Nessun database negozio creato. Nessuna attivazione del SaaS.

### 2 · Gestione dei negozi

- [x] Registro e migrazioni piattaforma, verifica dominio e TLS, provisioning ripetibile, ruoli PostgreSQL per negozio. Stati in preparazione, attivo, sospeso, manutenzione. Rendere pubblico solo dopo i controlli.
- [x] Pool riutilizzati con budget globale, limite per negozio ed espulsione per inattività senza interrompere richieste in corso. Isolare chiavi, cookie, cache, lock, email, file, credenziali e configurazione. Passare ID negozio ai lavori e riconvalidarlo all'esecuzione.
- [x] Comandi laravel tenant:create, tenant:list, tenant:status, tenant:migrate, tenant:suspend, tenant:activate, tenant:backup e tenant:restore. Ripristinare DB, file e riferimenti alle revisioni comuni in destinazione separata prima dello scambio.
- [x] Tre negozi sulla stessa porta con domini diversi. Nessun accesso incrociato con ID coincidenti o stessa email. Provare recupero di uno senza fermare gli altri.

[Audit e procedura della fase 2](saas-fase-2.md). PostgreSQL 17 isolato, test di integrazione con race detector e suite single. Nessuna attivazione commerciale. Verificato il blocco dello scambio con riferimenti discordanti su dati di prova.

### 3 · Catalogo e Koala

- [x] Spostare l'importazione Koala sul catalogo centrale in modalità SaaS. Conservare il connettore autonomo in single. Aggiungere successivamente altre fonti.
- [x] Identificare articoli tramite sorgente, fornitore e ID originale. Identificare anche le varianti. Importare in preparazione, validare e pubblicare solo revisioni complete. Tracciare ritiri senza distruggere riferimenti storici.
- [x] Deduplicare originali, miniature e documenti per contenuto. Proteggere i riferimenti attivi e quelli necessari al ripristino. Verificare anche la disponibilità delle revisioni nel catalogo reale durante tenant:restore.
- [x] Distribuire eventi versionati e idempotenti con riconciliazione periodica. Una sola importazione deve servire i tre negozi.

[Audit e procedura della fase 3](saas-fase-3.md). Tre negozi su PostgreSQL 17 isolato, sorgente Koala simulata e nessun import commerciale.

### 4 · Catalogo fornitori nel pannello

- [x] Ricerca, filtri per fornitore, marchio e categoria, costi visibili ai soli amministratori autorizzati, anteprima e conferma massiva. Per fornitore scegliere catalogo automatico con esclusioni oppure selezione manuale. Supportare esclusione di varianti.
- [x] Salvare offerte con ID locali stabili, collegamenti centrali, eccezioni e indici di ricerca. Recuperare schede comuni in blocco. Aggiornare filtri, navigazione e sitemap. Non replicare testi completi, documenti o immagini comuni in ciascun DB.
- [x] Personalizzare testi, SEO, immagini e categorie per campo. Gli aggiornamenti interessano solo i campi ereditati. Consentire ripristino del singolo campo, distacco esplicito con acquisizione dei contenuti e creazione di prodotti propri.
- [x] Verificare tre presentazioni dello stesso prodotto. Un guasto al catalogo non cancella le offerte.

[Audit e procedura della fase 4](saas-fase-4.md). Catalogo fornitori, offerte locali in bozza e prove HTTP di tre presentazioni dello stesso prodotto.

### 5 · Prezzi, disponibilità e ordini

- [x] Costo comune netto distinto dal prezzo pubblico. Ricarico sul costo, sconto sul listino vendita distinto, prezzo fisso e scaglioni quantità. Con costo 10 e listino 20, +30% produce 13 e sconto 10% produce 18, IVA esclusa.
- [x] Precedenza senza cumulo: manuale variante, variante, prodotto, categoria commerciale principale, marchio, fornitore, negozio. Applicare gli scaglioni della regola vincente. Aritmetica decimale, mantenere precisione sorgente fino alla conversione in unità monetarie finali.
- [x] Per fornitore scegliere ricalcolo automatico o anteprima con approvazione. Prezzi manuali invariati, sottocosto da approvare esplicitamente, prezzo non calcolabile in attesa. Mai esporre costi in JSON pubblico, HTML, SSR o preventivi.
- [x] Integrare IVA, gruppi e promozioni con lo stesso prezzo in catalogo, configuratore, carrello e checkout. Conservare gli importi storici. Verificare prezzi diversi per lo stesso articolo nei tre negozi.
- [x] Mostrare disponibilità indicativa con data, senza scalare il magazzino comune. Conferma del negoziante prima dell'incasso se manca prenotazione garantita. Conservare movimenti, rettifiche e annullamenti del magazzino proprio.

[Configurazione, prove e audit della fase 5](saas-fase-5.md)

### 6 · Amministrazione centrale

- [x] Pannello su dominio separato con identità piattaforma, creazione assistita, verifica dominio, invito proprietario, moduli, fornitori, stato sincronizzazioni, risorse, backup e gestione manuale abbonamenti.
- [x] Attivare uno store dal pannello senza interventi su codice o DB, riprendendo provisioning interrotti senza duplicazioni.

[Configurazione, prove e audit della fase 6](saas-fase-6.md)

### 7 · Porting Shop 2

- [x] Matrice completa, parziale, assente o da riprogettare per funzione. Ordine: catalogo e varianti, prezzi, clienti e gruppi, carrello, checkout, ordini, pagamenti e spedizioni, notifiche, personalizzazioni, preventivi e bozze, sincronizzazioni, SEO, contenuti, report e integrazioni.
- [x] Acquisto ordinario varianti sempre disponibile. Pacchetto configuratore opzionale con selezione multipla, stampa, grafica e preventivo neutro. Separare installazione centrale e abilitazione commerciale per negozio. Ogni funzione richiede prove su almeno due negozi.

[Matrice Shop 2, prove e audit della fase 7](saas-fase-7.md). Verificato il nucleo commerciale indicato sopra. Restano aperte le differenze di prodotto elencate nella matrice.

### 8 · Collaudo e pilota

- [x] shop1.retepromo.test con selezione manuale, shop2 con configuratore e novità automatiche, shop3 con assortimento misto e prezzi propri, tutti sotto retepromo.test.
- [x] Testare sessioni, reset, carrelli, cache, SSR, media privati, code, webhook e credenziali incrociate. Verificare esclusioni, aggiornamenti ripetuti, sottocosto, pagamenti, ritiri e storico, backup e recupero isolato.
- [x] Simulare 10, 25, 50 e 100 negozi su 2/4, 4/8, 8/16 e 16/32 CPU/GiB includendo database, cache, code, SSR e importazioni nel budget. Misurare P95/P99, errori, RAM nel tempo, spazio, pool e interferenza tra negozi. Aprire il primo pilota solo dopo isolamento, acquisto e recupero verificati.

[Pilota locale, misure e audit della fase 8](saas-fase-8/README.md). Nessuna apertura commerciale.

### 9 · Vendita automatizzata

- [x] In ambiente di prova, verificare registrazione, prova, piani, rinnovi, esportazione fatture, variazioni di piano, moduli, scadenze, assistenza e distribuzione su due nodi logici.
- [ ] Prima del lancio automatizzato, validare incassi reali, fatturazione fiscale, gestione degli insoluti e distribuzione su VPS distinte.

[Configurazione, prove e audit della fase 9](saas-fase-9.md). Attivazione assistita, rinnovi in modalità test, fatture per verifica manuale e distribuzione provata su due nodi logici. Nessun incasso reale o deploy.
