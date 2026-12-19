# Macrofase C · Capacità e continuità del servizio

[Indice](README.md) · [Metodo, piani SQL e benchmark](benchmark-metodo.md) · [Misure HTTP](benchmark-http.csv) · [Campioni CPU, RAM e connessioni](benchmark-risorse.csv)

19 dicembre 2026 · main `674694298c16b8e48ac9451454eeb3748eddc3a6` · Laboratorio temporaneo su Ubuntu OrbStack.

## C1–C3 · Cosa dimostrano i carichi

La matrice su Ubuntu ha completato **211.250 richieste Inertia senza errori**. Il limite più evidente è il costo della lista generale al crescere del catalogo. Con lo stesso carico di 12 client il throughput del centrale scende da 1.322 a 145 richieste/s tra 1.000 e 100.000 prodotti. A 100.000 il P95 della lista è 230 ms e PostgreSQL occupa circa 5,7 core. Conviene intervenire prima sulla selezione dei prodotti pubblici e misurare di nuovo a parità di dati.

In una rete di 50 negozi con 1.000 prodotti ciascuno, 12 client complessivi generano 1.848 richieste/s distribuite o 1.184 con l'80% sullo stesso dominio. A 25 negozi la prova uniforme arriva a 2.634 richieste/s. Questo massimo di una singola prova non definisce un numero ottimale di negozi. Con un renderer Node dedicato alle pagine HTML dei 50 negozi si misurano 381 pagine/s, P95 73 ms. Sono tre carichi distinti.

## C4 · Dimensionamento e costi

La VM di recupero ha ripetuto i carichi dopo il ripristino. Il gruppo di controllo Linux riportava cpu.max pari a 400000 su 100000 e memory.max di 8.589.934.592 byte. Stessi dati e binari, con le scritture precedenti già presenti. Confronto orientativo perché cambiano anche cache e momento della prova. Nel CSV il secondo nodo si chiama 4cpu.

| Scenario | Client lettura | Richieste valide | Richieste/s | P95 ms | P99 ms |
|---|---:|---:|---:|---:|---:|
| 50 negozi uniformi | 12 | 17.187 | 1.432 | 47,6 | 57,2 |
| 50 negozi, 80% su uno | 12 | 14.353 | 1.195 | 17,7 | 21,4 |
| Centrale con 100.000 prodotti | 12 | 1.607 | 106 | 273,8 | 355,9 |
| 50 negozi uniformi | 4 | 14.883 | 1.240 | 5,5 | 7,8 |
| 50 negozi e due client che scrivono | 10 | 15.294 | 1.274 | 43,6 | 54,3 |

Zero errori sulle 63.324 letture di questo nodo. La prova separata con 12 client e 1.000 carrelli ha raggiunto 898 sequenze/s, P95 36,1 ms e P99 45,0 ms. Nella riga mixed due client aggiuntivi hanno eseguito 6.000 sequenze di carrello in 28,18 s, tutte valide. Le dieci letture concorrenti sono durate 12 s. P95 16,3 ms e P99 59,4 ms delle sequenze includono anche il tratto finale senza letture concorrenti. Evitare di sommare le due velocità.

**Il vincolo CPU è visibile.** Nei primi quattro scenari e nella prova separata dei carrelli il contatore di limitazione CPU è cresciuto di 280 periodi su 551. Passare da 4 a 12 client uniformi aggiunge circa il 15% di throughput e porta il P95 da 5,5 a 47,6 ms. Concentrando il traffico diminuiscono lavoro simultaneo e throughput. La lista del centrale a 100.000 articoli raggiunge P95 334,2 ms e P99 387,6 ms. La PSS combinata arriva a circa 3 GiB nella prova mista. Il picco dell'intero gruppo, inclusa la cache del ripristino, era 7,76 GiB prima della prova mista. Nessun evento OOM. Swap a zero prima e dopo la prima serie.

**Proposta per il pilota.** Provare inizialmente 10–25 negozi leggeri su 4 vCPU e 8 GiB, con limiti per dominio e monitoraggio di P95, P99, code, memoria e pool. È una scelta prudenziale da verificare sulla VPS reale. Cinquanta negozi sono stati raggiunti nelle finestre brevi. Prima di assegnarli stabilmente allo stesso nodo, ripetere per almeno un'ora con traffico a frequenza imposta, SSR, configuratore, worker, import e ordini simultanei. Per il centrale da 100.000 prodotti confrontare una macchina da 8 vCPU e 16 GiB dopo aver rivisto la lista. Questo secondo taglio è una proposta ancora da misurare.

