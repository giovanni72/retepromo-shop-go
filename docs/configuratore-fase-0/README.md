# Configuratore · Riferimento prima dell'estrazione

> **Documento storico.** Riferimento prima dell’estrazione del modulo.
> Per la versione in uso consulta la [guida al configuratore](../configuratore.md).

13 dicembre 2026 · codice applicativo `33cf4e0` · [Piano di implementazione](../piano-implementazione-configuratore.md)

**Fase 0 completata.** I quattro test Go selezionati sono passati due volte, inclusi i due casi di tiratura. Superati anche i cinque test di raggruppamento JavaScript. Le cifre seguenti sono valori attesi da conservare durante l'estrazione. I tempi sono misure di confronto locali.

## Dati e risultati economici

Il [test funzionale](../../tests/feature/product_customizations_test.go) crea una borsa semplice da 12,20 € e una maglia con due SKU, L blu da 10 € e M nera da 12 €. Il test osserva la maglia in tre stati successivi, senza codice, con A2 e con A1. La stessa anagrafica consente di confrontare le regole senza cambiare merce. Minimo merce e confezione di 2, minimo stampa di 3, IVA inclusa al 22%, 100 pezzi disponibili per SKU. Una combinazione attiva per codice, serigrafia a un colore sul fronte, A4, impianto di 500 centesimi per tiratura.

| Caso su 30 L e 20 M | Merce | Stampa con impianti | Imponibile | IVA | Totale |
|---|---:|---:|---:|---:|---:|
| Preventivo neutro senza codice | 54000 | 0 | — | — | 54000 |
| Preventivo A2 unico | 54000 | 9000 | — | — | 63000 |
| Carrello A1 unico | 54000 | 8000 | 50819 | 11181 | 62000 |
| Carrello A1 separato | 54000 | 10900 | 53196 | 11704 | 64900 |

Importi in centesimi. Per i soli preventivi il totale è la somma delle componenti restituite. Il valore di stampa unico A1 è 50 × 150 + 500, ripartito in 4800 e 3200. Separando le configurazioni si ottengono 30 × 190 + 500 e 20 × 210 + 500. La differenza di 2900 comprende 2400 di scaglioni e 500 di secondo impianto. I [test frontend](../../tests/cart-groups.test.mjs) verificano anche le medie arrotondate di 1240, 1207 e 1435 senza ricostruire il totale dalle medie.

### File, acquisto e revisione

Un secondo scenario usa lo stesso modello con stock 21 per SKU e il listino A1 originale modificato nella prima fascia. Sotto 5 pezzi vale il minimo garantito di 700 più 105 di impianto. A 3 pezzi i prezzi A4/A3 sono 805/886. A 10 pezzi sono 2300/2530.

- 6 L e 4 M in A3 con `logo.png` generato nel test, 2 × 2 pixel. Due invii identici producono un solo file e una sola configurazione, revisione 1. Imponibile 10926, IVA 2404, totale 13330. La rimozione del gruppo elimina il file dal carrello.
- Dopo il reinserimento, 2 L neutre, coupon STAMPA10 e altre 2 M ordinarie, il checkout e l'ordine valgono 16210, di cui 13286 imponibile e 2924 IVA. La stampa resta esclusa dallo sconto. Si verificano anche ricevuta, download admin e scarico dello stock.
- La bozza con indirizzo modificato mantiene gli importi anche dopo l'aumento della tariffa e la disattivazione della combinazione. La prima quota di stampa resta 1518. Aumentando la quantità di 2 la revisione viene respinta perché manca una tariffa disponibile. Un test separato distingue due allegati omonimi dopo la revisione.

## Misure ripetibili

[Campioni grezzi](samples.json) · [Risorse del browser](assets.json) · [Rilevatore](../../tests/feature/configurator_baseline_test.go)

| Richiesta IT | Mediana ms | p95 ms | Query | Byte del corpo |
|---|---:|---:|---:|---:|
| GET scheda prodotto | 6,796 | 7,662 | 24 | 4691 |
| POST preventivo | 2,966 | 3,502 | 11 | 299 |
| POST aggiunta configurazione | 4,573 | 5,191 | 23 | 0 |
| GET checkout | 6,186 | 7,271 | 25 | 23877–23878 |

Mac arm64, Go 1.27.4, Laravel Go 0.3.0, PostgreSQL 17 Alpine in Docker su memoria temporanea. Ambiente Laravel di test con transazione, sessione e cache in memoria e SSR disabilitato. Client HTTP in processo, 3 cicli di riscaldamento e 30 misurati in sequenza. Mediana dei due campioni centrali e p95 al 29° valore ordinato. Tempi esclusi rete del browser, rendering e controllo delle statistiche. Le misure includono il lavoro del client di test e del database, perciò non stimano la latenza in produzione.

