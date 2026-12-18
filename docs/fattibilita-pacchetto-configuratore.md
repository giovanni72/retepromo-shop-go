# Fattibilità del pacchetto Configuratore

> **Documento storico.** Analisi precedente all’estrazione del modulo.
> Per il pacchetto corrente consulta la [guida al configuratore](configuratore.md).

RetePromo Shop Go · 13 dicembre 2026 · analisi del commit `33cf4e0`

**Esito favorevole.** Il negozio può vendere prodotti semplici e varianti anche senza installare il configuratore. Raccomando un solo pacchetto opzionale con moduli interni per preventivi, stampa, gestione dei listini e grafica. Installazione, versione, attivazione e ripristino devono valere per l'intero pacchetto. Serve prima un aggiornamento della piattaforma per ospitarlo.

## Cosa riceve il negozio

| Funzione | Base sempre disponibile | Con il pacchetto |
|---|---|---|
| Acquisto | Selezione ordinaria di una variante, quantità, prezzo e aggiunta al carrello | Anche selezione simultanea di colori e taglie, preventivo neutro o stampato e inserimento di gruppo |
| Prezzi | Prezzi SKU, sconti ordinari per quantità e gruppo cliente, IVA, coupon | Anche esempi «a partire da», confronto delle forniture e costo della tiratura |
| Catalogo | Prodotti, varianti, immagini, giacenze, minimi e confezioni | Anche tecniche, posizioni illustrate, codici, scaglioni, combinazioni, prezzi, associazioni ed esclusioni per prodotto |
| Grafica | Accesso autorizzato agli allegati degli ordini già acquisiti | Anche regole di obbligatorietà, caricamento e verifica per posizione |
| Ordini | Carrello ordinario, checkout, storico, notifiche e gestione degli ordini esistenti | Anche nuove configurazioni e ricalcolo delle lavorazioni modificate |

Esempio operativo. Senza pacchetto si può comprare una maglia rossa M e aggiungere separatamente una blu L. Con il pacchetto si possono preventivare insieme 30 rosse e 20 blu, anche neutre. Se si sceglie la stampa sul fronte, il costo si determina su 50 pezzi e l'impianto si conta una volta per quella lavorazione. La presenza di altre maglie nel carrello può incidere sullo sconto merce, senza aumentare la tiratura.

## Evidenze e punti di separazione

