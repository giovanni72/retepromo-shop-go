# Macrofase C · Metodo e misure sulla VM Ubuntu

[Indice](README.md) · [Decisione e capacità](macrofase-c.md) · [HTTP per pagina](benchmark-http.csv) · [Campioni delle risorse](benchmark-risorse.csv)

## Ambiente del 19 dicembre 2026

Codice di main `674694298c16b8e48ac9451454eeb3748eddc3a6` esportato in una copia privata. Build Linux ARM64 con Go e CGO disabilitato, Laravel Go v0.4.0, asset di produzione. Le richieste sono state eseguite su Ubuntu 24.04.5 ARM64 di OrbStack, 17 CPU logiche visibili, circa 31 GiB di RAM e 24 disponibili all'avvio, senza limite CPU o memoria del gruppo. Il Mac ospita altri servizi. Preview 8000 esclusa dal carico.

Laboratorio su filesystem Linux con PostgreSQL 16.16 dedicato, 135 migrazioni iniziali, UTF-8, locale C, 1 GiB di shared buffers, work_mem 4 MiB, 550 connessioni massime, JIT e parallelismo della singola query disattivati, fsync e commit sincrono attivi. Applicazione in produzione con debug spento, cache e sessioni su database, pool centrale 6. Nessun dato di clienti. Il generatore gira nella stessa VM e concorre per le CPU. HTTP su loopback con Host dedicato e porta 28880. Restano esclusi rete esterna, TLS, download degli asset, browser e tempi di interazione.

## Come ripetere la matrice

1. Creare un cluster e directory vuote dedicati. Eseguire migrazioni e configurazione del centrale. Creare progressivamente 1, 5, 10, 25 e 50 negozi attraverso `shops.Network.Create` usando un eseguibile di preparazione separato. Avviare il binario applicativo originale a ogni livello. Usare un database per negozio e isolamento Linux con systemd e bubblewrap. Il centrale si aggiunge ai negozi indicati. Ogni processo ha parallelismo 2, limite 256 MiB, concorrenza 16, pool web 4 e background 1. Moduli opzionali disattivati.
2. Inserire 1.000 prodotti pubblicati per negozio, distribuiti tra 20 categorie, prezzo base 1.000 centesimi e stock 100. Generare dieci taglie attive per articolo con prezzo da 1.001 a 1.010 centesimi, stock 100 ciascuna e collegamenti ai valori. Nomi da Prodotto 000001, slug da prodotto-1 e SKU variante ART-1-1. Nessuna immagine di prodotto, combinazione stampa o promozione. Eseguire ANALYZE. Prima della matrice il centrale contiene 1.000 articoli.
3. Scaldare ogni dominio con una richiesta per percorso. Eseguire 12 client Go concorrenti totali senza pausa, connessioni riusabili, timeout 15 s, nessun redirect seguito. Inviare X-Inertia e la versione della build. Ogni client usa un generatore casuale con seme da 1 a 12 e sceglie tra dieci posizioni nell'ordine lista, lista, ricerca, dettaglio, dettaglio, dettaglio, carrello, lista, dettaglio, ricerca. Estrarre un ID uniforme da 1 alla dimensione del catalogo per ogni richiesta. Le percentuali attese sono rispettivamente 30, 20, 40 e 10.
4. Usare GET su `/products`, `/search/Prodotto%200001`, `/products/prodotto-{id}` e `/cart`. Ricerca fissa indirizzata a 100 nomi, carrello ospite senza riuso di cookie. Richiedere HTTP 200, JSON valido, componente atteso e, per i tenant, nome del negozio atteso nel corpo. Il controllo rileva risposte errate a livello pagina e non confronta ogni campo commerciale.
5. Sullo stesso livello provare prima i domini a rotazione (even), poi 4 richieste ogni 5 sul primo e la quinta a rotazione sugli altri (hot). Durata 12 s ciascuno, eccetto il negozio singolo che ha un solo profilo. Quindi mantenere i 50 negozi avviati e indirizzare le richieste esclusivamente al centrale (stores=0, scale) per 15 s per livello, aggiungendo articoli fino a 10.000, 50.000 e 100.000 e ripetendo ANALYZE a ogni incremento. I 50 negozi non contengono 100.000 prodotti ciascuno.
6. Nel CSV HTTP la riga all aggrega le quattro pagine. Il tempo include lettura e verifica del corpo, i percentili sono per rango arrotondato in alto, il throughput comprende il completamento delle ultime richieste. Ogni cella è una singola finestra breve a carico chiuso. I valori non stimano la capacità sostenibile nell'ora di punta. I test locali di pagamento hanno condiviso la VM per una parte del livello a cinque negozi. Durante il livello a dieci è stata effettuata anche una verifica manuale del carrello sintetico.

## C1 · Catalogo del centrale

| Prodotti | Varianti | DB MiB | Richieste/s | P50 ms | P95 ms | P99 ms | Lista P95 | Ricerca P95 | Scheda P95 | Carrello P95 |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 1.000 | 10.000 | 25,7 | 1.322 | 7,6 | 14,0 | 20,5 | 13,5 | 12,9 | 15,1 | 9,3 |
| 10.000 | 100.000 | 99,6 | 761 | 15,5 | 25,8 | 30,1 | 28,6 | 20,6 | 22,7 | 13,5 |
| 50.000 | 500.000 | 368,1 | 277 | 36,3 | 91,6 | 119,8 | 110,2 | 56,3 | 68,9 | 44,6 |
| 100.000 | 1.000.000 | 694,8 | 145 | 75,1 | 177,3 | 251,7 | 230,4 | 122,7 | 136,3 | 99,8 |

