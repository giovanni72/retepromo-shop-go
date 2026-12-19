# 02 · Sicurezza e autorizzazioni

[Indice](README.md) · Verifica difensiva dei controlli previsti e test esistenti su dati sintetici

[bootstrap/surfaces.go](../../bootstrap/surfaces.go) imposta la sessione cliente sul percorso / e quella amministrativa su /admin, con nomi diversi e dominio esplicitamente vuoto. La prima usa shop_sessions. I gruppi usano rispettivamente Customer e User. La condivisione delle proprietà amministrative verifica la sessione corrente. L’accesso anonimo a /admin ha portato al login anche nella preview.

| Attore o controllo | Esito osservato nella suite Go |
|---|---|
| Amministratore delegato | TestDelegatedAdministratorCannotGrantOrChangeHigherPermissions e revoca delle sessioni superati |
| Operatore catalogo, ordini o pagamenti | [TestAdminActionHTTPMatrix](../../tests/feature/admin_access_test.go) copre undici combinazioni, tra cui creazione, importazione, eliminazione, incasso e rimborso |
| Proprietario | TestAdminPackageApprovalRequiresOwnerSessionAndPassword e TestAdminPublisherChangesRequireTheOwnerAndCurrentPassword superati |
| Cliente ospite | TestGuestCheckoutIsOptionalAndReceiptsBelongToTheirBrowser superato |
| Media e allegati | TestPersonalMediaIsIsolatedFromOtherAdministratorsAndTheCatalog e TestMediaDocumentsStayPrivateAndOutOfImagePickers superati |
| Form | TestExpiredInertiaFormsGoBackWithANotice e TestProductPrecognitionChecksAvailabilityWithoutSaving superati |

La matrice HTTP distingue il rifiuto per permesso insufficiente dalla normale validazione della richiesta. Un 422 atteso dimostra il raggiungimento del validatore, non il successo di una scrittura. La copertura delle istruzioni di support/adminaccess è 74,7%.

**Limiti.** go mod verify ha confermato l’integrità dei moduli locali. La verifica non valuta gli avvisi di sicurezza delle dipendenze. Non sono state fatte prove offensive, consultazioni di segreti reali o verifiche complete di ogni campo dei log, ogni rotta e ogni configurazione di produzione. Non si assegna una certificazione di sicurezza. Per una release conservare un inventario delle versioni e gli esiti aggiornati dei controlli difensivi sulle dipendenze.
