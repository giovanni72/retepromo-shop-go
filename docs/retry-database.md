# Retry PostgreSQL e scritture duplicate

## DB-1 — Riproduzione

Eseguire `go test -count=1 ./tests/feature -run 'DatabaseRetryEffects|ConcurrentRetryReceipt'` senza URL database esterni. Il test usa il PostgreSQL temporaneo della suite, un pool separato dalla transazione di rollback e un driver pgx di test. Simula la perdita della risposta con EOF inatteso, senza spegnere server o modificare Laravel.

Con Laravel Go 0.5.0 la perdita prima della scrittura produce un incremento, dopo la scrittura ne produce due. In transazione il primo errore causa rollback. Una conferma persa dopo COMMIT restituisce errore ma il valore resta salvato. Otto inserimenti concorrenti con la stessa chiave e un retry producono una sola ricevuta. Verificare sempre lo stato persistito prima di ripetere operazioni con esito incerto.

## DB-2 — Pubblicazione in coda

La migrazione 000160 registra una ricevuta nello stesso INSERT PostgreSQL del job. Ogni database negozio mantiene le proprie ricevute. La chiave comprende coda, ID Laravel e istante di pubblicazione fornito dal driver. Un retry SQL conserva tutti e tre i valori. Il duplicato viene ignorato anche dopo che il worker ha rimosso la riga. Un nuovo dispatch ha un nuovo ID e una ripubblicazione manuale dello stesso ID usa un nuovo istante. Due pubblicazioni dello stesso ID alla stessa data e ora, alla precisione del database, sono considerate identiche.

La pulizia oraria elimina le ricevute più vecchie di 24 ore secondo l'orologio PostgreSQL. Restano esclusi i trasporti diversi dalla coda SQL e i payload privi di ID. La tabella configurata deve contenere i payload JSON di Laravel. La protezione riguarda la pubblicazione, mentre i worker mantengono le proprie regole di prenotazione e recupero. Nessuna riscrittura dei job preesistenti.

Controlli in `TestQueueRetryPublication` su risposta persa, ritardo, consumo, nuova pubblicazione e batch. Per gli aggiornamenti SaaS eseguire anche `go test . -run TestShopNetwork -count=1`.

## DB-3 — Email di accesso

I tre punti che usano Mail.Queue passano dalla protezione DB-2. In `TestAuthMailLostReply` ogni richiesta provoca due INSERT, un job e un messaggio acquisito dal trasporto di test. Sono coperti reset amministratore, registrazione cliente, reinvio richiesto e reset cliente con link inglesi. Il reinvio mantiene un ID proprio. Restano invariati template, scadenze, firme, limiti e risposte HTTP.

Le notifiche ordine conservano il registro dei tentativi, la prenotazione e lo stato unknown per gli esiti incerti. I flussi fuori dalla coda SQL seguono le rispettive regole. La deduplicazione SQL non garantisce la consegna SMTP unica se il server accetta una mail e perde la risposta.

## DB-4 — Koala e catalogo centrale

La ricevuta DB-2 protegge sia il risveglio immediato sia i job media differiti. L'ID di pubblicazione cambia per un nuovo dispatch, anche se riprende lo stesso lotto. Il lock applicativo per negozio, lotto e slot continua a coordinare scheduler e pannello. Generazione, lease e ricevute di import restano responsabili dello stato del lotto. Koala rimane riservato al centrale.

In `TestKoalaConcurrentWakeLostReply` sedici richieste concorrenti e una conferma persa producono un job contenuti. I due slot media mantengono un job ciascuno dopo i rispettivi retry. Il worker rispetta il ritardo e la pausa. `TestKoalaQueuePauseAndRecovery` verifica il recupero del lotto e le ricevute prodotto. Per verificare anche import, modifiche locali e trasferimenti eseguire `bash scripts/test-central-module.sh` e `bash scripts/test-koala-module.sh` con i servizi di prova isolati.

## DB-5 — Conferma degli ordini

Solo quando Laravel segnala TransactionUnknown dopo il completamento del lavoro, il checkout interroga il writer per riferimento, carrello, revisione e proprietario. Per un ospite occorrono il token corrispondente e l'assenza di un cliente associato. La pubblicazione amministrativa verifica bozza, revisione, ordine pubblicato e storico dello stesso amministratore. Senza riscontro, in caso di cancellazione del contesto o di errore di lettura resta l'errore originale. Nessuna seconda esecuzione per commit incerto. I retry per deadlock e conflitti di serializzazione restano separati.

Le prove di checkout registrato, ospite e amministrativo vengono eseguite sia normalmente sia con perdita della risposta dopo il commit reale su database temporanei dedicati. Il ruolo PostgreSQL di test deve poter creare database. Verificare anche la ripetizione della richiesta, lo stock e lo storico commerciale.

