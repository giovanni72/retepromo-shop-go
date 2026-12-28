# Registro dei collaudi multi-VPS

Le prove del 20 dicembre 2026 riguardano il laboratorio OrbStack e i test
automatici. Per le istruzioni di esercizio consulta la [guida operativa](rete-operativa.md).
Nessun VPS Aruba è stato acquistato. I risultati locali non dimensionano
un VPS commerciale.

## Preview 420 sulla porta 8000 · 28 dicembre 2026

Il pacchetto Linux ARM64 firmato e l’installer sono stati compilati dalla revisione pulita `fce19d92`. La verifica del pacchetto e dell’eseguibile attivo ha confermato la corrispondenza delle impronte. L’aggiornamento dalla 419 ha creato e verificato una copia locale di sicurezza da circa 2,9 GiB. Nel registro figurano 179 migrazioni, l’ultima con progressivo 000174.

Tutti i 13 servizi applicativi precedenti sono tornati attivi. Dopo un 502 durante il riavvio, tre verifiche consecutive di localhost, del centrale e del negozio registrato hanno restituito HTTP 200 e `ready`. L’attivazione risulta conclusa, senza blocco o operazione in sospeso.

Sulla 8000 lo Storage Box resta `off`, senza profilo, cartella `vault` o registrazioni di backup automatico. Il timer di integrità è predisposto e richiede un profilo attivo. Il monitor locale esegue la sonda HTTP e usa `"vault":false` per lo staging scollegato. Nessun recapito esterno è configurato in laboratorio. Per la produzione impostare il canale di notifica e abilitare la sorveglianza del deposito.

Prove separate su SFTP simulato con credenziali effimere. Superati il ripristino di 3 GiB con 96 impronte corrispondenti, la ricostruzione da snapshot esterno al chroot e il recupero PostgreSQL su cluster nuovi sia per punto nominato sia per istante UTC. Dopo un’interruzione SFTP indotta è ripartita anche l’archiviazione WAL. I risultati riguardano il laboratorio OrbStack.

## Preview 215 e 216 sulla porta 8000

- Centrale ubuntu e agente rp-node2, PostgreSQL 17 separati. Risolto un
  conflitto temporaneo sulla porta 5432 spostando il secondo cluster su
  15437 e selezionando i client 17. Nginx restituiva 502 con il certificato
  generico per localhost. Aggiunti i nomi espliciti ai certificati locali.
- Sulla 215 il pannello richiedeva Aggiorna per vedere il completamento.
  Sulla 216 (686f568) backup locali prima del cambio, registri aggiornati
  da 15 a 17, 137 migrazioni applicative. La vecchia scheda del pannello
  non rispondeva al primo tentativo. Prova completata in una scheda dedicata.
- Solo collaudo-vps.localhost, senza moduli, prodotti e ordini. La prima
  conferma di andata non risultava nei log. Verificata l'assenza di
  operazioni nuove prima dell'invio dal modulo compilato.
  Tempi delle operazioni da PostgreSQL, non misure di indisponibilità.

| Versione | Andata | Ritorno | Archivio andata | Archivio ritorno |
| --- | ---: | ---: | ---: | ---: |
| 215 | 1,77 s | 1,65 s | non misurato | non misurato |
| 216 | 1,92 s | 1,80 s | 993280 byte | 988160 byte |

Il pannello della 216 ha raggiunto 8/8 senza aggiornamento manuale.
Intervalli osservati di 2,02 e 2,01 secondi. Operazioni troppo rapide
per osservare ogni fase intermedia. Confermati HTTP 200 sulla destinazione
e 421 sulla vecchia istanza, negozio1 invariato. Le impronte SQL confrontate
coincidono dopo normalizzazione UTC, tranne le sessioni invalidate.
Generazione 5 attiva, quattro copie sigillate con login disabilitato,
due per nodo. Nessuna scaduta a 7 o 30 giorni. Nessuna eliminazione.
Le VM condividono risorse fisiche. Non sommare lo spazio mostrato.

## Prove automatiche precedenti

Con due PostgreSQL 17 effimeri il test di trasferimento ha verificato
100 prodotti, un PNG privato, una foto condivisa, 10 clienti e 10 ordini
sintetici, giacenza modificata sul secondo nodo, configuratore e catalogo
centrale. Verificati anche la ripresa dopo errore del gateway simulato,
il riavvio del coordinatore e la pulizia di una copia invecchiata di 31 giorni.
Il percorso privato della copia è stato vincolato alla ripresa della pulizia.
Il feed è stato provato separatamente nella suite della rete.

## Fase 1 · Gestione delle copie (8a27766)

Inventario su richiesta dal centrale, scadenza a 30 giorni, verifica della
copia attiva e conferma del proprietario. L'audit ha aggiunto un blocco
per dominio condiviso con l'avvio dei trasferimenti. Superati i test SSH,
lettura HTTP, rifiuto password errata, nodo sbagliato, copia recente,
operazione concorrente ed eliminazione isolata su database temporaneo.
Superati controllo TypeScript, lint dei componenti e build SSR.