- **Scheda prodotto.** Al momento dell’analisi, [Show.vue](../resources/js/pages/Shop/Products/Show.vue) aveva già un modulo di acquisto ordinario su `/cart/items`. Il pulsante «Calcola preventivo», gli esempi e `ProductConfigurator.vue` dipendevano dalla proprietà `configurator`. Il componente è poi confluito nel [pacchetto del configuratore](../modules/product-configurator/ui/ProductConfigurator.vue). Nella build analizzata [quoteExamples](../handlers/shop/products/quote.go) poteva valorizzare la proprietà anche senza codice di stampa. La verifica del pacchetto doveva precedere la lettura dei listini per escludere il preventivo neutro.
- **Accesso diretto.** Proteggere insieme le tre [rotte pubbliche](../routes/shop.go) per preventivo, personalizzazioni e `/cart/configurations`, le [rotte amministrative](../routes/admin_catalog.go), i collegamenti e le impostazioni grafiche. Conservare i permessi esistenti. A pacchetto assente il server deve rifiutare anche una richiesta senza stampe da una scheda rimasta aperta.
- **Due quantità diverse.** [Il preventivo](../handlers/shop/productcustomizations/quote.go) considera anche la merce già in carrello per lo sconto di gruppo. [Il listino stampa](../modules/product-configurator/rules/prices.go) usa solo la tiratura, verifica gli scaglioni completi e applica minimo garantito, impianto e maggiorazione A3. I codici sono associati al prodotto e condivisi dalle varianti.
- **Integrità economica.** [L'inserimento](../handlers/shop/cartitems/configurations.go) riconosce i tentativi ripetuti e ricontrolla in transazione valuta e totale prima dei coupon. [Il carrello](../support/cart/printing.go) ripartisce imponibile e IVA tra SKU. [La revisione ordini](../support/checkout/admin_publish.go) può riusare i costi storici a tiratura invariata. Conservare questi vincoli anche dopo l'estrazione.
- **Dati.** Le migrazioni 000102–000106 comprendono [otto tabelle di catalogo](../database/migrations/print_catalog.sql), chiavi di raggruppamento nel carrello, immagini, impostazioni e [allegati](../database/migrations/2026_12_10_000106_print_artwork.go) con pulizia automatica. Anche [i vincoli fiscali](../support/fiscal/currency.go) consultano i listini. Eliminare le tabelle alla disinstallazione comprometterebbe il negozio.

## Come distribuirlo

Il [formato attuale](../internal/shopmodules/bundle.go) accetta un eseguibile per sistema e architettura. Riconosce pagamenti e sorgente Koala. La [registrazione dei servizi](../services/services.go), le [sonde del supervisore](../cmd/shop-release/supervisor_services.go), l'inventario e il pannello richiedono un nuovo tipo di modulo. Il [flusso esistente](../README.md#caricamento-di-pacchetti-firmati-dal-pannello) offre firma, approvazione, registro, gestione dei servizi e ripristino. Il server va predisposto con unità e associazione in `managed_modules`.

| Strategia | Risultato | Stima cumulativa |
|---|---|---|
| Attivazione condizionale del codice esistente | Utile per verificare la separazione. Tutto resta distribuito con lo shop | 3–5 giorni |
| Eseguibile installabile con interfaccia e schema predisposti nello shop | Logica premium esterna. Interfaccia e migrazioni si aggiornano ancora con lo shop | 12–20 giorni |
| Pacchetto completo con interfaccia cliente e admin distribuita separatamente | Anche wizard, amministrazione e risorse premium arrivano con il pacchetto | **25–40 giorni** |

Stime in giornate di una persona esperta del progetto, comprensive di collaudo, senza licenze commerciali o piattaforma generica per moduli di terzi. Sono ordini di grandezza da rivedere dopo il prototipo. Il terzo scenario è l'obiettivo consigliato. Presuppone che la base conservi lo schema compatibile e la lettura dello storico. Migrazioni autonome di terzi o più pacchetti installabili separatamente richiedono una stima distinta.

### Architettura proposta

1. **Un eseguibile firmato** con moduli interni coordinati. Esporre sul socket privato un contratto versionato per esempi, preventivi neutri e stampati, validazione, amministrazione e requisiti dei file. Raggruppare scaglioni e configurazioni nella stessa richiesta per evitare una chiamata per variante.
2. **Interfaccia separata.** Prevedere punti di montaggio nella scheda e nel pannello. Per il pacchetto completo valutare risorse Vue compilate e incorporate nel binario, servite dallo shop con URL versionati. Il formato potrebbe così restare a eseguibile singolo. Occorre provare compatibilità Vue/Inertia, stili, traduzioni e rimozione delle risorse dopo un ripristino. Accettare solo codice di editori fidati.
3. **Dati sotto il controllo dello shop.** Il pacchetto definisce regole e operazioni sui listini. La base fornisce accessi circoscritti ai dati, conserva file e riferimenti e applica le scritture transazionali. Nessuna copia dei listini durante l'installazione. Preservare gli identificativi e distinguere prezzi predefiniti e modificati.
4. **Calcolo verificabile.** Passare dati e revisioni al motore prima di acquisire blocchi di scrittura. Ricontrollare in transazione disponibilità, quantità, versione del listino, valuta e totale. Se i dati cambiano, richiedere un nuovo preventivo. Evitare attese sul socket con il carrello bloccato. Lo shop resta responsabile di IVA, sconti, arrotondamenti e addebito.

## Disattivazione e continuità

- **Assente o disabilitato.** Nessun wizard, esempio, gestione listini o nuova configurazione. Il carrello ordinario continua a funzionare. Conservare listini, allegati e ordini per la reinstallazione.
- **Guasto temporaneo.** Consiglio la modalità accessoria per consentire acquisti ordinari. Oggi il sistema considera necessari i nuovi moduli per impostazione predefinita. Il proprietario può cambiare questa scelta. Mostrare un avviso se il preventivo diventa indisponibile durante l'uso.
- **Carrelli aperti.** Prima della disattivazione mostrare quante configurazioni sono coinvolte. Conservare i gruppi, anche neutri. Bloccare la conferma di un carrello con gruppi non verificabili e consentirne la rimozione esplicita per acquistare il resto. Mai perdere una stampa o addebitarla a zero. Ricontrollare i prezzi alla riattivazione.
- **Ordini acquisiti.** Storico, email e download autorizzati devono funzionare a modulo spento. Per modifiche che richiedono un nuovo prezzo chiedere la riattivazione. Evitare modifiche retroattive agli importi.

## Piano e criteri di accettazione

1. Registrare risultati di riferimento sullo shop attuale. Separare il percorso ordinario e provare l'assenza del pacchetto anche con listini già popolati.
2. Estrarre il motore e confrontare al centesimo esempi, preventivo, carrello, checkout e revisione. Coprire soglie, A3/A4, minimo garantito, due tirature dello stesso SKU, coupon, cambio paese, file obbligatori, richieste duplicate e unione dei carrelli.
3. Provare subito il caricamento esterno di una schermata cliente e una admin. Misurare tempi della scheda e del checkout a parità di catalogo e carrello, inclusi ritardi e interruzioni del modulo.
4. Verificare su ambiente isolato installazione firmata dal pannello, attivazione, aggiornamento incompatibile, ripristino, rimozione e reinstallazione. Simulare un guasto con un ordine e un carrello aperti. Per gli impianti esistenti predisporre il pacchetto prima del passaggio e mantenere la release precedente disponibile per il ripristino.

**Verifiche svolte.** Analisi dei sorgenti e dei [test funzionali esistenti](../tests/feature/product_customizations_test.go). Eseguito con successo `go test ./internal/shopmodules ./cmd/shop-module -count=1`. I test riguardano il gestore attuale. Nessun prototipo, test di acquisto dal vivo o installazione del nuovo pacchetto in questa fase.