**Costo mensile per negozio.** Mancano preventivo, tipo di CPU e traffico fatturabile. Esempi aritmetici in euro con soli canoni ipotetici, indipendenti dai tagli hardware.

| Canone nodo | 10 negozi | 25 negozi | 50 negozi |
|---:|---:|---:|---:|
| 40 € | 4,00 € | 1,60 € | 0,80 € |
| 80 € | 8,00 € | 3,20 € | 1,60 € |
| 120 € | 12,00 € | 4,80 € | 2,40 € |

Per il costo medio aggiungere al canone storage persistente, backup esterno, traffico, monitoraggio e quota del centrale, dividere per i negozi paganti e aggiungere i costi specifici di ciascuno. Considerare imposte e gestione separatamente. Finché rimane capacità libera il costo marginale del canone può essere nullo. Al superamento della soglia conta l'intero incremento del nodo o del piano.

## C5 · Pagamenti

Sulla VM Ubuntu sono passati 12 test Go di primo livello. Nove coprono [il gateway Stripe](../../support/paymentgateways/stripe), due [la separazione dei negozi](../../internal/shops/stripe_test.go) e uno [il checkout online in EUR e GBP](../../tests/feature/shop_online_payments_test.go). La prova include verifica del webhook su payload di test, scadenza, importo acquisito, idempotenza del rimborso, riconciliazione e rilascio delle scorte. Il checkout usa onlineGateway simulato. Il processo di test ha segnalato l'assenza del manifest Vite nella cartella dei test isolati. Gli asset erano disponibili al server delle prove HTTP.

