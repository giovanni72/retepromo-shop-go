# 06 · Moduli e indipendenza della build

[Indice](README.md) · Compilazioni, attivazione, indisponibilità e contratti

**I mockup appartengono al Configuratore prodotto.** La [guida funzionale](../configuratore.md#mockup-degli-ordini) distingue l’interruttore dei mockup dalla disponibilità del configuratore. Disattivare i mockup sospende proposte e link, mentre stampe e file del configuratore restano disponibili. Il [test degli ordini](../../tests/feature/order_mockups_test.go) passa per ordine neutro, proposta, revisione, sospensione e storico.

## AUD-06-01 · La base richiede i sorgenti del configuratore

| Scenario | Risultato |
|---|---|
| Repository completo, modulo disabilitato o indisponibile | Passano TestConfiguratorUnavailableProtectsShopAndAdmin e TestConfiguratorDisabledAfterNeutralQuote. Il secondo blocca la conferma di un preventivo già configurato, conserva la riga e consente la rimozione esplicita |
| Repository completo, build del modulo | Bundle pilot e admin generati, rispettivamente 22,80 e 35,38 kB gzip di JavaScript |
| Base senza sorgenti premium | Due esecuzioni di bash tests/configurator-base.sh fallite durante go build dopo typecheck e build SSR |

Il [collaudo della base](../../tests/configurator-base.sh) esclude dal proprio albero temporaneo modules/product-configurator e packages. L’errore è `handlers/admin/orders/orders.go:17:2: package app/modules/product-configurator/mockups is not in std`. Conferma indipendente con `go list -deps .`. Anche [routes/shop.go](../../routes/shop.go) riga 5 e [routes/web.go](../../routes/web.go) riga 6 importano quel pacchetto. Il [dettaglio ordine](../../handlers/admin/orders/orders.go) alle righe 120–128 consulta MockupEnabled e ConfiguratorViews prima di richiedere la proposta. Questa condizione opera dopo la compilazione.

**Impatto e decisione.** P1 per la distribuzione separata descritta nella [fase 4](../configuratore-fase-4.md). Il difetto non dimostra un fermo dei negozi che usano il binario completo. Mantenere nel configuratore logica e gestione dei mockup. Per la macrofase B valutare un contratto di integrazione che lasci compilare rotte e ordini senza sorgenti premium. Accettare solo dopo build indipendente, confronto degli asset, ciclo pilota e prove degli ordini con funzionalità attiva e sospesa.

## Altri controlli

- **Catalogo centrale.** Otto test superati con test-central-module.sh. Verificati anche 1.000 prodotti per negozio in tre database separati.
- **Koala.** Dodici test superati con test-koala-module.sh, incluse paginazione MariaDB, riuso ricevute, ripresa FTPS, categorie e lavori concorrenti.
- **Stripe.** TestPaymentModuleRequiresTokenAndBoundAccount, TestStripeIsolationAcrossDisabledShops e prove locali su importi, conferme e rimborsi superati. Nessun addebito esterno.
- **Configuratore.** [Migrazione](04-database.md) e [menu amministrativo](09-amministrazione.md) hanno mostrato altri due problemi di collaudo. Il ciclo pilota completo richiede la build indipendente. Non si dichiara superato.
