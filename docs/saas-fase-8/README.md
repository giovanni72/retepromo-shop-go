# Fase 8 · Collaudo dei negozi e capacità

## Protocollo

Benchmark Linux ARM64 su OrbStack. Ogni taglio usa un contenitore PostgreSQL 17 Alpine con Node 24, CPU dedicate al contenitore tramite cpuset e quota, RAM limitata senza swap aggiuntiva. Il sistema host e gli altri servizi rimangono condivisi. Il limite di 32 GiB è nominale e supera leggermente la RAM totale osservata dalla VM. Non si tratta di quattro VPS fisiche.

Per ciascun taglio vengono creati progressivamente 10, 25, 50 e 100 negozi su PostgreSQL con ruoli, migrazioni e dati separati. Le misure includono gateway Go, generatore HTTP, pool delle applicazioni, database dei negozi, registro, catalogo, cache e coda PostgreSQL e cluster Inertia SSR sul loopback. Il cluster usa il parallelismo disponibile nel cpuset. L'avvio e il popolamento dei negozi sono esclusi dalle latenze. Il processo di coda interroga la coda locale senza arretrato. Un ciclo in background importa una revisione da un connettore Koala simulato, aggiorna un negozio a rotazione, esegue il worker e attende 250 ms.

Una richiesta di riscaldamento per dominio, poi 40 richieste al negozio A da solo. Per 8 secondi un client continua a leggere A e altri quattro ruotano sugli altri domini. Ciascun client attende la risposta prima di proseguire. Il pool ammette sei negozi residenti. Il rendering è verificato cercando nell'HTML il titolo H1 del negozio atteso. Le latenze in millisecondi riguardano le risposte corrette. Ogni errore, assenza del titolo SSR o risposta del negozio sbagliato viene conteggiato separatamente nei [campioni](samples.json). I percentili usano il rango intero superiore.

La prova usa una scheda con due taglie per negozio, thumbnail minima, rete locale e dati sintetici. Il test esclude TLS, CDN, latenza dei fornitori, provider di pagamento, immagini reali, cataloghi estesi e picchi sopra i cinque client. Le serie brevi non stimano la crescita della RAM su più giorni o il numero di abbonati sostenibile. Il confronto con il benchmark PHP della fase 0 richiederebbe di ripetere lo stesso scenario su PHP.

## Lettura

RAM in MiB dal primo campione al massimo osservato, inclusa cache dei file. Anonima indica la parte anonima massima rilevata da cgroup v2. DB è la somma dei database applicativi in MiB e non include WAL e copie di sicurezza. Conn. indica il picco di connessioni client osservato su PostgreSQL incluso il monitor. Pool è il massimo di negozi residenti. I campioni sono distanziati di circa 500 ms. P95 A confronta il negozio da solo e insieme agli altri, includendo il carico della sincronizzazione. La differenza comprende anche la maggiore concorrenza. I cicli indicano le importazioni completate con worker.

## Riproduzione

Dalla radice del repository, con Docker ARM64, Go, Node, Python 3 e strumenti PostgreSQL compatibili. Il test di capacità crea immagini locali da una directory contenente solo binario di test, viste e asset pubblici. I contenitori di prova non hanno rete esterna. Non fornire URL di produzione.

```sh
bash scripts/test-platform.sh
bash scripts/test-platform-module.sh
RP_SECONDS=8 bash scripts/bench-platform.sh /tmp/rp-capacity
python3 scripts/report-platform.py /tmp/rp-capacity docs/saas-fase-8
```

