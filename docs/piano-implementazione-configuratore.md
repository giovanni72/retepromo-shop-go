# Configuratore indipendente · Piano di implementazione

> **Documento storico.** Piano concluso il 13 dicembre 2026.
> Per funzionalità e procedure correnti consulta la
> [guida al configuratore](configuratore.md).

13 dicembre 2026 · Base di analisi `33cf4e0` · [Report di fattibilità](fattibilita-pacchetto-configuratore.md)

**Piano chiuso il 13 dicembre 2026** · Fasi 0–8 completate · Commit applicativo `e395774` · Preview `0.4.0-dev.69` · Modulo `product-configurator` versione `4.0.0`.

Alla chiusura, la preview sulla porta 8000 esegue lo shop senza il configuratore attivo. Per ogni impianto restano separate l’installazione del pacchetto, la verifica sul proxy di destinazione e l’eventuale migrazione dei dati reali. Le evoluzioni successive del modulo saranno gestite autonomamente.

**Decisione** — Soluzione 3. Un pacchetto firmato installabile dal pannello contiene l'intero configuratore, compresi preventivo neutro, selezione multipla, stampa, grafica e amministrazione. I pacchetti base rimangono sempre presenti. La [fase 0](configuratore-fase-0/README.md) è completata. Le fasi 1, [2](configuratore-fase-2.md), [3](configuratore-fase-3.md), [4](configuratore-fase-4.md) e [5](configuratore-fase-5.md) sono completate in locale. La [fase 6](configuratore-fase-6.md) è verificata in locale su macOS e Linux ARM64. La [fase 7](configuratore-fase-7/README.md) è stata collaudata su copie isolate. La [fase 8](configuratore-fase-8/README.md) è stata verificata in locale con il modulo 4.0.0.

**Prova decisiva di indipendenza** — Compilare lo shop senza sorgenti premium, registrare le impronte del binario e degli asset base, installare il pacchetto A, aggiornarlo a B con una modifica visibile e una regola di prezzo diversa, tornare ad A e rimuoverlo. Le impronte dello shop devono rimanere identiche. Il supervisore può riavviare i servizi. Gli ordini acquisiti con entrambe le versioni devono restare consultabili.

## Perimetro e decisioni

| Responsabile | Compiti |
|---|---|
| Shop base | Vendita ordinaria di prodotti e singole varianti, stock, confezioni, prezzi merce, gruppi cliente, fiscalità, coupon, sessioni, permessi, transazioni, checkout e ordini |
| Pacchetto · fornitura | Esempi di prezzo, wizard, scelta neutra o personalizzata, matrice colori/taglie, preventivo, riepilogo e creazione della configurazione |
| Pacchetto · stampa | Tecniche, posizioni illustrate, codici, scaglioni, combinazioni, prezzi, minimi garantiti, impianti, A3/A4, associazioni ed esclusioni |
| Pacchetto · grafica e amministrazione | Pagine cliente e admin, impostazioni specifiche, requisiti e controlli degli allegati, validazione dei listini |
| Integrazione nello shop | Caricamento delle estensioni, chiamate al modulo, accesso circoscritto ai dati, conservazione dei file, gruppi di righe, lettura dello storico e ripartizione degli importi |

Un solo identificatore, `product-configurator`, una versione e un ciclo di installazione per tutti i componenti. Nessun configuratore residuo nella base, nemmeno per la fornitura neutra. Restano acquistabili separatamente più varianti dello stesso articolo.

Per la prima versione mantenere nello shop lo schema esistente, le migrazioni 000102–000106 e i lettori dello storico. Il pacchetto potrà evolvere autonomamente entro le versioni delle interfacce e dello schema supportate. Una modifica incompatibile richiederà prima una nuova base compatibile. Sono fuori perimetro licenze commerciali, marketplace e migrazioni arbitrarie fornite da terzi.

## Sequenza e stima iniziale

