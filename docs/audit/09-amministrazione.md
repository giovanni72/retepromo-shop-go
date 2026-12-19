# 09 · Interfaccia amministrativa

[Indice](README.md) · 80 pagine Vue sotto resources/js/pages/Admin

La suite Node controlla la corrispondenza tra rotte e layout, l’uso di PageHeader, breadcrumb, Alert e colore amministrativo. Verifica anche errori associati al tab prodotto, gestione delle cartelle e azioni di pagamento. Tutti i 34 test Node, inclusi quelli di vetrina, sono passati.

| Prova Chrome | Campione | Esito |
|---|---|---|
| [Dashboard e spazio rete](../../tests/dashboard-media-space.mjs) | 375 e 1.440 px, dati sintetici | Passano blocchi di 20 + 2, filtri, contenimento orizzontale e ritorno del focus |
| [Popup](../../tests/popups.mjs) | 390 e 1.440 px, pagine esportate da TestPopupBrowserFixtures | Entrambe le dimensioni superate |
| Login preview | Accesso anonimo a /admin a 390 e 1.440 px | Destinazione /admin/login, un h1, nessuno scorrimento orizzontale |
| [Configuratore](../../tests/configurator-availability.mjs) | 1.440 px, dati Inertia di test, bundle locale | Prodotto pronto superato, interruzione sul menu delle impostazioni |

## AUD-09-01 · Il test amministrativo omette Listini

L’asserzione alla riga 182 attende types, positions, codes, tiers e matrix. Nel menu appare anche lists fra tiers e matrix. [AdminLayout.vue](../../resources/js/layouts/AdminLayout.vue) riga 114 e [admin_catalog.go](../../routes/admin_catalog.go) riga 106 concordano. TestPrintSharedLists e TestPrintListBatch passano. Le evidenze indicano un elenco atteso superato. Conservare la voce Listini e aggiornare in B la verifica di ordine e visibilità. La prova browser si ferma prima dei successivi controlli di assenza del modulo.

**Manutenibilità.** ProductForm.vue ha 1.270 righe, Orders/Show.vue 1.001, Orders/Editor.vue 963. Prima di separare sezioni, preservare stato, errori per tab e gestione delle revisioni. La lunghezza da sola non è un’anomalia.

Nessun accesso autenticato alla preview. La copertura amministrativa combina prove HTTP, controlli statici e fixture browser. Restano da ispezionare visivamente tutte le pagine interne con sessioni per ruolo, tablet e tastiera.