## Misure
| CPU/GiB | Negozi | Richieste | Errori | OK/s | P95 | P99 | P95 A | P95 altri | RAM | Anonima | DB | Conn. | Pool | Cicli |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 2/4 | 10 | 1183 | 0 | 147.9 | 80.6 | 96.0 | 11.2 → 21.7 | 89.3 | 595 → 918 | 486 | 159 | 29 | 6 | 22 |
| 2/4 | 25 | 1021 | 0 | 127.6 | 91.7 | 103.0 | 11.7 → 27.4 | 97.9 | 1284 → 1303 | 505 | 373 | 25 | 6 | 20 |
| 2/4 | 50 | 896 | 0 | 112.0 | 106.7 | 141.2 | 7.2 → 31.7 | 118.2 | 1598 → 1801 | 421 | 730 | 25 | 6 | 19 |
| 2/4 | 100 | 951 | 0 | 118.9 | 100.6 | 117.1 | 9.5 → 30.2 | 108.1 | 2023 → 2046 | 434 | 1445 | 25 | 6 | 19 |
| 4/8 | 10 | 1865 | 0 | 233.1 | 50.3 | 59.7 | 10.4 → 14.5 | 55.9 | 675 → 1314 | 862 | 159 | 41 | 6 | 25 |
| 4/8 | 25 | 1514 | 0 | 189.2 | 58.1 | 65.4 | 6.2 → 17.2 | 62.3 | 1209 → 1307 | 663 | 374 | 26 | 6 | 21 |
| 4/8 | 50 | 1489 | 0 | 186.1 | 58.4 | 66.0 | 8.0 → 17.0 | 62.8 | 1828 → 1964 | 727 | 731 | 26 | 6 | 22 |
| 4/8 | 100 | 1451 | 0 | 181.4 | 59.5 | 66.9 | 7.6 → 17.6 | 63.5 | 1753 → 1781 | 745 | 1446 | 26 | 6 | 21 |
| 8/16 | 10 | 2066 | 0 | 258.2 | 40.8 | 47.2 | 10.1 → 12.4 | 43.1 | 780 → 1547 | 1094 | 159 | 40 | 6 | 26 |
| 8/16 | 25 | 1795 | 0 | 224.4 | 45.8 | 52.2 | 7.1 → 14.8 | 48.9 | 1438 → 1649 | 876 | 374 | 26 | 6 | 22 |
| 8/16 | 50 | 1822 | 0 | 227.8 | 45.3 | 51.1 | 6.3 → 14.0 | 48.2 | 1750 → 2104 | 997 | 731 | 26 | 6 | 23 |
| 8/16 | 100 | 1701 | 0 | 212.6 | 47.9 | 56.8 | 7.5 → 15.1 | 51.8 | 3276 → 3276 | 1216 | 1446 | 26 | 6 | 23 |
| 16/32 | 10 | 2037 | 0 | 254.6 | 40.5 | 47.4 | 6.8 → 12.2 | 43.0 | 1009 → 1867 | 1405 | 159 | 40 | 6 | 26 |
| 16/32 | 25 | 1874 | 0 | 234.2 | 43.5 | 47.9 | 6.7 → 13.6 | 45.5 | 1734 → 1933 | 1100 | 374 | 25 | 6 | 23 |
| 16/32 | 50 | 1792 | 0 | 224.0 | 45.5 | 50.6 | 7.2 → 14.1 | 48.5 | 1828 → 2239 | 1407 | 731 | 26 | 6 | 23 |
| 16/32 | 100 | 1835 | 0 | 229.4 | 44.7 | 49.3 | 6.2 → 13.3 | 47.4 | 3430 → 3708 | 1675 | 1446 | 25 | 6 | 23 |

## Prova separata di importazione massiva

Il [confronto tra 10.000 e 50.000 prodotti](sincronizzazione.md) riporta i tempi per ciascun negozio, i consumi di CPU e memoria, lo spazio PostgreSQL e il ritardo stimato con lo scheduler della demo.

Il [collaudo della propagazione](../saas-fase-5.md) usa un feed simulato di 1.000 prodotti e tre database negozio. Misura il tempo di aggiornamento di tutti gli articoli, il picco di memoria del container e la crescita dei database. Il benchmark HTTP qui sopra misura invece le risposte delle vetrine con SSR e attività in background. Per dimensionare la VPS resta da misurare il carico simultaneo con immagini, code e cataloghi di dimensioni realistiche.

## Indicazioni per il pilota

Le 16 misure comprendono 25.292 richieste e 358 cicli in background. Nessun errore osservato, nessun HTML privo di titolo SSR e nessun titolo di un altro negozio. Il picco campionato è stato di 41 connessioni PostgreSQL complessive e 5 connessioni aperte nel pool di lettura del registro. Il budget per il pool resta indipendente dal numero totale di negozi. Con più di sei domini simultaneamente occupati il gateway può rifiutare richieste con 503. Lo scenario misurato non raggiunge tale concorrenza.

Per un primo pilota assistito a basso traffico partirei da 4 CPU e 8 GiB con monitoraggio. A 100 negozi il P99 scende da 117,1 a 66,9 ms rispetto al taglio inferiore. Salendo a 8 CPU e 16 GiB scende a 56,8 ms e si ottiene più margine per i dati. Il taglio da 16 CPU riduce ulteriormente la latenza ma il vantaggio rispetto a 8 CPU è limitato in questa prova. Il dimensionamento va ripetuto con il catalogo reale, importazione completa, code non vuote, più client concorrenti e durata estesa prima di offrire garanzie di servizio. Il banco ha condiviso l'host con altri servizi locali e verifiche funzionali. I numeri non rappresentano una previsione contrattuale.

## Audit del 14 dicembre 2026

Il primo tentativo si è interrotto per una contesa al passaggio da creazione ad attivazione. La chiusura del collegamento non garantiva il rilascio immediato del lock lato server. Le connessioni dedicate ora richiedono lo sblocco esplicito prima della chiusura. La serie riportata è la ripetizione completa dopo la correzione. Corretto anche l'inoltro del flag `INERTIA_SSR` nelle configurazioni dei negozi. Usare il server Inertia condiviso sul loopback.

Il pilota locale usa shop1.retepromo.test con selezione manuale, shop2 con configuratore e selezione automatica e shop3 con prodotto privato, offerte comuni e sconto sul listino. Le verifiche coprono reimpiego di sessioni, chiavi cache identiche, reset amministrativo accodato nel solo negozio destinatario, webhook firmati con segreti sintetici distinti, credenziali DB, lettura di file omonimi, esclusioni, aggiornamenti, storico ordine dopo variazione del costo e recupero isolato. Le verifiche dei webhook non contattano il provider. Nessuna credenziale commerciale è stata caricata. Il pilota esterno resta da autorizzare separatamente.
