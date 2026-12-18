# Fase 5 · Carrello, checkout e ordini

> **Documento storico.** Collaudo del ciclo commerciale durante
> l’estrazione. Per l’operatività corrente consulta la
> [guida al configuratore](configuratore.md) e la [guida del negozio](guida-negozio.md).

13 dicembre 2026 · [Piano di implementazione](piano-implementazione-configuratore.md)

## Comportamento

| Situazione | Risultato |
|---|---|
| Modulo accessorio irraggiungibile, carrello ordinario | Acquisto e conferma disponibili. |
| Carrello con configurazioni neutre o stampate, modulo assente | I gruppi restano salvati con gli allegati. La conferma è sospesa. Il cliente può rimuovere esplicitamente un intero gruppo. |
| Accesso del cliente con carrello ospite | Le righe mantengono identificatore, scelte e allegati. Due tirature separate restano distinte anche a parità di variante. |
| Ripristino del motore | Il carrello ripete il calcolo. Il checkout richiede una nuova conferma se cambia il risultato esaminato. |
| Ordine già acquisito | Storico, ricevute, riepiloghi per le notifiche e download autorizzati usano i dati conservati dallo shop. |
| Revisione amministrativa | A parità di varianti e quantità per variante si conservano i costi della tiratura. Cambiare la distribuzione, anche a parità di pezzi totali, richiede il ricalcolo. |

Quando il proprietario sceglie **Disabilita** in **Moduli**, lo shop aggiorna i conteggi di carrelli attivi e configurazioni, comprese quelle neutre. Esclude i carrelli ospite scaduti. In caso di errore occorre ripetere la verifica prima di confermare. Sono conteggi al momento della lettura, soggetti a variazioni fino alla disattivazione. Il pannello non espone identità o contenuti dei carrelli.

## Controlli commerciali

Il [calcolo preliminare](../support/cart/print_plan.go) raggruppa le tirature per prodotto. Prima delle transazioni di scrittura lo shop verifica il servizio e chiede le lavorazioni applicabili. Le decisioni valgono per la singola operazione. In transazione ricontrolla identificatori, SKU, quantità, scelte e matrice di stampa. Lo shop determina prezzi merce, disponibilità, imposte e sconti e confronta gli importi con il preventivo o con l’impronta dell’ordine esaminato. Le modifiche alle anagrafiche di stampa condividono il coordinamento usato dai listini con il checkout.

L’[aggiunta](../handlers/shop/cartitems/configurations.go) usa la chiave della richiesta e la sessione per identificare la configurazione. Il reinvio della stessa fornitura verifica anche nome e impronta dei file. Un errore annulla insieme righe e allegati. Una richiesta già ordinata sullo stesso carrello viene respinta anche dopo lo svuotamento, usando l’ordine e le revisioni precedenti. Nessuna migrazione aggiuntiva.

## Collaudo locale

- [Test su socket](../tests/feature/configurator_module_test.go) con interruzione tra preventivo e aggiunta, cambio di revisione dello scaglione durante il calcolo, arresto dopo la verifica di disponibilità e prima della chiamata di prezzo al checkout. Nessun ordine o movimento di stock nei tentativi respinti. Verificato anche un ordine ordinario da un altro browser con il servizio fermo.
- [Ciclo della fornitura](../tests/feature/product_customizations_test.go) con reinvio, prezzo errato con allegato, fusione dei carrelli, rimozione, riattivazione, impianto, coupon, revisione bloccata e successiva pubblicazione. Verificati ricevuta e file con modulo assente, accesso negato a un ruolo senza permesso ordini e file non disponibile con un altro identificatore ordine.
- [Riepiloghi email](../support/checkout/notifications_test.go) da dati storici e test delle notifiche dello shop. Nessuna email reale inviata.
- [Prova in Chromium](../tests/configurator-views.mjs) tramite `tests/configurator-pilot.sh` come in [fase 4](configuratore-fase-4.md). Il pannello ha mostrato un carrello con due configurazioni. La conferma di disattivazione è stata annullata.
- Su PostgreSQL usa e getta eseguire `go test -count=1 ./...` e `go vet ./...`. Per il frontend usare `npm run check`, `node --test tests/*.test.mjs` e `tests/configurator-base.sh` per typecheck, compilazione senza sorgenti premium e confronto degli asset pubblici e SSR.

La fase 5 mantiene il pacchetto 3.0.0 della fase 4. Le modifiche riguardano lo shop. I test usano dati di prova, comprese le strutture degli ordini precedenti, e servizi locali. L’esercizio del supervisore di sistema e la migrazione di un impianto reale appartengono alle fasi 6 e 7.