| Fase | Risultato verificabile | Dipende da | Giorni persona |
|---|---|---|---:|
| 0 | Confronto ripetibile con il sistema attuale | — | 2–3 |
| 1 | Shop autonomo e confini delle funzioni | 0 | 3–4 |
| 2 | Pacchetto pilota installabile con due interfacce | 1 | 4–6 |
| 3 | Motore esterno e gestione dei dati | 2 | 4–6 |
| 4 | Interfacce cliente e admin complete nel pacchetto | 2, 3 | 4–7 |
| 5 | Carrello, checkout e ordini verificati | 3, 4 | 4–7 |
| 6 | Distribuzione, aggiornamento e recupero | 5 | 2–4 |
| 7 | Prova di migrazione e collaudo finale | 6 | 2–3 |
| 8 | Ottimizzazione del carrello e delle risorse frontend | 7 | — |
| | **Totale indicativo fasi 0–7** | | **25–40** |

La stima iniziale copriva le fasi 0–7. La fase 8 è stata aggiunta dopo il collaudo delle prestazioni della fase 7.

## Fase 0 · Fissare il comportamento di riferimento

- [x] Preparare dati riproducibili in un database isolato con prodotto semplice, varianti senza stampa, prodotto stampabile, due listini e file di prova. Registrare risultati e schermate in italiano e inglese.
- [x] Estendere [i test delle personalizzazioni](../tests/feature/product_customizations_test.go) e [dei raggruppamenti](../tests/cart-groups.test.mjs). Salvare quantità, importi in centesimi, imponibile, IVA, scelte, file e risultati delle revisioni.
- [x] Misurare scheda, preventivo, aggiunta e checkout con gli stessi dati e condizioni. Registrare mediana, 95° percentile, query e dimensioni delle risorse caricate.
- [x] Inventariare dipendenze in Go, Vue, migrazioni, dati iniziali, impostazioni, email, ordini e processi in background. Individuare le funzioni che devono leggere dati storici a modulo spento.

**Criterio di uscita** — I test distinguono una tiratura da 50 pezzi su due SKU da due tirature separate. Ripetendo il test si ottengono gli stessi importi e lo stesso numero di impianti.

## Fase 1 · Rendere autonomo il negozio base

- [x] Separare le operazioni premium dietro un contratto interno con implementazione attuale temporanea per il confronto e modalità assente. Evitare due motori attivi sulla stessa scrittura.
- [x] In [quoteExamples](../handlers/shop/products/quote.go) verificare la disponibilità prima di leggere i listini. Senza pacchetto restituire `configurator: null`. In [Show.vue](../resources/js/pages/Shop/Products/Show.vue) mantenere selezione, anteprima prezzo ordinaria e acquisto tramite `/cart/items`.
- [x] Proteggere lato server `POST /products/{slug}/quote`, `GET /products/{slug}/customizations`, `POST /cart/configurations`, gestione catalogo, impostazioni e upload. Separare le impostazioni grafiche dal salvataggio generale per evitare azzeramenti involontari.
- [x] Definire stati assente, disabilitato, pronto, incompatibile e temporaneamente irraggiungibile. Verificare anche richieste dirette e pagine aperte prima della disattivazione.

**Criterio di uscita** — Con listini già popolati e pacchetto assente si completa un ordine ordinario. Nessun preventivo neutro o stampato è accessibile. Le richieste premium respinte non modificano carrello, allegati o listini.

### Esito della fase 1 · 13 dicembre 2026