## Fase 2 · Guasti sulle due VM (097d646)

La prima esecuzione ha rilevato una libpq incompatibile con psql 17.
Lo script ora usa la libpq corrispondente in directory temporanee.
Verificato il blocco dopo disconnessione SSH durante la copia e dopo
errore simulato di instradamento. Nessuna istanza attiva nelle due pause,
una sola dopo ciascun completamento. Aggiunte attesa della sonda iniziale
e verifica delle due istanze. Prova finale con ritorno alla generazione 3.

## Fase 3 · Catalogo voluminoso

Due esecuzioni fra VM con 5000 prodotti e 5000 PNG (189130000 byte).
Controlli aggiunti nell'audit su host, porta, database e dominio del test.
Ripetute sia la modalità guasti sia la modalità large con esito positivo.

| Prova | Andata | Ritorno | Byte archivio andata | Byte archivio ritorno |
| --- | ---: | ---: | ---: | ---: |
| Iniziale | 1,924 s | 1,697 s | 193113088 | 193114112 |
| Dopo audit | 1,849 s | 1,711 s | 193112576 | 193113600 |

Impronta SHA-256 combinata uguale nei tre punti di ciascuna prova
(`0a34aea260b836e52d775714017d50c93fd457bbf8d0713b99d51efd6413600e`).
I tempi includono il trasferimento SSH fra VM sullo stesso Mac e un gateway
simulato. Non rappresentano rete geografica, moduli commerciali, traffico
concorrente o tempi di generazione e verifica del catalogo.

## Fase 4 · Storico CPU, RAM e disco

L'audit ha sostituito gli intervalli iniziali di 24 e 168 minuti con
quarti d'ora e ore. Verificati su PostgreSQL il numero dei periodi,
la presenza della lettura disco recente, le lacune e il rifiuto di
un periodo non supportato. Test negozi, trasferimento SSH, lint mirato,
TypeScript e build SSR superati. Non esiste uno storico retroattivo per
le ore precedenti all'attivazione.

## Fase 5 · Avvisi nel centrale

Scelte soglie configurabili 85% per CPU, memoria e disco e 90% per negozi.
L'audit ha corretto il testo per distinguere la soglia dal valore corrente
durante il rientro e ha reso esplicite le transizioni fra avvisi.
Il test PostgreSQL, in transazione annullata, ha rilevato due eventi
per quattro letture del disco (90%, 90%, 84%, 75%). Verificati anche dati
assenti, soglie esatte, limite disabilitato, disco pieno e nodo offline.
Superati test di trasferimento, controllo tipi, lint mirato e build SSR.

## Fase 6 · Suggerimento di rientro e audit finale

Dopo lo storico (77174a7) e gli avvisi (df7cd68), aggiunta la proposta
riservata al proprietario. In due prove isolate su OrbStack nessuna proposta
durante le pause copy e route. Dopo l'andata, impostando second in svuotamento,
il centrale ha indicato fault.test da second a local, 14 MiB stimati.
In archivio operazioni c'era ancora un solo trasferimento. Il test ha poi
richiesto esplicitamente il ritorno. Ultima prova 1,195 s e 0,671 s.

L'audit ha unificato i controlli di compatibilità con l'avvio effettivo,
limitato le ispezioni e introdotto la rotazione dei domini per evitare
di provare sempre i primi cinque. Corretto il caso di test che si aspettava
la scelta di un nodo che sarebbe passato da due a tre negozi su tre.
Verificati limite assente, percentuali, nodo offline, avvisi, capacità,
release e pacchetti incompatibili. Le richieste superate vengono annullate.

Superati go test ./..., go vet ./..., scripts/test-transfer.sh, 34 test
JavaScript, npm run check, types:check e build:ssr. Nel test Docker il log
al riavvio controllato riporta totale=2 errori=2. Il contatore comprende
tutti i negozi inattivi, incluse le origini sigillate. Il test verifica
il blocco della riattivazione prima della ripresa e il rientro successivo.

Nessuna nuova attivazione sulla preview 216. Restano da verificare a video
gli archivi, i grafici, gli avvisi e la precompilazione dopo l'aggiornamento
coordinato dei due nodi e dei registri SaaS fino alla migrazione 19.

## Preview 217 · 20 dicembre 2026 · orari italiani

### Attivazione e stato di partenza

- Build SSR e pacchetto Linux arm64 firmato dal commit pulito 4059587.
  Feed preview 217 verificato nelle due VM. Il primo inventario OrbStack
  in sandbox è scaduto. Con accesso locale autorizzato entrambe le VM
  risultavano già accese. Nessun trasferimento pendente, quattro completati.