## DB-6 — Pagamenti, rimborsi e webhook

In caso di commit incerto si verifica sul writer la registrazione locale dell'incasso manuale, della cancellazione, della sessione di pagamento, della richiesta o dell'esito del rimborso e dell'evento ricevuto. La prova dipende dall'operazione e comprende i riferimenti del tentativo o dell'ordine. Per i webhook si controllano provider, ambiente, identificativo evento e tentativo. Per gli esiti del provider si verifica anche il rilascio del lease.

Il recupero non invoca il gateway. Restano attive le chiavi di idempotenza del provider, la verifica delle firme, i lock e la riconciliazione periodica. In assenza di prova si conserva l'errore. I test ManualPaymentLostCommit e OnlineLostCommit simulano anche l'assenza del pagamento dopo un rollback e i retry delle notifiche. Le suite Stripe e PayPal usano gateway di test.

## DB-7 — Magazzino, carrello e configuratore

Le variazioni di stock e la scrittura dei movimenti richiedono una transazione. La prova stock_rollback simula un commit non eseguito dopo la preparazione del movimento. Ordine e movimento devono risultare assenti, carrello e giacenza invariati. La conferma successiva e il replay producono un solo addebito.

Per aggiunte, modifiche, eliminazioni, coupon, configurazioni e unione dei carrelli, il salvataggio della revisione restituisce anche xmin della riga PostgreSQL. Se la risposta al commit si perde, la richiesta verifica sul writer identificativo, proprietario, revisione e versione fisica della riga. Per gli ospiti si verifica anche la validità del carrello. Il controllo vale per la singola transazione. Se la riga è già cambiata di nuovo o la prova manca, il sistema conserva l'errore senza ripetere la modifica. Due nuove richieste di aggiunta ordinaria rimangono distinte.

Le prove ShopCartAcceptsNativeFormsLostCommit, ShopCartMergeLostCommit e ConfiguratorNativeLostCommit coprono anche le modifiche successive, il carrello ospite, le quantità e gli allegati. L'iniezione del guasto parte dopo le migrazioni del database di test.

## DB-8 — Revisioni ed eliminazioni condizionali

Profilo cliente, stato della guida iniziale, eliminazione delle bozze e dei documenti ordine eseguono ciascuna scrittura in transazione. RETURNING acquisisce l'identificativo completo della transazione e l'istante di avvio del server. Se la conferma manca, si accetta il risultato positivo solo quando il primario ha lo stesso istante di avvio e pg_xact_status conferma il commit. Un rollback, una verifica impossibile o il cambio di istanza mantengono l'errore. Nessuna riscrittura automatica.

Se il comando completato non ha trovato righe, rimangono valide le risposte per revisione obsoleta, documento assente e benvenuto già visto. Le prove LostCommit coprono anche il documento di un altro ordine, la seconda eliminazione, il rollback del profilo e il successivo invio volontario.

## DB-9 — Registro SaaS e monitoraggio

Il registro centrale usa pgx direttamente. I retry del query builder Laravel non si applicano a queste connessioni. La creazione dei negozi verifica già identità e dominio prima di compensare un errore, mentre i contratti confrontano versione e operazione. I trasferimenti mantengono le proprie procedure di recupero.

Bozza del piano, pubblicazione, impostazioni e archiviazione verificano un COMMIT dubbio tramite identificativo della transazione e avvio del primario, con un limite di tre secondi per la lettura. Il codice non ripete la vendita o la pubblicazione. Il ritiro delle credenziali iniziali e la voce di storico avvengono in un solo comando. Una nuova verifica recupera la data salvata senza produrre un secondo evento.

Ogni 30 secondi il messaggio `SaaS registry pool` riporta limite, connessioni aperte e occupate, acquisizioni annullate e attese cumulative del pool pgx. Si tratta di dati separati dai pool applicativi e dalle sessioni dedicate ai lock. I messaggi `SaaS registry commit recovered` e `SaaS registry commit unconfirmed` identificano l'operazione senza includere query o credenziali. In caso di esito incerto verificare prima versione e storico. La suite TestPlanRegistry copre registri nuovi e preesistenti, rollback, conferma persa e ritiro ripetuto.

## DB-10 — Regressione e diagnosi

Dalla radice del progetto eseguire `bash scripts/test-database-retries.sh`. Il comando avvia un PostgreSQL 17 temporaneo su loopback, genera le credenziali di prova e rimuove il container in uscita. Verifica le fasi DB-1–DB-9, incluso il caso in cui entrambe le letture di verifica falliscono dopo il commit del profilo. La risposta rimane un errore, la revisione avanza una sola volta e il successivo invio con revisione vecchia viene rifiutato.

Per la regressione estesa usare la suite Go senza URL database esterni, i controlli frontend e le prove di integrazione dedicate.