Ogni ciclo parte a carrello vuoto, preventivo A1 unico, aggiunta con chiave nuova senza seguire il redirect, checkout ospite con ritiro e contrassegno gratuiti. La pulizia del gruppo avviene fuori misura. Il checkout misurato è la pagina di riepilogo, non l'invio dell'ordine. Conteggio differenziale tramite pg_stat_statements nello stesso database isolato per SELECT, INSERT, UPDATE, DELETE e WITH di primo livello. Esclusi salvataggi transazionali, comandi tecnici, query del rilevatore e istruzioni interne dei trigger. Nessuna variazione del conteggio nelle 30 ripetizioni.

## Schermate

| Vista | Italiano | Inglese | Asset locali unici | Byte senza compressione |
|---|---|---|---:|---:|
| Scheda | [IT](it-product.png) | [EN](en-product.png) | 18 | 458965 |
| Wizard iniziale | [IT](it-wizard.png) | [EN](en-wizard.png) | inclusi nella scheda | — |
| Carrello | [IT](it-cart.png) | [EN](en-cart.png) | 14 | 415470 |
| Checkout | [IT](it-checkout.png) | [EN](en-checkout.png) | 19 | 426047 |

[Playwright](../../tests/configurator-screenshots.mjs) carica in Chromium le risposte HTML reali del test con gli asset locali, in contesti separati a 1440 × 1000. Richieste esterne e font remoti esclusi. Le catture verificano il rendering iniziale, non una sessione interattiva end-to-end. I pesi sommano i file distinti richiesti in /build/assets/ per pagina. Build locale esistente, SHA-256 del manifest `830218680512f1acf634a4d58522a795b9f4f4af280f45ffcdaa776e5d5474fd`.

## Inventario per la fase 1

| Area da separare | Punti di ingresso e dipendenze | Da preservare nella base |
|---|---|---|
| Prodotto e preventivo | `handlers/shop/products/quote.go`, `products.go`, `handlers/shop/productcustomizations`, `Show.vue`, `ProductConfigurator.vue`, `productQuote.ts`, `ConfiguredCartButton.vue` | Vendita ordinaria e prezzi di una variante. Il minimo stampa nullo oggi lascia disponibile il wizard neutro. Verificare il modulo prima di generare gli esempi. |
| Admin | `routes/admin_catalog.go`, `handlers/admin/customizations`, `AdminLayout.vue`, `ProductForm.vue`, `PrintDirectory.vue`, pagine Customizations e ProductCustomizations, `handlers/admin/storesettings`, `Admin/Settings/Index.vue` | Permessi e impostazioni generali. Non sovrascrivere artwork_required salvando impostazioni a modulo spento. |
| Prezzi e dati | `support/customization/prices.go`, `support/fiscal/currency.go`, `support/checkout/settings.go`, migrazioni 000102–000106 e dati iniziali di `print_catalog.sql` | Otto tabelle di catalogo, prezzi modello, vincoli fiscali e valuta, identificativi, immagini, tabella e trigger degli allegati. |
| Carrello | `routes/shop.go`, `handlers/shop/cartitems`, `support/cart/{cart,merge,preview,printing}.go`, `cart.ts`, ConfigurationDetails, PendingGuestCart, Shop/Cart/Index | Raggruppamento, gestione dei gruppi preesistenti, unione ospite, rimozione, stock, sconti e IVA. Impedire la perdita silenziosa della stampa. |
| Ordini e storico | `support/checkout/{order,admin_drafts,admin_publish,notifications}.go`, `handlers/admin/orderdrafts/editor.go`, `handlers/admin/orders/artwork.go`, `routes/web.go`, CommercialSummary e Admin/Orders/Editor | Lettura degli snapshot, email, ricevute, storico, download autorizzato e revisione a tiratura invariata. Il nuovo prezzo richiede il motore. |
| Processi differiti | Ricerca in jobs, commands e listeners e verifica della composizione delle notifiche | Nessun job dedicato al calcolo stampa individuato. Mantenere leggibili i dati salvati anche alla consegna differita delle comunicazioni. |

## Ripetizione

Usare Docker, Go, Node 24, una build locale dello shop, Playwright risolvibile da Node e Chromium installato. È possibile indicare un'installazione esterna con NODE_PATH e il binario con CHROMIUM_PATH. Per questa acquisizione sono stati usati Playwright 1.66.0-alpha-2026-11-18 e Chromium headless shell revisione 1228. Se manca la build, eseguire npm run build in un ambiente di sviluppo isolato.

Dalla radice del progetto scegliere una nuova cartella per il confronto.

```sh
./tests/configurator-baseline.sh "$(mktemp -d)/configuratore"
```

[Lo script](../../tests/configurator-baseline.sh) avvia un PostgreSQL dedicato su una porta locale casuale, esegue due volte i test, abilita le statistiche nel database di prova e acquisisce misure e schermate. Alla fine arresta il container e rimuove gli HTML temporanei. Conservare il riferimento originale e confrontare nuovi risultati a parità di build, macchina e carico quando si misura lo stesso codice. Durante l'estrazione registrare le nuove versioni del negozio e del pacchetto.