**Sandbox esterna superata a livello gateway.** Profilo temporaneo indipendente sul Mac, scadenza indicata dalla CLI 26 dicembre 2026. Driver esterno compilato con il gateway del commit in esame. Credenziali limitate alla modalità test, dati di fantasia e [carta di prova Stripe](https://docs.stripe.com/testing). Nessun addebito reale.

- Prima sessione ospitata da 12,50 EUR aperta e portata allo stato expired.
- Seconda sessione da 12,50 EUR completata con Chromium sulla pagina ospitata di Stripe. Ritorno al laboratorio riuscito. Inspect ha confermato paid, riferimento atteso, valuta EUR e 1.250 centesimi.
- CreateRefund ripetuta con la stessa chiave ha restituito lo stesso identificativo. InspectRefund ha confermato succeeded per 1.250 centesimi e ListRefunds un solo rimborso senza ulteriori pagine.
- Il listener della CLI ha inoltrato al ricevitore del laboratorio cinque eventi. Gateway.Event ha verificato la firma di checkout.session.expired, checkout.session.completed, refund.created, charge.refunded e refund.updated.

La prova esterna usa il gateway direttamente. Nessun modulo è stato abilitato sulla preview. Rimane da provare un ordine completo attraverso il modulo installato nel tenant, con consegna duplicata dello stesso evento al gestore dell'app e riscontro su ordine, magazzino e registrazioni contabili. Il test locale e quello sul provider coprono separatamente questi livelli.

## C6 · Ripristino su una seconda VM

Cluster PostgreSQL arrestato regolarmente dopo lo stop dei processi di laboratorio. Copia fisica con [network-recovery](../../cmd/network-recovery/main.go) di postgres, shops, media, private e modules. Trasferimento di un tar da 3.263.354.880 byte tramite una cartella privata del Mac verso una nuova Ubuntu 24.04.5 ARM64 di OrbStack con binari, librerie, asset e bubblewrap già predisposti. Il nodo sorgente è rimasto fermo. Nessun collegamento ai database della preview.

| Passaggio | Secondi |
|---|---:|
| Backup verificato a cluster fermo | 32,48 |
| Creazione e scrittura del tar sul Mac | 4,67 |
| Estrazione sul secondo nodo nel tentativo riuscito | 3,38 |
| Verifica dell'impronta originaria | 1,77 |
| Ripristino verificato in directory nuova | 40,32 |
| Avvio PostgreSQL e risposta della lista centrale | 1,29 |
| Risposta delle liste dei 50 tenant con negozio atteso | 0,95 |
| Confronto finale dei dati SQL | 0,28 |

**Procedura di estrazione.** Il primo tentativo con umask 077 e tar xf ha trasformato alcuni file sintetici 0644 in 0600. Il verificatore include i permessi nell'impronta e ha respinto la copia. Conservare il tar in una directory 0700, estrarre in una destinazione nuova preservando i permessi con tar xpf, verificare con lo SHA-256 già conservato e passare la stessa impronta a restore. Evitare di rigenerare l'impronta a partire dai file ricevuti. Per l'esercizio si è usata la medesima copia sorgente.

**Tempo di recupero osservato** di 47,71 s dall'estrazione corretta alla risposta dei 50 negozi, 48,00 s includendo il confronto SQL. Sono trascorsi 153,59 s dall'inizio del backup a cluster già fermo alla risposta di tutti i negozi, compresi il primo rifiuto e la correzione manuale. Restano esclusi predisposizione del nodo, stop iniziale, DNS, certificati e riapertura del traffico esterno.

**Punto di recupero.** Confrontati per ciascuno dei 51 database il numero di prodotti, varianti e righe di carrello, la quantità in carrello e la somma delle scorte delle varianti. Totali identici di 150.000 prodotti, 1.500.000 varianti, 2.551 righe, 5.102 pezzi e 150.000.000 unità di stock. Verificati anche tre file campione da 1 MiB per media, moduli e catalogo condiviso. Nessuna differenza rispetto allo snapshot congelato. L'intervallo tra copie e le scritture successive determinano la perdita potenziale in esercizio. Non è stato misurato un RPO di produzione.

Le due VM condividono host fisico e archiviazione OrbStack. La prova dimostra ripartenza su un'altra istanza, con dati sintetici e senza moduli attivi. Perdita dell'host, recupero da archivio remoto indipendente, ordini pagati, allegati reali e funzionamento dei worker restano fuori prova.

## C7 · Dipendenze e verifiche periodiche

Il [workflow SaaS](../../.github/workflows/saas.yml) prevede già esecuzione giornaliera alle 03:17 UTC, su push e pull request e avvio manuale. Comprende npm ci, tipi, test Node, build SSR, go vet, suite Go, prove di rete e configuratore. L'esistenza della pianificazione non attesta l'esito delle esecuzioni remote.

Nella copia locale del sorgente sul Mac sono passati go mod verify, npm ls, types:check, npm run check, build SSR e 34 test Node. L'inventario go list -m all ha restituito 117 righe compreso il progetto. package-lock.json contiene 322 voci oltre alla radice, con 10 dipendenze dirette di esecuzione e 7 di sviluppo. Le voci possono includere versioni ripetute e componenti per altre piattaforme.

Rimane da verificare periodicamente lo stato degli avvisi pubblicati per queste versioni. L'integrità dei file non valuta gli avvisi. Si propone un controllo settimanale e prima di ogni rilascio, registrando data, componente, versione installata, uso effettivo, versione corretta, responsabile e scadenza. Ogni mese ripetere i carichi rappresentativi e la prova di recupero, oltre che dopo modifiche a pool, schema, runtime o infrastruttura. Nessuna pianificazione remota modificata.

## C8 · Decisione

**Via libera a un pilota controllato. Rilascio commerciale esteso ancora da approvare.** Le misure dimostrano l'avvio dei 50 processi, la gestione dei carichi descritti, il dialogo del gateway con Stripe e il recupero dei dati campione su una VM distinta. Restano quattro condizioni prioritarie.

1. Definire obiettivi di latenza e tasso di errore per percorso. Ottimizzare la lista e ripetere la prova prolungata sulla VPS candidata, includendo il configuratore prodotto e i suoi mockup.
2. Completare il ciclo Stripe nel negozio con pagamento, riconsegna e rimborso sullo stesso ordine.
3. Concordare tempo massimo di recupero e perdita ammissibile. Provare una copia esterna all'host con ordini, allegati, moduli e worker.
4. Registrare lo stato degli avvisi di dipendenza e l'esito della CI remota. Conservare anche le verifiche di accessibilità e operative ancora aperte in [macrofase B](consolidamento.md).

Intervento limitato a documentazione e dati di misura. Nessuna modifica applicativa, pubblicazione Git o attivazione di release. Alla verifica finale la preview ha risposto ready con HTTP 200 sulla porta 8000 e Host localhost.