- A servizi applicativi fermi, salvati configurazione, riferimenti alla
  release 216, archivi media e negozi in snapshots/pre217 di ciascuna VM.
  La revisione automatica ha impedito di inviare dump potenzialmente
  sensibili da Docker alla VM. I cinque dump del centrale sono quindi
  rimasti nel container global_postgres in /tmp/rp-shop-pre217 (temporanei,
  a rischio di perdita alla ricreazione del container). Tre dump locali
  su rp-node2 in snapshots/pre217. Controllato l'indice con pg_restore -l
  per tutti e otto. Nessuna prova di ripristino. Usati il ruolo locale
  root del container e il cluster 17 sulla porta 15437 del secondo nodo.
- Aggiornati collegamento e agente del secondo nodo, attivato il centrale
  con shop-release-dev e --skip-local-backup dopo i salvataggi separati.
  Stato fenced=false. Nove servizi rp-shop attivi, SSR nella nuova directory.
  SHA-256 dei due eseguibili in memoria uguale al manifesto
  f2c2c62a739cb729864b2962d6eb3e37b04bf45d439a9fb50ce8647919902c82.
- All'avvio entrambi i registri sono passati da 17 a 19. Il pannello
  riporta 137/137 migrazioni applicative su entrambi i negozi, zero errori.
  Readiness HTTP 200 sulla 8000 per centrale, collaudo-vps e negozio1.
  Nelle verifiche SQL usati assignment_generation, shop_orders e measured_at
  dopo aver corretto i nomi delle colonne e della tabella nelle query di lettura.

### Riscontri nel pannello centrale

- Quattro copie di collaudo-vps.localhost, generazioni 1 e 3 sul centrale
  (28,17 MiB) e 2 e 4 su rp-node2 (28,25 MiB). Scadenza 19 gennaio 2027,
  conservazione 30 giorni. Nessuna azione di eliminazione disponibile.
- Viste 24 ore e 7 giorni su entrambi i nodi, rispettivamente 96 e 168
  righe dati oltre all'intestazione. Il primo campione CPU locale era
  assente, come previsto dopo un riavvio. RAM e disco presenti.
- Impostata SHOPS_ALERT_DISK=10 con configurazione systemd temporanea
  sul solo servizio web centrale. Con circa il 17% occupato sono comparsi
  due avvisi alle 12:38:12. Nessuna destinazione proposta. Rimossa la
  configurazione di prova e riavviato il servizio. Due rientri alle
  12:38:45, confermati nello storico SaaS e nel registro. Entrambi i nodi
  operativi senza avvisi, soglia predefinita ripristinata all'85%.
- Il centrale ha proposto collaudo-vps.localhost da local a rp-node2
  (circa 14 MiB). Verificata la precompilazione e annullata la prima
  apertura del modulo senza invio. Generazione 5, zero prodotti, zero
  ordini, nessun modulo. Negozio1 resta locale in generazione 1.
  Preparata impronta di confronto delle tabelle pubbliche in UTC tramite
  conteggio e aggregazione ordinata delle impronte delle righe JSONB,
  escluse sessions, cache e cache_locks. SHA-256 del rapporto iniziale
  2a6ac3c7c3a3eeb7076e89e51b435d87c13b6fd2a3e666cd668f7a20d2117432.
- Prova di svuotamento pianificata su rp-node2 dopo l'andata, quando
  ospiterà il solo negozio di collaudo. Il pannello richiede la password
  del proprietario a ogni conferma di trasferimento o cambio di stato.
- Alle 12:39 registrato il terzo campione per nodo. Dopo i riavvii
  anche la tabella locale mostra CPU 0,4%, RAM 21,5% e disco 17,1%.
  Proposta di andata nuovamente disponibile. La conferma è ancora pendente.

### Andata 217 · verifica dopo la conferma del proprietario

- 20 dicembre, 12:41:15,681–12:41:17,661 CET. Una nuova operazione
  local → rp-node2, completata senza pausa in 1,98 s. Archivio di
  trasferimento 993792 byte (0,95 MiB). La durata misura l'operazione
  registrata, non il fermo percepito dal cliente.
- Prima di qualsiasi ricarica la scheda Chrome mostrava 8/8, un negozio
  per nodo e nessuna nuova proposta. Nel journal POST 202, GET 200
  immediato e successive letture alle 12:41:16,445 e 12:41:18,458
  (2,013 s). L'ultima segue il completamento ed è accompagnata dalla
  richiesta di suggerimenti. Il journal ripete le righe con identico
  timestamp. Il registro contiene un solo nuovo trasferimento.
  Non osservate singolarmente le otto fasi. Il pannello scrive
  «1 negozi» per ciascun nodo, difetto di plurale da correggere.