Su una lettura singola successiva, con auto_explain e cache calda, la lista ha impiegato 129,8 ms HTTP, di cui 110,0 ms nella selezione di pagina di [listingPage](../../support/storefront/listing.go). Il piano ha materializzato 100.000 candidati, eseguito 100.000 accessi all'indice catalog_variants_active_price e riletto i candidati per totale e ordinamento. Registrati 352.789 accessi a blocchi già in memoria e 477 blocchi temporanei sia letti sia scritti, circa 3,73 MiB per direzione. L'ordinamento top-N ha usato 26 KiB. La ricerca singola ha richiesto 9,0 ms e la scheda 3,5 ms. Questi tempi sono osservazioni diagnostiche fuori dalla matrice.

Priorità alla selezione della prima pagina senza filtri. Confrontare il piano attuale con una selezione ordinata dei soli ID necessari e un calcolo separato di totale e colori nello stesso snapshot. Verificare anche la visibilità delle varianti, le imposte, l'ordinamento a parità di nome, l'ultima pagina e i filtri. Ripetere con immagini, famiglie colore, traduzioni e ricerche più o meno selettive prima di intervenire sugli indici.

## C2 e C3 · Distribuzione e risorse

| Negozi | Profilo | Richieste/s | P95 ms | P99 ms | CPU app / PG | PSS app / PG MiB | Connessioni / attive |
|---:|---|---:|---:|---:|---:|---:|---:|
| 1 | uniforme | 958 | 19,9 | 24,8 | 0,71 / 1,05 | 67 / 167 | 9 / 4 |
| 5 | uniforme | 2.197 | 9,4 | 12,8 | 2,21 / 3,24 | 150 / 345 | 30 / 9 |
| 5 | 80% | 1.080 | 19,5 | 25,8 | 0,85 / 1,21 | 149 / 370 | 33 / 5 |
| 10 | uniforme | 2.336 | 8,2 | 11,7 | 2,53 / 3,28 | 240 / 564 | 50 / 12 |
| 10 | 80% | 1.137 | 17,8 | 23,7 | 0,88 / 1,25 | 244 / 577 | 51 / 5 |
| 25 | uniforme | 2.634 | 7,9 | 10,1 | 3,18 / 3,98 | 506 / 971 | 79 / 11 |
| 25 | 80% | 1.090 | 18,2 | 24,7 | 0,88 / 1,29 | 511 / 999 | 81 / 5 |
| 50 | uniforme | 1.848 | 9,9 | 14,2 | 2,30 / 3,02 | 937 / 1.516 | 105 / 12 |
| 50 | 80% | 1.184 | 17,8 | 21,6 | 0,96 / 1,36 | 945 / 1.535 | 108 / 4 |

Campioni presi ogni 650 ms più tempo di raccolta, inclusi riscaldamento e coda finale. CPU in core equivalenti medi dall'avvio al penultimo campione, calcolati sui tick dei processi ancora presenti. Possibile sottostima per processi già usciti. Memoria e connessioni sono massimi campionati indipendenti. La PSS ripartisce le pagine condivise tra processi. La somma RSS nel CSV conta più volte le pagine comuni. La misura segue gli alberi del server e di PostgreSQL ed esclude il client, il sistema operativo e il renderer separato. Le connessioni sono i client del cluster esclusa la sonda.

Nei profili uniformi il passaggio da 1 a 50 negozi comporta circa 17,8 MiB di PSS applicativa aggiuntiva per negozio e circa 45 MiB includendo il database, in media sugli estremi. Il profilo concentrato a 50 riduce il throughput del 36% pur consumando meno CPU complessiva. Il singolo processo ha limiti propri. Aumentare i negozi non aumenta automaticamente la capacità del dominio più visitato.

Con 50 tenant il registro del gestore riporta 362 connessioni configurate su un budget di 410, margine 48. Nella successiva prova sul centrale i picchi osservati raggiungono 212 connessioni e 2.853 MiB di PSS combinata. Sul catalogo maggiore PostgreSQL usa circa 5,66 core e l'app 0,14. Dimensionare i pool sul budget e sulle attività di fondo, evitando di dedurre il limite di connessioni dal solo traffico di pochi secondi.

## Scritture e primo caricamento

Prove separate con 12 client Python e rotazione dei 50 negozi. Ogni sequenza usa una connessione nuova. I primi 50 casi sono esclusi dalle statistiche a regime.

| Operazione | Campioni | P50 ms | P95 ms | P99 ms | Max ms |
|---|---:|---:|---:|---:|---:|
| GET carrello vuoto | 2.500 | 3,08 | 5,01 | 7,70 | 62,45 |
| POST aggiunta | 2.500 | 5,28 | 7,81 | 10,31 | 62,90 |
| GET carrello aggiornato | 2.500 | 3,20 | 5,41 | 8,33 | 61,19 |
| Sequenza completa | 2.500 | 11,93 | 16,51 | 23,13 | 70,71 |
| GET lista HTML con SSR | 1.000 | 25,18 | 73,39 | 95,05 | 116,34 |

Carrello con cookie e token CSRF, POST su /cart/items per la variante 1, quantità 2, paese IT. Verificati redirect, negozio e quantità finale. 934 sequenze/s, zero errori. Nessun acquisto concluso in questo carico.

Per SSR il laboratorio ha eseguito una copia degli asset generati con un solo processo Node e porta dedicata 28881. SSR attivato nei profili dei tenant. Verificati link HTML, nome del negozio e prodotto in ogni risposta. 381 pagine/s, zero errori, RSS finale del renderer circa 433 MiB. Il primo giro sui 50 host ha avuto P95 126,7 ms dopo una richiesta di controllo. Cache del sistema già calda. Il cluster SSR di produzione e i tempi di rendering nel browser richiedono un test proprio.
