# Retry PostgreSQL e scritture duplicate

## DB-1 — Riproduzione

Eseguire `go test -count=1 ./tests/feature -run 'DatabaseRetryEffects|ConcurrentRetryReceipt'` senza URL database esterni. Il test usa il PostgreSQL temporaneo della suite, un pool separato dalla transazione di rollback e un driver pgx di test. Simula la perdita della risposta con EOF inatteso, senza spegnere server o modificare Laravel.

Con Laravel Go 0.5.0 la perdita prima della scrittura produce un incremento, dopo la scrittura ne produce due. In transazione il primo errore causa rollback. Una conferma persa dopo COMMIT restituisce errore ma il valore resta salvato. Otto inserimenti concorrenti con la stessa chiave e un retry producono una sola ricevuta. Verificare sempre lo stato persistito prima di ripetere operazioni con esito incerto.