- Il registro e la mappa del gateway assegnano collaudo-vps.localhost
  a rp-node2, generazione 6 senza blocco. Negozio1 è rimasto sul centrale
  in generazione 1 con entrambi i moduli. HTTP 200 su home e readiness
  dei tre domini via 8000. Per il dominio di prova, interrogando direttamente
  le applicazioni, HTTP 421 su ubuntu e 200 su rp-node2. Prima prova HTTP
  non partita per uso della variabile speciale path di zsh, ripetuta
  con endpoint. Nessuna modifica persistente all'ambiente.
- Nel pannello tre copie locali (42,15 MiB) e due remote (28,25 MiB).
  La nuova copia della generazione 5 occupa 13,98 MiB e scade il
  19 gennaio 2027 alle 12:41:17. Login PostgreSQL disabilitato su tutti
  e cinque i ruoli archiviati. Nessuna copia eliminata.
- Rapporto di arrivo in UTC, prima delle sonde HTTP, SHA-256
  963d846d95e4d8eca51da48ac11e16c77adb2afc5fd7ef9f24d61d2f2f9bc06a.
  Su 116 tabelle confrontate cambia solo shop_sessions (da 1 a 0).
  L'invalidazione è prevista in internal/shops/snapshot.go. Escludendo
  questa riga dai due rapporti l'impronta di entrambi è
  ee4774536101fd77caec0c81d0a2c26f82e51f2b6692790f2bd96762caec86fd.
  Confermate 137 migrazioni, zero ordini, prodotti e file media.
  Questa prova riguarda il negozio vuoto. Il catalogo da 5000 prodotti
  è stato verificato separatamente in ambiente isolato.
- Per la prova di svuotamento il secondo nodo ospita soltanto il dominio
  di collaudo. Il cambio di stato richiede Salva con la password del
  proprietario. Verificare poi suggerimento verso local, conferma separata
  del rientro e ripristino dello stato Operativo di rp-node2.

### Preview 217 · Svuotamento di rp-node2 e preparazione del ritorno

- Il 20 dicembre 2026 alle 12:44:00,791 CET il registro ha annotato il
  cambio di stato di rp-node2. Il centrale ha confermato il salvataggio
  con PUT 200 alle 12:44:00,794. La richiesta automatica della proposta
  si è conclusa con GET 200 alle 12:44:01,005, circa 211 ms dopo.
  Questo intervallo misura le risposte del server, non il rendering.
- Senza ricaricare la scheda, il pannello mostrava «In svuotamento» e
  «Redistribuzione suggerita · Nodo in svuotamento» per il solo
  collaudo-vps.localhost, da rp-node2 a local, circa 15 MiB stimati.
  La distribuzione era ancora di un negozio per nodo. Il registro conferma
  draining, canone zero e nessun avviso. Il nodo locale resta operativo.
- Il pulsante Prepara trasferimento ha selezionato «Nodo locale» per
  il dominio corretto. Dopo la precompilazione risultavano ancora cinque
  trasferimenti storici, tutti conclusi. Nessuno spostamento automatico.
- Il gateway continuava a servire la generazione 6 su rp-node2. HTTP 200
  su home e readiness dei tre domini via 8000, HTTP 200 contattando
  direttamente il secondo nodo e 421 sul centrale per il dominio di prova.
  Negozio1 è rimasto locale. Le copie archiviate erano ancora tre sul
  centrale e due sul secondo nodo.
- Nuovo confronto prima del ritorno, dopo le sonde HTTP. Rispetto
  all'arrivo cambiano solo le sessioni del negozio (da zero a quattro).
  Le altre 115 tabelle mantengono l'impronta aggregata iniziale
  ee4774536101fd77caec0c81d0a2c26f82e51f2b6692790f2bd96762caec86fd.
  Confermate 137 migrazioni e zero prodotti, ordini, tentativi di pagamento
  e job nella tabella jobs.
- Il modulo attende la conferma del proprietario. Restano da verificare
  il completamento 8/8, la generazione 7, il cambio di instradamento,
  le impronte dopo il ritorno, la sesta copia e l'assenza di negozi sul
  secondo nodo prima di ripristinarlo come operativo.

### Preview 217 · Ritorno e verifica dello svuotamento

- Il 20 dicembre 2026 dalle 12:45:25,006 alle 12:45:26,927 CET il
  trasferimento di collaudo-vps.localhost da rp-node2 a local si è
  concluso senza pause in 1,921 s. Archivio trasmesso di 988160 byte.
  Sei operazioni registrate, nessuna pendente.
- La scheda già aperta mostrava 8/8, due negozi locali e zero sul
  secondo nodo, senza suggerimenti. Il journal conferma POST 202 e
  letture HTTP 200 alle 12:45:26,454 e 12:45:28,463, distanti circa
  2,01 s. La seconda è successiva al completamento.
