# 12 · Produzione, backup e ritorno di versione

[Indice](README.md) · Stato osservato il 19 dicembre 2026

## Preview OrbStack

Il servizio rp-shop-web della VM ubuntu eseguiva la release **0.4.0-dev.203**. Lo stato di deployment riportava fenced=false. L’impronta del processo e active.binary_sha256 coincidevano.

```text
d3a915644a5dc3e3abcf2b0ee89763804694712d2acced069bd418ab519cfc2b
```

La porta 8000 ha risposto ready e il servizio SSR locale sulla 13714 ha restituito OK. La corrispondenza tra processo e manifesto non prova che la build contenga esattamente il commit 3d0306d. Nessun servizio riavviato, nessuna release attivata.

## Ripristino e rientro

Il [test network-recovery](../../scripts/test-network-recovery.sh) ha verificato su PostgreSQL 17 isolato il rifiuto della copia a database acceso, il ripristino dei dati e dei media previsti e il rifiuto dell’archivio alterato. Anche TestVerifyRequiresTheExactPrivateSnapshot è passato. I test Python di conservazione lavorano su cartelle fittizie.

**AUD-12-01 · Rientro storico non convalidato.** Dopo la [controprova con 21 migrazioni](04-database.md), è stata completata fino al primo errore anche la seconda parte di tests/configurator-migration.sh. Rimosso il modulo dal registro di prova secondo lo script, il clone module → return ha conservato 3 ordini per 178.000 centesimi, 2 file, 122 combinazioni, 1.220 prezzi e stock 450. Il binario 819d043 sul database aggiornato ha restituito **503 not ready** a TestConfiguratorMigration riga 38. Non è stato raggiunto il confronto finale degli acquisti dopo il rientro.

La vecchia build registra 114 migrazioni. In 819d043, support/operations/infrastructure.go funzione schema considera errore le migrazioni successive all’ultima nota. L’esito è coerente con questa protezione e con la [precondizione di compatibilità](../configuratore-fase-7/README.md) della procedura storica. Non si generalizza il risultato ad altre coppie di versioni. Nessuna perdita di ordini osservata nel clone controllato.

**Condizioni prima della pubblicazione.** Provare una coppia di release effettivamente candidata, con schema compatibile o percorso di recupero verificato. Confrontare ordini successivi al passaggio, stock, allegati, pagamenti e listini prima di riaprire. Ripristinare il solo dump iniziale escluderebbe gli acquisti successivi. Non forzare lo stato pronto.

Rimangono da attestare su ambiente equivalente alla produzione tempi e perdita massima ammissibile di ripristino, copia fuori nodo, rinnovo certificati, allarmi, rotazione log, saturazione e riavvio completo. Il superamento del test di backup sintetico non equivale a una prova di continuità del servizio reale.