**Stato storico di fase 1** — Il [contratto interno](../support/customization/engine.go) seleziona un solo motore per istanza. La modalità base è predefinita. Il motore integrato si abilita esplicitamente con `SHOP_CONFIGURATOR=embedded`. I [dettagli di avvio](../README.md#configuratore-installabile) valgono per entrambe le superfici. In questa fase i componenti premium sono ancora compilati insieme allo shop. Gli stati simulati della fase 1 riguardano il motore. Il pilota usa sonde reali sul socket.

- [Prove HTTP](../tests/feature/configurator_availability_test.go) su catalogo popolato. I quattro stati senza motore impediscono accesso a preventivi, inserimento neutro, upload, catalogo di stampa e preferenze. La vendita ordinaria di quattro varianti L blu da 10 € si conclude con ordine da 40 € a configuratore assente.
- Una pagina aperta prima della disattivazione non può confermare il vecchio preventivo. Il gruppo resta visibile e rimovibile per intero. I [test con grafica](../tests/feature/product_customizations_test.go) verificano conservazione del file e ripristino del totale dopo la riattivazione, download dallo storico e revisione con quantità invariata. Il ricalcolo della tiratura richiede il motore.
- [Verifica in Chromium](../tests/configurator-availability.mjs) delle pagine prodotto e impostazioni nelle modalità pronta e assente. Controllati il pulsante di acquisto con variante selezionata, il wizard, il menu admin e la separazione tra modulo grafica e salvataggio generale. Rendering offline delle risposte dei test, con build Vite isolata.

Per ripetere la verifica del browser usare un database di test, Node con Playwright e Chromium come nella fase 0. Conservare gli HTML di prova in una cartella temporanea privata perché includono token di sessioni di test.

```sh
work=$(mktemp -d)
npm run build:configurator
npm run build -- --outDir "$work/build"
CONFIGURATOR_UI_DIR="$work" go test ./tests/feature -run '^TestConfiguratorUnavailableProtectsShopAndAdmin$' -count=1
node tests/configurator-availability.mjs "$work" "$work/build"
```

## Fase 2 · Dimostrare l'installazione indipendente prima di trasferire tutto

- [x] Estendere [formato e identificatori](../internal/shopmodules/bundle.go), CLI, registro, [servizi](../services/services.go), inventario, pagina Moduli e [sonde del supervisore](../cmd/shop-release/supervisor_services.go). Conservare la compatibilità dei pacchetti Stripe e Koala esistenti.
- [x] Creare un eseguibile pilota con socket Unix autenticato, controllo di disponibilità e descrizione delle versioni supportate per API, interfaccia e schema. Verificare la compatibilità prima di abilitare traffico. Rifiutare versioni incompatibili con messaggio leggibile e ripristino dello stato precedente.
- [x] Produrre JS e CSS con una compilazione dedicata e incorporarli nell'eseguibile firmato. Servire solo le risorse dichiarate dal modulo attivo, con URL legati all'impronta del pacchetto. Nessun caricamento da indirizzi arbitrari.
- [x] Provare due punti di montaggio generici, uno in scheda prodotto e uno in amministrazione. Usare un contratto esplicito per dati, lingua, tema, azioni, errori e smontaggio. Il codice amministrativo opera con i privilegi della pagina e richiede un editore fidato.
- [x] Con [Inertia](../resources/js/app.ts) e [Vite](../vite.config.ts) verificare navigazione, ritorno indietro, aggiornamenti parziali, CSS isolato, compilazione SSR e avvio senza JavaScript. Proposta iniziale con contenitore stabile renderizzato dal server e interfaccia premium montata nel browser. Verificare che resti possibile acquistare normalmente.

**Criterio di uscita** — Dal pannello installare due versioni firmate del pilota e cambiare entrambe le schermate senza ricompilare lo shop. Testare cache, guasto del socket e ripristino. Se la prova fallisce, risolvere qui la distribuzione prima di trasferire le pagine reali.

**Esito locale** — [Prova ripetibile e limiti](configuratore-fase-2.md). Installazione e aggiornamento via HTTP dal pannello, verifica in Chromium delle due schermate con le risposte del test, guasto del socket, rifiuto della UI incompatibile, ripristino e rimozione. Il collaudo con systemd e proxy resta da eseguire sull’ambiente di destinazione. La stima delle fasi successive resta invariata finché non si misurano il motore esterno e il riavvio reale dei servizi.

## Fase 3 · Estrarre motore e amministrazione dei dati

- [x] Trasferire nel modulo le regole di [prezzo stampa](../modules/product-configurator/rules/prices.go), gli esempi, la costruzione del preventivo neutro e stampato, le validazioni delle selezioni e quelle dei listini. Il modulo decide le lavorazioni applicabili. Lo shop fornisce i prezzi ordinari e calcola imposte e totali finali.
- [x] Definire richieste aggregate con SKU, quantità, condizioni commerciali, dati di catalogo e revisioni. Separare quantità merce, comprensiva del carrello, e quantità della singola tiratura. Restituire costi in centesimi, dettagli, vincoli e versione delle regole.
- [x] Lasciare allo shop letture e scritture circoscritte sul database. Trasferire le regole SQL specifiche in dati di ingresso e decisioni del modulo, senza duplicare i listini. Verificare modifiche concorrenti a prezzi, esclusioni, scaglioni e impostazioni.
- [x] Confrontare motore attuale e nuovo in sola lettura sugli stessi dati. Misurare il numero di chiamate per evitare una richiesta per SKU, posizione o esempio.

**Criterio di uscita** — Nessuna differenza economica o nelle opzioni disponibili sui casi di riferimento. Una modifica amministrativa rende obsoleto il preventivo precedente quando cambia il risultato.

**Esito locale** — [Contratto, attivazione e collaudo](configuratore-fase-3.md). Il confronto con le regole SQL precedenti copre 18 quantità e 8 stati del catalogo. Il test di aggiornamento passa dal pilota al pacchetto 2.0.0. Restano temporaneamente nella base le schermate e il collegamento al motore locale per la modalità `embedded`.

## Fase 4 · Trasferire tutte le schermate

- [x] Spostare wizard, esempi, pulsante di inserimento, matrici, riepilogo, immagini, file, traduzioni e tipi specifici nella build del pacchetto. Conservare comportamento mobile, tastiera, scroll e ripartenza del percorso.
- [x] Spostare anagrafiche, matrice prezzi, assegnazioni prodotto, esclusioni, immagini e impostazioni grafiche. Registrare menu e collegamenti solo quando consentiti dal modulo e dai permessi dello shop.
- [x] Gestire cambi di versione a pagina aperta con richiesta di aggiornamento prima di scrivere. Evitare che una pagina precedente invii una configurazione a una versione incompatibile.
- [x] Ispezionare bundle cliente, admin, CSS e SSR della base per escludere import residui, inclusioni automatiche delle pagine e dipendenze dai sorgenti premium.

**Criterio di uscita** — In un ambiente pulito compilare lo shop senza il codice del pacchetto. Installandolo, completare da pannello la creazione di un listino e da cliente entrambi i percorsi di preventivo.

**Esito locale** — [Pacchetto 3.0.0 e collaudo](configuratore-fase-4.md). Asset cliente e SSR identici con e senza i sorgenti del modulo. In Chromium verificati listino, assegnazione, impostazione grafica, preventivi e inserimento nel carrello.

## Fase 5 · Preservare il ciclo commerciale

- [x] Adattare [inserimento](../handlers/shop/cartitems/configurations.go), [calcolo del carrello](../support/cart/printing.go), unione ospite/cliente e checkout. Calcolare prima dei blocchi di scrittura, poi ricontrollare in transazione revisioni, stock, quantità, prezzi, valuta e totale. In caso di conflitto chiedere il ricalcolo. Non fidarsi degli importi del browser.
- [x] Conservare identificativo della configurazione e idempotenza anche dopo errori o tentativi ripetuti. Verificare che file e righe siano salvati insieme. Applicare una sola volta costi di impianto e regole sugli sconti.
- [x] Conservare descrizioni, importi e riferimenti ai file negli ordini. Verificare [revisioni](../support/checkout/admin_publish.go), storico, notifiche e download autorizzati senza modulo, anche per ordini precedenti all'estrazione.
- [x] Prima di disabilitare mostrare i carrelli interessati. Conservare i gruppi non verificabili, impedirne la conferma e consentirne la rimozione esplicita. Al ripristino ricalcolare prima dell'acquisto. Mai convertire una fornitura stampata in neutra automaticamente.

**Criterio di uscita** — Interrompere il modulo tra preventivo e aggiunta, durante il checkout e prima di una revisione. Nessun ordine sottoprezzato, file orfano o duplicato. Lo storico resta disponibile. Un carrello ordinario resta utilizzabile se il modulo è configurato come accessorio.

**Esito locale** — [Ciclo commerciale e collaudo](configuratore-fase-5.md). Verificati arresto del servizio, ricalcolo, idempotenza, allegati e revisione. Il pannello aggiorna i conteggi prima della disattivazione.

## Fase 6 · Preparare distribuzione e ripristino

- [x] Automatizzare build separata, firma, verifica e confezionamento per le piattaforme effettive di sviluppo e destinazione. Documentare unità del servizio, `managed_modules`, firmatari, approvazione proprietario e politica di disponibilità. Proporre la modalità accessoria senza cambiare il valore predefinito degli altri moduli.
- [x] Provare installazione dal pannello, aggiornamento, arresto, errore di avvio, ripristino, rimozione e reinstallazione con dati preservati. Verificare le sonde del supervisore, la riapertura del traffico, il comportamento dopo riavvio e la convivenza con Stripe e Koala.
- [x] Rimuovere il motore temporaneo dalla base. Eseguire la prova di indipendenza descritta in apertura, incluse le impronte dei file.

**Criterio di uscita** — Una seconda versione aggiorna codice e interfaccia tramite il solo pacchetto. Un aggiornamento fallito ripristina insieme motore e risorse precedenti.

**Esito locale** — [Pacchetti, configurazione e verbale](configuratore-fase-6.md). Prove su database isolati, systemd utente con HTTP locale e test separato del gate HTTPS. La prova sul proxy di destinazione va ripetuta per ogni impianto.

## Fase 7 · Migrare gli impianti esistenti e collaudare

1. Preparare una copia isolata con dati rappresentativi, backup verificato di database, file, registro, configurazione e binari. Registrare conteggi e importi prima della migrazione.
2. Predisporre strumenti, supervisore e versione di transizione compatibili con il nuovo identificatore. Mantenere in servizio il vecchio binario con configuratore integrato fino alla commutazione. Preparare il pacchetto firmato e verificare la corrispondenza dei dati.
3. Con traffico sospeso passare a un solo motore attivo. Provare ordine neutro, ordine stampato, modifica amministrativa, ordine storico e download. Riaprire solo a controlli superati.
4. Ripetere la procedura inversa. [Il registro attuale](../internal/shopmodules/registry.go) rifiuta identificatori sconosciuti anche se disabilitati. Prima di tornare a un binario precedente privo del nuovo identificatore, rimuovere la relativa voce con strumenti compatibili e verificare le altre installazioni. Conservare i dati commerciali e gli ordini successivi al passaggio.
5. Confrontare prestazioni e risultati con la fase 0. Consegnare verbale dei test, matrice di compatibilità, procedura di aggiornamento e recupero. Pubblicazione Git e attivazione in produzione restano operazioni separate.

**Criterio di uscita** — Migrazione e ritorno alla versione precedente ripetibili senza perdita di dati. Nessuna differenza di centesimi, nessuna dipendenza premium nella build base e nessuna regressione funzionale negli acquisti ordinari.

**Esito locale** — [Verbale, matrice e procedura di recupero](configuratore-fase-7/README.md). Verificati andata e ritorno con quattro ordini, due allegati, nessuna differenza di centesimi e Koala conservato. Rilevati aumenti dei tempi e del peso della scheda. Nessuna pubblicazione o attivazione inclusa nel collaudo.

## Fase 8 · Ottimizzare carrello e risorse frontend

- [x] Raggruppare le letture delle varianti e riutilizzare i dati verificati nella transazione di aggiunta.
- [x] Separare le risorse della vetrina e del pannello, caricare le immagini di stampa su richiesta e controllarne le impronte.
- [x] Ripetere il confronto della fase 7, verificare gli importi e collaudare il passaggio da UI 2 a UI 3.

**Esito locale** — [Misure e compatibilità](configuratore-fase-8/README.md). Aggiunta al carrello da 30 a 21 query, mediana ridotta del 42,3%. Risorse iniziali del configuratore ridotte del 76,8%.

## Verifiche minime per la consegna

| Ambito | Casi obbligatori |
|---|---|
| Stati | Mai installato, disabilitato, attivo, guasto, incompatibile, rimosso, reinstallato |
| Prezzi | Soglia meno uno, soglia esatta e soglia più uno, minimo garantito, impianto, A3/A4, esclusioni, listino incompleto, IVA inclusa/esclusa |
| Acquisto | Neutro e stampato, più SKU, stesso SKU in gruppi diversi, sconto gruppo, coupon, cambio paese, stock esaurito, doppio invio |
| Grafica e ordini | File obbligatorio e facoltativo, nomi uguali, cancellazione gruppo, revisioni a quantità invariata e modificata, download con permessi |
| Interfaccia | Desktop e mobile, italiano e inglese, SSR, cache tra versioni, scheda già aperta, navigazione Inertia |
| Esercizio | Pacchetto firmato, compatibilità, avvio e riavvio, sonde, ripristino, conservazione dati, confronto tempi e risorse |

Comandi di riferimento da eseguire durante l'implementazione in ambiente di test predisposto, integrandoli con i nuovi test e la build separata del pacchetto.

```sh
go test ./internal/shopmodules ./cmd/shop-module ./cmd/shop-release
go test ./tests/feature -run 'Print|Artwork|Configur|Module'
go test ./...
go vet ./...
node --test tests/cart-groups.test.mjs
npm run types:check
npm run check
npm run build:ssr
```