- Prima delle sonde HTTP, il rapporto di rientro sulle 116 tabelle ha
  la stessa impronta del rapporto di arrivo su rp-node2
  (963d846d95e4d8eca51da48ac11e16c77adb2afc5fd7ef9f24d61d2f2f9bc06a).
  Le sessioni shop_sessions nei quattro rapporti sono 1, 0, 4 e 0.
  Escludendo tale tabella, le altre 115 coincidono in tutti i passaggi.
  Confermate 137 migrazioni, nessun prodotto, ordine, tentativo di
  pagamento, job in jobs o file media. La prova riguarda il negozio vuoto.
- Registro e gateway confermano generazione 7 locale senza blocco.
  Negozio1 invariato in generazione 1 con i due moduli. HTTP 200 per
  home e readiness dei tre domini via porta 8000. Per il dominio di
  collaudo la prova diretta restituisce 200 su ubuntu e 421 su rp-node2.
- Anomalia nella 217. La sezione Copie archiviate già aperta su rp-node2
  continuava a mostrare due copie (28,25 MiB). Chiudendola e riaprendola
  sono apparse tre copie (42,34 MiB). NodeArchives.vue rilegge l'inventario
  all'apertura e dopo una cancellazione, senza rileggere al completamento
  del trasferimento. Correzione ancora da implementare. Sul centrale
  rimangono tre copie (42,15 MiB). Nessuna eliminazione.
- La nuova copia della generazione 6 occupa 14,09 MiB e scade il
  19 gennaio 2027 alle 12:45:26. Confermati directory archiviata e
  database da 14775987 byte. Tutti e sei i ruoli archiviati hanno il
  login disabilitato. Nessuna prova di ripristino degli archivi.
- Su rp-node2 il servizio è attivo ma il registro centrale indica ancora
  draining, senza domini né avvisi. Verificati zero negozi nel registro
  remoto, nessun database shop_* e assenza della directory attiva del
  negozio. Il ritorno a Operativo richiede il salvataggio del proprietario
  nel pannello. Dopo la conferma verificare stato active, zero negozi e
  canone invariato. Una nuova proposta per riequilibrare 2 e 0 è possibile.

### Verifica del ripristino e correzioni successive alla 217

- Alle 12:50 CET il servizio rp-node2 rispondeva alle sonde con zero
  domini, zero avvisi e canone invariato. Il registro del centrale
  indicava ancora draining. Il modulo mostrava Operativo selezionato,
  ma Salva riportava il cursore sulla password obbligatoria. Nessun
  PUT /admin/shops/nodes dopo il ritorno nei log consultati fino alle
  12:50:47. Nessuna nuova proposta in questa condizione, sei trasferimenti
  totali. La verifica del suggerimento dopo il ripristino resta aperta.
- Il test Go TestPlacementPairs include ora il passaggio da draining
  ad active con due negozi sulla sorgente e zero sulla destinazione.
  La destinazione viene esclusa e poi riammessa. Per la verifica reale
  controllare dopo Salva lo stato registrato, il canone, il numero di
  domini e l'eventuale proposta senza confermare un altro trasferimento.
- Corretti nel codice il conteggio «1 negozio» in Infrastruttura e
  Spazio media e il singolare «1 copia». Quando il pannello riceve
  un trasferimento concluso, rilegge l'inventario già aperto sul nodo
  di origine. Le richieste superate vengono annullate. Durante una
  cancellazione la lettura viene rinviata alla fine dell'operazione.
- Audit locale. Il primo lint ha rilevato un tipo importato da un file
  Vue non risolto dal controllo TypeScript e un ordinamento senza
  comparatore. Corretti entrambi. Superati 36 test JavaScript, inclusi
  due nuovi test di regressione, npm run check, npm run types:check e
  build client e SSR. La sandbox ha impedito al server HTTP di test di
  aprire una porta locale. Superati go test ./internal/shops -count=1
  con accesso locale e go vet ./internal/shops. Nessuna nuova migrazione.
  Le correzioni richiedono una nuova attivazione per la prova sulla 8000.

## Preview 218 · 20 dicembre 2026 · orari italiani

### Ripristino del secondo nodo sulla 217

- Alle 12:53:40,030 CET lo storico ha registrato il salvataggio di
  rp-node2. Il PUT si è concluso con HTTP 200 alle 12:53:40,033 e la
  richiesta del suggerimento con HTTP 200 alle 12:53:40,409. Differenza
  di circa 376 ms fra le risposte del server.
- Senza ricaricare la scheda, entrambi i nodi risultavano operativi.
  Il registro conferma active, zero domini e zero avvisi su rp-node2.
  La distribuzione 2 e 0 ha prodotto il suggerimento di spostare
  collaudo-vps.localhost dal centrale a rp-node2 (circa 14 MiB).
  Sei operazioni concluse, nessuna nuova operazione avviata dal suggerimento.

### Aggiornamento coordinato

