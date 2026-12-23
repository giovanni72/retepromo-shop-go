# Retry PostgreSQL e scritture duplicate

## DB-1 — Riproduzione

Eseguire `go test -count=1 ./tests/feature -run 'DatabaseRetryEffects|ConcurrentRetryReceipt'` senza URL database esterni. Il test usa il PostgreSQL temporaneo della suite, un pool separato dalla transazione di rollback e un driver pgx di test. Simula la perdita della risposta con EOF inatteso, senza spegnere server o modificare Laravel.

Con Laravel Go 0.5.0 la perdita prima della scrittura produce un incremento, dopo la scrittura ne produce due. In transazione il primo errore causa rollback. Una conferma persa dopo COMMIT restituisce errore ma il valore resta salvato. Otto inserimenti concorrenti con la stessa chiave e un retry producono una sola ricevuta. Verificare sempre lo stato persistito prima di ripetere operazioni con esito incerto.

## DB-2 — Pubblicazione in coda

La migrazione 000160 registra una ricevuta nello stesso INSERT PostgreSQL del job. Ogni database negozio mantiene le proprie ricevute. La chiave comprende coda, ID Laravel e istante di pubblicazione fornito dal driver. Un retry SQL conserva tutti e tre i valori. Il duplicato viene ignorato anche dopo che il worker ha rimosso la riga. Un nuovo dispatch ha un nuovo ID e una ripubblicazione manuale dello stesso ID usa un nuovo istante. Due pubblicazioni dello stesso ID alla stessa data e ora, alla precisione del database, sono considerate identiche.

La pulizia oraria elimina le ricevute più vecchie di 24 ore secondo l'orologio PostgreSQL. Restano esclusi i trasporti diversi dalla coda SQL e i payload privi di ID. La tabella configurata deve contenere i payload JSON di Laravel. La protezione riguarda la pubblicazione, mentre i worker mantengono le proprie regole di prenotazione e recupero. Nessuna riscrittura dei job preesistenti.

Controlli in `TestQueueRetryPublication` su risposta persa, ritardo, consumo, nuova pubblicazione e batch. Per gli aggiornamenti SaaS eseguire anche `go test . -run TestShopNetwork -count=1`.
