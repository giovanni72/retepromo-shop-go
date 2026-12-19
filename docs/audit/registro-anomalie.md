# Registro delle anomalie

[Esiti successivi della macrofase B](consolidamento.md)

[Indice](README.md) · Alla chiusura di A tutti i rilievi erano aperti. Le complessità sono stime preliminari. Nessuna correzione in A.

| ID e fonte | Priorità | Evidenza e impatto | Complessità |
|---|---|---|---|
| [AUD-06-01](06-moduli.md) | P1 | Build separata bloccata dal pacchetto mockups. Due riproduzioni | Alta |
| [AUD-12-01](12-produzione.md) | P1 | Rientro a 819d043 su schema aggiornato fermo a 503. Manca una prova di ritorno compatibile per questa coppia | Alta |
| [AUD-04-01](04-database.md) | P2 | Lo script storico omette le migrazioni correnti. 503 e 500 nella prova originale, avanzamento riuscito dopo 21 migrazioni | Media |
| [AUD-09-01](09-amministrazione.md) | P2 | Attese obsolete del browser sulla voce Listini. I controlli successivi non vengono eseguiti | Bassa |
| [AUD-11-01](11-testing.md) | P2 | Il workflow ordinario non intercetta i tre fallimenti degli script dedicati | Media |
| [AUD-10-01](10-vetrina.md) | P3 | Messaggio statico italiano in un ramo del coupon anche con lingua inglese. Evidenza da codice | Bassa |

## Come chiuderli in macrofase B

1. **06-01.** Preservare i mockup nel configuratore. Rendere indipendente la compilazione della base. Verificare build pulita, impronte degli asset, ciclo pilota, ordine neutro, sospensione e riattivazione con storico.
2. **04-01.** Esplicitare nello scenario storico le migrazioni previste prima delle richieste. Ottenere ready, procedura guidata IT/EN completata e confronto dei dati dopo le vendite.
3. **12-01.** Stabilire le coppie di versioni supportate. Verificare il rientro con una versione compatibile e dati successivi al passaggio. Sulle coppie incompatibili verificare il blocco preventivo e una via di recupero. Nessuna disattivazione della protezione dello schema.
4. **09-01.** Allineare il test al menu previsto e arrivare alla fine dei casi modulo disponibile e assente. Confermare i permessi di Listini.
5. **10-01.** Collegare la frase alla lingua del negozio e verificare carrello, riepilogo e checkout in italiano e inglese, senza variazioni di importo.
6. **11-01.** Integrare i controlli stabilizzati nel workflow e verificare che una regressione venga segnalata. Mantenere separati i test che richiedono dati locali.

Il rientro e la mancata migrazione sono distinti. Il primo fallisce anche dopo aver risolto nella sola controprova il prerequisito del secondo.