- Pacchetto preview 0.4.0-dev.218, commit 1881acf pulito, Linux arm64,
  377 file. Verifiche del feed e preparazione firmata su entrambe le VM.
- A servizi applicativi fermi, configurazione, riferimento alla 217 e
  archivi locali in snapshots/pre218 su ciascuna VM. Sei dump in
  /tmp/rp-shop-pre218 del container global_postgres e quattro dump
  in snapshots/pre218 di rp-node2. Verificati gli indici con pg_restore -l.
  I dump del container sono temporanei. Nessun ripristino di prova.
- Aggiornati agente e release su rp-node2. Attivazione centrale con
  shop-release-dev e --skip-local-backup dopo i salvataggi separati.
  Stato fenced=false. Nove servizi rp-shop attivi, processo SSR nella
  directory 218. SHA-256 dei due eseguibili attivi uguale al manifesto
  06c9153d8ad81c5f52cc616e85331e3d0d4144939ee99dfec8b35eeaaf19601b.
  HTTP 200 sulla readiness della 8000 per centrale e due negozi.
  Registri a 19 e 137 migrazioni applicative su entrambi i nodi.

### Prova delle due correzioni

- Superati entrambi i test di tests/network-nodes.test.mjs. Verificati
  anche in Chrome i componenti Vue NetworkNodes, NodeArchives e
  NetworkMediaSpace compilati dal medesimo commit con una pagina di
  prova su loopback, dati e risposte sintetici. Il server temporaneo
  è stato arrestato dopo la prova.
- Da 2 e 0 a 1 e 1, entrambi i nodi e il riepilogo dello spazio media
  hanno mostrato «1 negozio». Al completamento simulato, senza chiudere
  le sezioni, l'origine è passata da tre a quattro copie mostrando la
  generazione 7. La destinazione è rimasta a tre. Il log delle letture
  conferma due richieste iniziali e una successiva solo per l'origine.
- Sulla 8000, dopo il caricamento della 218, confermati entrambi i nodi
  operativi a canone zero, nessun avviso e la proposta da circa 14 MiB
  per il solo negozio di prova. Inventari aperti, tre copie locali
  (42,15 MiB) e tre remote (42,34 MiB). Generazione 7 sul centrale,
  negozio1 invariato in generazione 1. Prima della prova due sessioni,
  nessun prodotto, ordine, tentativo di pagamento o job in jobs.
  L'impronta delle altre 115 tabelle coincide con quella della 217.

### Esito della prova reale sulla 8000

Entrambe le correzioni sono state verificate in Chrome sulla 218 con un
trasferimento effettivo fra le due VM. La verifica è avvenuta nella stessa
scheda, senza ricaricarla né chiudere e riaprire gli elenchi delle copie.

| Controllo | Prima | Dopo |
| --- | --- | --- |
| Nodo locale | 2 negozi | 1 negozio |
| rp-node2 | 0 negozi | 1 negozio |
| Spazio media dei negozi | 2 negozi | 1 negozio |
| Copie locali | 3 · 42,15 MiB | 4 · 56,10 MiB |
| Copie su rp-node2 | 3 · 42,34 MiB | 3 · 42,34 MiB |

- Il 20 dicembre 2026 dalle 12:57:56,870 alle 12:57:58,808 CET il
  trasferimento di collaudo-vps.localhost da local a rp-node2 ha completato
  8/8 fasi senza pause. Durata registrata 1,938 s, arrotondata a 1,94 s
  nel pannello. Archivio trasmesso di 993792 byte. Il registro conta sette
  trasferimenti conclusi e nessuno pendente.
- Il journal mostra il POST 202 e le risposte HTTP 200 del pannello alle
  12:57:58,805 e 12:58:00,809, distanti circa 2,005 s. La prima precede
  di pochi millisecondi la fine del trasferimento. Alla seconda seguono
  la risposta dell'inventario alle 12:58:00,848 e quella del suggerimento
  alle 12:58:00,850. Il pannello non propone altri spostamenti con un
  negozio per nodo. Entrambi operativi senza avvisi.
- La nuova copia locale della generazione 7 occupa 13,95 MiB e scade
  il 19 gennaio 2027 alle 12:57:58. Verificati directory archiviata,
  database da 14628531 byte e assenza della precedente directory attiva.
  Tutti e sette i ruoli delle copie hanno il login disabilitato.
- Confronto in UTC prima delle sonde HTTP. Su 116 tabelle l'unica
  differenza è shop_sessions, da due righe a zero per l'invalidazione
  prevista. L'impronta SHA-256 dei rapporti sulle altre 115 coincide
  (ee4774536101fd77caec0c81d0a2c26f82e51f2b6692790f2bd96762caec86fd).
  Il negozio di prova ha 137 migrazioni e zero prodotti, ordini, tentativi
  di pagamento, job in jobs e file media.
