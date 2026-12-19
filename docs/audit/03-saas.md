# 03 · SaaS e separazione dei negozi

[Indice](README.md) · Integrazione locale PostgreSQL, Nginx e prova Linux ARM64

La rete usa il dominio per selezionare il negozio. [TestShopNetwork](../../network_test.go) usa un cluster dedicato e processi temporanei. Lanciato anche separatamente con [test-shop-network.sh](../../scripts/test-shop-network.sh), ha concluso in 102,461 s. Nessun negozio persistente è stato creato.

| Confine | Risultato |
|---|---|
| Dominio e TLS | test-network-plan.sh superato, incluso il 421 atteso per una combinazione incoerente |
| Processo | TestShopSandbox superato nella VM Linux. TestShopPressureIsolation, TestOpeningPanicIsIsolated e TestIndependentRenderers superati |
| Dati e connessioni | TestDatabaseBudget e controllo di rete superati. Tre database di laboratorio distinti per il catalogo |
| Servizi e pagamenti | TestStripeIsolationAcrossDisabledShops e TestKoalaQueueSeparatesLotsStoresAndMediaSlots superati |
| Amministrazione | Eseguiti i casi mounted_admin_precognition e confirmations_before_retirement, inclusa assistenza temporanea nel laboratorio |
| Recupero | Lo script esercita riavvii e indisponibilità intenzionali. L’esito finale è PASS |

Nel [laboratorio media](../../tests/feature/shared_catalog_test.go) ciascun negozio riceve 404 prima dell’assegnazione della prima immagine, poi 200 e 304 con ETag. Su ciascuno risultano 1.000 bozze, 1.000 collegamenti centrali e zero righe locali in media_files. La ripetizione del primo import non genera una seconda copia. [Tempi e spazio](07-prestazioni.md).

**Limiti.** Lo script di rete usa per default isolamento development. La prova Linux del singolo sandbox completa solo parte del quadro. Non sono stati verificati tutti i cicli di provisioning sotto saturazione, cookie e cache su ogni dominio reale o isolamento operativo di un’intera flotta Linux. Il profilo Go misura il 23,5% delle istruzioni di internal/shops e non include automaticamente ogni sottoprocesso esterno.
