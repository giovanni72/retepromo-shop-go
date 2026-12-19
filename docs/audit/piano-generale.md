# Piano generale e ripetibilità

[Indice](README.md) · Perimetro della macrofase A

**Oggetto.** Valutare la piattaforma e-commerce e SaaS, separare difetti riprodotti da prove mancanti e individuare le condizioni di rilascio. Il perimetro di scrittura nel repository è docs/audit. Le fasi B e C restano separate.

**Metodo.** Confronto della [documentazione di progetto](../architettura.md) con i sorgenti, consultazione delle guide installate Laravel for Go 0.4.0, test esistenti, controprove mirate, letture della preview e registrazione degli esiti. Per ogni fase il rapporto indica fonti, risultato e limiti. I fallimenti per prerequisiti ambientali sono stati ripetuti ove possibile.

**Ambienti.** macOS ARM64, Go 1.27.4, Node 24.22.1, Docker 29.8.2, PostgreSQL 17, MariaDB di laboratorio e Ubuntu OrbStack ARM64. Copia da git archive per la suite e clone locale con cronologia per i confronti. Dipendenze frontend copiate dall’installazione locale. I test su database hanno usato istanze temporanee. La preview 8000 è stata consultata senza sessioni personali. Nessun aggiornamento Git, installazione permanente, invio a clienti o modifica della configurazione dei negozi.

## Sequenza per ripetere l’audit

1. Fissare il commit, controllare lo stato Git e preparare copie isolate senza file di ambiente dei negozi. Accertare che DATABASE_URL e variabili di scrittura non puntino a servizi persistenti. Il supporto [tests/postgres.go](../../tests/postgres.go) usa un URL esterno quando presente.
2. Eseguire i comandi della [fase 11](11-testing.md). Usare cartelle temporanee distinte per profili, esportazioni HTML e artefatti. La prima esecuzione Go ha richiesto accesso alla cache locale e a Docker. La nuova esecuzione autorizzata ha completato la suite.
3. Dalla radice del clone, eseguire con bash gli script scripts/test-network-plan.sh, test-network-recovery.sh, test-shop-network.sh, test-central-module.sh e test-koala-module.sh. Per test-shared-catalog.sh predisporre 1.000 cartelle complete sotto storage/app/private/catalog-media e la VM ubuntu. Per le misure usare scripts/benchmark-network-linux.sh.
4. Con Git storico e Playwright disponibili eseguire bash tests/configurator-base.sh e bash tests/configurator-migration.sh. Conservare separatamente il risultato originale e la controprova descritta in [fase 04](04-database.md). Il riferimento storico è 819d043.
5. Con POPUP_FIXTURES e CONFIGURATOR_UI_DIR impostate a cartelle di prova, esportare le viste tramite TestPopupBrowserFixtures e TestConfiguratorUnavailableProtectsShopAndAdmin. Usare Node con tests/popups.mjs e tests/configurator-availability.mjs passando le rispettive cartelle. Eseguire tests/dashboard-media-space.mjs sulla build locale.
6. Verificare versione attiva e processo come descritto nella [guida OrbStack](../negozio-orbstack.md). Annotare separatamente risultati sulla preview, dati sintetici e osservazioni statiche.

**Priorità.** P0 indica un blocco critico dimostrato, P1 un impedimento grave a uno scenario previsto, P2 una lacuna significativa, P3 un difetto circoscritto, P4 un’opportunità. Gli scenari senza prove sufficienti restano limiti espliciti. La severità dei problemi di distribuzione si applica al percorso indicato.