- Generazione 8 attiva su rp-node2 senza blocco. Registro e gateway
  concordano. Per il dominio trasferito, HTTP 200 direttamente sul secondo
  nodo e 421 sulla vecchia istanza. Home e readiness dei tre domini via
  8000 rispondono 200. Negozio1 è rimasto locale in generazione 1 con
  configuratore e catalogo centrale. Nessun ritorno avviato sulla 218.

### Audit finale della 218

Il 20 dicembre 2026 alle 13:00 CET è stata confermata la scelta di
lasciare un negozio su ciascun nodo. L'audit ha usato controlli in lettura.
Nessun trasferimento, riavvio, cambio di stato o eliminazione di copie.

| Nodo operativo | Dominio | Generazione | Copie con login disabilitato |
| --- | --- | ---: | ---: |
| ubuntu (local) | negozio1.localhost | 1 | 4 su 4 |
| rp-node2 | collaudo-vps.localhost | 8 | 3 su 3 |

- Registro centrale, registri locali e mappa del gateway concordano.
  Nessun blocco sui negozi. Sette trasferimenti conclusi, zero pendenti,
  nessun avviso attivo e nessun suggerimento di spostamento. Le sette
  copie appartengono tutte al dominio di collaudo.
- Verificati nuovamente eseguibili e impronta della 218, stato fenced=false,
  nove servizi rp-shop attivi, rp-node attivo e rp-fleet attivo su entrambe
  le VM. Confermate le risposte HTTP documentate sopra. Nei journal di
  rp-shop-web e rp-node dalle 12:55 al controllo non sono emersi HTTP 5xx
  o messaggi level=ERROR. Nessuna sonda VPS fallita nel journal web.
- A registro erano presenti 23 campioni per nodo, inclusi quelli della
  217, con 20 valori CPU locali e 23 remoti. Ultimo intervallo alle 12:59.
  La finestra osservata non permette di dimensionare VPS commerciali.
- La scheda mostrava correttamente un negozio per nodo. Negozi creati (1)
  e Spazio media (1 negozio) riguardano il solo registro locale. Il gestore
  in handlers/admin/shops/shops.go passa Network.Panel() come stores e
  interroga separatamente Nodes() per la rete. Non usare il conteggio
  locale per calcolare il totale degli abbonamenti.
- Superati 36 test JavaScript, npm run check, npm run types:check,
  go test ./internal/shops -count=1 e go vet ./internal/shops. Il controllo
  finale non ha ripetuto i test distruttivi o le prove di guasto.

### Prossimi interventi proposti

Le seguenti priorità sono proposte di sviluppo. Per ciascuna è indicato
un risultato verificabile prima di passare alla successiva.

1. **Elenco unico dei negozi.** Mostrare nodo, dominio, generazione, stato,
   moduli, contratto, spazio e ora dell'ultima lettura. Con questa topologia
   il totale deve restare due anche durante un trasferimento. Se una sonda
   manca, mantenere il dominio visibile con stato da verificare.
2. **Gestione remota dal centrale.** Iniziare con verifica servizi e accesso
   in assistenza in una nuova scheda. Controllare proprietario, dominio,
   nodo e generazione a ogni operazione. Una richiesta preparata prima
   di un trasferimento deve essere rifiutata sul vecchio nodo.
3. **Backup indipendenti e ripristino verificato.** Estendere gli strumenti
   esistenti con copie fuori dal nodo, esiti visibili e prove periodiche in
   rete isolata. Misurare anzianità dei dati recuperati e tempo per riaprire
   il negozio. Verificare anche media, moduli e assegnazioni.
4. **Rilevamento dei disservizi.** Confrontare dominio pubblico, risposta
   applicativa, gateway e agente. Inviare un avviso e un rientro per incidente
   anche a pannello chiuso. Provare separatamente il guasto del coordinatore
   e quello del gateway, misurando la continuità delle vendite.
5. **Capacità per negozio.** Raccogliere richieste, latenza, coda, spazio
   e carico PostgreSQL attribuibili al dominio. Verificare con due negozi
   di peso diverso che la proposta esponga motivo e margine residuo.
   Lasciare l'avvio al proprietario.
6. **Prova su infrastruttura separata.** Prima di ospitare clienti, misurare
   il fermo fra due host indipendenti con un catalogo rappresentativo.
   Simulare ordini e webhook di pagamento in modalità test durante la copia.
   Verificare un solo ordine, un solo addebito di prova e nessuna scrittura
   simultanea. L'eventuale acquisto di VPS resta una decisione separata.

## Preview 219 e 220 su OrbStack, 20 dicembre 2026

