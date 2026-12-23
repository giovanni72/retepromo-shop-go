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
