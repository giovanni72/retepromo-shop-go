# 04 · Database e integrità

[Indice](README.md) · PostgreSQL 17 in container temporanei

Il [registro](../../database/migrations/migrations.go) contiene 135 nomi distinti, fino a 2026_12_19_000130_store_popups. La numerazione finale è diversa dal conteggio. Le suite feature creano lo schema di prova. Il registro di rete in internal/shops/registry.go segue un ciclo separato.

- [Ordini](../../database/migrations/2026_12_03_000019_create_shop_orders.go) impone unicità sulla coppia carrello e revisione. La migrazione 000033 ammette bozze con entrambi i valori assenti e vincola la coppia. [Place](../../support/checkout/order.go) usa una transazione e verifica anche la titolarità nel recupero della richiesta precedente.
- [Magazzino](../../support/checkout/stock.go) registra movimenti per revisione e limita l’aggiornamento alle giacenze compatibili. Passano TestAdminOrderDraftsConfirmAndReviseWithStockAndHistory e TestCheckoutOrderRechecksTotalAndCommitsOnlyOnce.
- TestBulkProductsAreAtomicAndSecondaryCategoriesRemainSearchable e TestKoalaTaxonomyCanRetryAfterRolledBackWrite confermano i casi di annullamento e ripresa coperti.
- [TestDeploymentSchemaAcceptsOnlyAnAppliedPrefix](../../tests/feature/release_upgrade_test.go) accetta una coda di migrazioni da pianificare, impedisce lo stato pronto finché pendente e rifiuta buchi nella sequenza.

## AUD-04-01 · Prova storica incompleta

Lo [script](../../tests/configurator-migration.sh) migra con il binario di 819d043 alla riga 85. Dopo il clone del database alle righe 137–144 passa al test corrente senza migrare con il nuovo binario. Il primo controllo restituisce 503 not ready. Le richieste successive restituiscono 500 per la colonna price_display assente. La [migrazione 000121](../../database/migrations/2026_12_17_000121_price_display.go) la introduce.

Nella controprova su un nuovo clone temporaneo, prima di run_step current, è stato eseguito il comando del nuovo binario `migrate --force` solo sul database rp7_module. Applicate 21 migrazioni. Test HTTP e procedura guidata IT/EN superati. Prima risultavano 1 ordine, 62.000 centesimi e stock 550. Dopo gli acquisti simulati risultavano 3 ordini, 178.000 centesimi e stock 450. Combinazioni e prezzi sono rimasti rispettivamente 122 e 1.220. Il difetto documentato riguarda la sequenza di collaudo. [Rientro](12-produzione.md).

**Limiti.** Copertura delle istruzioni di migrazione 87,9%. Non sono stati ispezionati dati clienti, record orfani di negozi reali, piani di tutte le query o costi degli indici su cataloghi da 100.000 prodotti.