Le prime cinque priorità della 218 sono descritte nella
[guida di gestione](gestione-multi-vps.md). Audit e push separati su main
senza tag, nell'ordine ec7f29c, 1d4914c, 29729bd, 08e1451 e 9aa30be.
Attivazione coordinata della 219 firmata dopo le cinque verifiche.
Il controllo automatico ha rifiutato il trasferimento dei dump del
container alla VM. I sei dump del centrale restano nel container
global_postgres in /tmp/rp-shop-pre219. Cinque dump su rp-node2, in
snapshots/pre219. Verificati gli indici con pg_restore -l. Snapshot locali
dei file e media sui due nodi. Sono copie temporanee sullo stesso Mac.

- Entrambi i processi 219 con impronta SHA-256
  f9469bbea62e8461bd5d567166f3abc7c0844f5aa4edd8769aaae79c91abec51.
  Migrazioni registro 20 e 21 applicate in avvio, nessun trasferimento pendente.
- Home e readiness 200 sul centrale e sulle due vetrine. Host remoto
  sulla porta privata del centrale 421 e sul secondo nodo 200.
- Timer rp-monitor attivi sulle due VM con notifiche solo locali.
  Primo giro senza allarmi. Inizialmente il dato remoto di carico è nullo
  fino alla prima raccolta e alla sincronizzazione dell'agente.
- In Chrome sulla 8000, due nodi operativi, nessun trasferimento proposto.
  Ricerca collaudo-vps da 2 di 2 a 1 di 2, poi ripristino 2 di 2.
  Gestione remota visibile, letture DB 14,11 e 21,87 MiB, nessun lavoro
  fallito. Operazioni che modificano i negozi provate solo in isolamento.
- Riscontrata la dicitura “1 richieste”. Per la 220 etichette prima del
  numero su tutti i contatori di carico. Ripetuti check, types:check,
  36 test JS e compilazione SSR. Nessuna modifica allo schema nella 220.

### Verifica conclusiva della 220

- Build firmata pulita 6f3dde9, SHA-256 dei due eseguibili attivi
  014ee35aa656651c669730136fd46c0370f281e4c29b049ddfb9886f8d285aad.
  SSR nella directory della 220, fenced=false. Per la sola correzione
  di testo si sono mantenute le copie pre219, senza nuovi dump.
- Il timer su ubuntu ha registrato alle 13:27:00 italiane l'indisponibilità
  di agente, backend diretto, centrale e negozio1 durante il riavvio.
  Nello stesso ciclo collaudo-vps tramite gateway ha risposto in 3 ms.
  Alle 13:28:02 rientro automatico delle quattro segnalazioni e nessuna
  notifica pendente. I 62 secondi separano i campioni e non misurano il
  fermo. Nessun acquisto simulato durante il riavvio. La perdita completa
  della VM con il gateway resta da provare su infrastruttura separata.
- Ripetuti i controlli HTTP della 219 con gli stessi esiti. In Chrome
  entrambi operativi, 2 di 2, “Richieste 1” e “Richieste 2”, nessuna
  redistribuzione suggerita. Registro alla 21 su entrambi, zero trasferimenti
  pendenti. negozio1 generazione 1 con configuratore e catalogo centrale,
  collaudo-vps generazione 8 senza moduli. Nessuna sospensione di trasferimento.
  Quattro copie sul centrale e tre sul secondo, sette ruoli senza login.
- Timer attivi, destinazione Restic indipendente e canali di notifica
  esterni da configurare. Le prove locali non dimostrano continuità
  degli ordini durante un guasto né protezione dalla perdita del Mac.

## Preview 221, 20 dicembre 2026

Vedere la [guida per il nodo singolo e le prove di continuità](orbstack-continuita.md).
I due processi attivi corrispondono al manifesto firmato b9a1090,
SHA-256 40da4e389a3d8eb894f0db90143521708614134acc6339f387c2387da79e6d7e.
Dopo il primo completo sono stati riavviati i processi web in sequenza
senza l'opzione di avvio anticipato. Avvio di un negozio per nodo,
zero errori nei controlli database. Home e readiness dei tre host 200.
Confermato 421 per il dominio remoto sul backend locale e 200 sul remoto.

In Chrome il centrale mostra 2 di 2, sei rapporti verificati, nodi
operativi e nessun trasferimento suggerito. Generazioni 1 e 8 invariate,
nessun trasferimento pendente, quattro copie archiviate sul centrale e tre
sul secondo nodo, tutte con login disabilitato. Nessun movimento reale.
Il percorso alternativo è attivo solo sulla 18080. La casella di laboratorio
contiene quattro messaggi di prova. Timer di monitoraggio e controllo
settimanale attivi su entrambi i nodi.

Audit finale. Superati go test ./... (31 pacchetti con test), go vet ./...,
test Python del monitor, scripts/test-orbstack-load.sh, ripristino isolato
e sonde single e dual. Il carico concorrente è sintetico e il guasto della
porta di prova non equivale alla perdita fisica del Mac. La verifica
settimanale decodifica i dump. La ricostruzione applicativa è stata
collaudata su dati sintetici. Nessun VPS acquistato.
