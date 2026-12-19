# 08 · Affidabilità e ripresa

[Indice](README.md) · Esecuzione dei test di guasto già predisposti

| Evento | Verifica superata | Cosa dimostra |
|---|---|---|
| Renderer lento o errore in apertura | TestRendererTimeoutFallbackAndRecovery, TestOpeningPanicIsIsolated | Recupero o isolamento del caso simulato |
| Processo terminato o database indisponibile | TestShopNetwork | Il banco di prova ha osservato riavvii, indisponibilità e superamento delle asserzioni di rete |
| Trasferimento interrotto | TestKoalaFTPSImportsImagesAndResumesAfterTransferFailure | Ripresa dei media nel laboratorio FTPS |
| Import ripetuto | TestCatalogSourceImportResumesAndDeduplicatesUsingSourceReceipts | Riuso delle ricevute per evitare duplicazioni |
| Email ordine fallita | TestOrderEmailFailureCanBeRetriedWithoutLosingAttemptHistory | Nuovo invio con storico conservato |
| Pagamento in elaborazione | TestPaymentLeaseSkipsLockedAttempt e TestPaymentLeaseExpiresDuringInspection | Rispetto delle prenotazioni temporanee |
| Scadenza durante il pagamento | TestStripeExpirationReconcilesPaymentAlreadyCompleted | Riconciliazione con operazione già completata |
| Backup alterato | test-network-recovery.sh | Rifiuto del campione alterato e controllo del ripristino valido |

La [pianificazione](../../commands/schedule.go) prevede riconciliazione pagamenti, ricevute, import e manutenzione ogni minuto. Il recupero Koala dipende dall’attivazione del modulo. [receipts.go](../../support/checkout/receipts.go) recupera tentativi scaduti e assegna una prenotazione di cinque minuti. L’esecuzione di un invio e la registrazione sul database sono passaggi distinti. Il caso di arresto dopo accettazione SMTP e prima della conferma locale merita una simulazione dedicata. Nessun duplicato osservato in questo audit.

Non è stata forzata l’esecuzione dello scheduler reale. Spazio esaurito, riavvio completo della macchina, perdita del nodo e tempi di ripresa su backup delle dimensioni di produzione rimangono da provare in laboratorio. [Vincoli operativi](12-produzione.md).