```sh
go vet ./...
go test -count=1 ./...
npm run check
npm run types:check
node --test tests/*.test.mjs
bash scripts/test-central-module.sh
bash scripts/test-koala-module.sh
bash scripts/test-shared-catalog.sh
bash scripts/test-transfer.sh
bash scripts/test-network-plan.sh
bash scripts/test-network-recovery.sh
```

Per un esito dubbio controllare prima il riferimento e lo stato sul primario, poi storico, movimenti, ricevute o stato del provider secondo il flusso. Evitare nuovi invii finché l'esito resta incerto. Le prove simulano guasti del driver e usano provider di test. Non coprono il failover fisico del cluster o la consegna esattamente una volta da parte di servizi esterni.

Riferimento tecnico per la verifica delle transazioni recenti tramite pg_xact_status nella [documentazione PostgreSQL 17](https://www.postgresql.org/docs/17/functions-info.html#FUNCTIONS-PG-SNAPSHOT).

Nel collaudo DB-10 la suite Go ha superato 471 test principali e ne ha saltati 25. Le esecuzioni dedicate hanno coperto 18 dei 25, inclusi registro, recupero, moduli e trasferimenti. La selezione retry ha superato 19 test principali e il frontend 70. I conteggi si sovrappongono.

Il laboratorio del catalogo condiviso usa 1.000 immagini PNG distinte temporanee se trova meno di 1.000 originali. Nel collaudo erano disponibili 117 originali. La prova con immagini generate ha verificato 1.000 prodotti per ciascuno di tre negozi, nessun duplicato al replay, 1.000 contenuti distinti e 3.000 richieste immagini senza errori. Questi dati verificano la funzionalità e non stimano le prestazioni con fotografie reali.

## Prove di pre-produzione

Queste prove sono da eseguire prima di chiudere la [checklist database](rete-operativa.md#checklist-database-di-pre-produzione). La CI esegue `scripts/test-database-retries.sh` nel job `integration` con PostgreSQL temporaneo e guasti simulati nel driver. Per verificare anche il trasporto di pgx servono le prove seguenti.

### Preparazione

Usare un cluster dedicato con dati sintetici, pagamenti in modalità test e posta intercettata. Escludere la preview 8000 e la produzione. Annotare commit, versioni di pgx e PostgreSQL, modalità di replica, soglie concordate di fermo e perdita dati, stato iniziale e procedura di ripristino verificata. Eseguire prima la suite sui retry come riferimento.

Per ogni scenario usare riferimenti univoci per un checkout con movimento di magazzino, una modifica profilo con revisione e un cambio piano nel registro SaaS. Conservare il riferimento originale per ogni reinvio. Registrare tempi e risposte senza credenziali o dati personali.

### Interruzione TCP

1. Inserire un proxy di prova fra applicazione e database. In due esecuzioni distinte chiudere la connessione prima di inoltrare COMMIT e dopo aver ricevuto la conferma dal server, trattenendola prima che arrivi al client. Documentare il punto di interruzione effettivo.
2. Verificare da una connessione indipendente sul primario il rollback nel primo caso e la singola scrittura nel secondo. Se il punto di interruzione non è dimostrabile, ripetere la prova con un nuovo riferimento.
3. Ripristinare la rete. Controllare il recupero del pool e confrontare risposta, ricevute e stato persistito. Se la verifica fallisce, l'applicazione deve segnalare l'incertezza. Riconciliare prima di autorizzare il reinvio.

### Failover PostgreSQL

1. Verificare la replica e annotare le posizioni WAL prima della prova. Durante un commit con risposta trattenuta, impedire al vecchio primario di accettare scritture e confermare l'isolamento prima di promuovere la replica.
2. Spostare l'endpoint di scrittura sul nuovo primario. Verificare che esista un solo nodo scrivibile e che web, code e registro si riconnettano. Dopo il cambio di server usare riferimenti applicativi e storico per riconciliare gli esiti incerti. Il solo identificativo di transazione non basta.
3. Misurare il tempo fino alla prima nuova scrittura riuscita e confrontare i dati confermati prima del guasto con quelli presenti dopo la promozione. Registrare eventuali perdite anche con replica asincrona. Riallineare il vecchio nodo come replica prima di riammetterlo e verificare la topologia finale.

### Criteri di chiusura

Confrontare prima e dopo il reinvio controllato ordine, addebito di prova, giacenza, revisioni, storico dei piani e messaggi in coda. Ogni operazione completata deve avere un solo effetto previsto, ogni rollback nessun effetto residuo. Bloccare la chiusura per duplicati, successi non confermati, esiti irrisolti, perdita di scritture confermate o superamento delle soglie concordate. Allegare al verbale evidenze, tempi, anomalie e risultato della ripetizione dopo eventuali correzioni.
