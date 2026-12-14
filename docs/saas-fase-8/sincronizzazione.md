# Importazione e aggiornamento di tre negozi · 14 dicembre 2026

## Confronto con il worker dedicato

Il 14 dicembre 2026 abbiamo ripetuto entrambe le prove con tre negozi in parallelo e lo stesso limite di 4 CPU e 4 GiB. La prima misura di riferimento usa pagine consecutive in sequenza, senza le attese del timer. La seconda usa il [worker per nodo](../saas-fase-4.md) con tre esecutori. Una misura completa per taglio e configurazione. Il confronto include insieme concorrenza, riuso dell'applicazione tra pagine e scritture raggruppate. Non isola il contributo di ciascuna modifica.

| Prodotti per negozio | Operazione | Centro dopo, s | Tre negozi prima, s | Tre negozi dopo, s | Riduzione tempo nei negozi | Core medi dopo | Picco cumulativo dopo, MiB |
| ---: | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 10.000 | Primo carico | 0,62 | 129,68 | 56,49 | 56,4% | 2,48 | 1.038,1 |
| 10.000 | Tutti i costi | 0,63 | 100,70 | 23,01 | 77,2% | 1,85 | 1.205,7 |
| 10.000 | 100 costi | 0,54 | — | 2,37 | — | 2,18 | 1.205,7 |
| 50.000 | Primo carico | 3,00 | 498,68 | 247,47 | 50,4% | 2,36 | 2.276,5 |
| 50.000 | Tutti i costi | 3,08 | 500,13 | 110,02 | 78,0% | 1,81 | 2.654,4 |
| 50.000 | 500 costi | 2,79 | — | 7,49 | — | 1,77 | 2.860,6 |

Il terzo ciclo modifica il costo da 9 a 10 € per un prodotto ogni cento. Tutti e tre i negozi riutilizzano rispettivamente 9.900 o 49.500 offerte e verificano l'intero assortimento. Le schede aggiornate passano a 15 € nei primi due negozi e conservano i 15 € fissi nel terzo. La vecchia prova non misurava cambiamenti all'1%. La durata dei singoli negozi si sovrappone e non va sommata.

A parità di due cicli su 50.000 prodotti il picco sale da 1.802,6 a 2.654,4 MiB. La crescita complessiva dei tre database locali scende da 1.852,3 a 1.504,0 MiB. Il centro cresce di 242,2 MiB. Dopo il terzo ciclo le crescite cumulative sono 1.605,2 MiB per i tre negozi e 256,6 MiB per il centro. A 10.000 prodotti, dopo il terzo ciclo, sono rispettivamente 399,3 e 54,6 MiB. Nessun evento OOM. I dati comprendono cache e spazio PostgreSQL riutilizzabile secondo il protocollo sotto.

Estratti del worker per [10.000](sync-worker-10000.txt) e [50.000](sync-worker-50000.txt). I tempi di distribuzione includono il controllo di avanzamento ed escludono la query finale di verifica delle varianti. Una prova preliminare è stata interrotta per correggere questa query, che ora collega sia prodotto sia variante. Sono riportate solo le ripetizioni complete. Dopo le misure sono stati affinati il recupero da errori e il monitoraggio, ricontrollati con prove mirate e suite Go.

## Protocollo

Una prova per taglio in un container OrbStack isolato senza rete esterna, PostgreSQL 17 Alpine, 4 CPU, 4 GiB senza swap aggiuntiva. Tre negozi temporanei su database separati per ciascuna prova. Il feed simulato usa quattro taglie attive per articolo, senza immagini. Sono esclusi rete Koala, timer, SSR, traffico delle vetrine e checkout. La prova non modifica i negozi permanenti della demo Ubuntu.

Il primo ciclo importa il catalogo con costo di 8 €, il secondo aggiorna tutti i costi a 9 €. I negozi 1 e 2 applicano un ricarico del 50% sulla prima fascia, passando da 12 € a 13,50 €. Il terzo conserva il prezzo fisso di 15 €. Il test verifica la revisione sincronizzata, il numero di prodotti e varianti attive con prezzo applicato e l'importo base atteso per ciascun negozio. Entrambi i cicli sono passati per entrambi i tagli.

## Tempi prima del worker

Tempi in secondi. Ogni negozio elabora consecutivamente tutte le pagine prima di passare al successivo. La colonna dei tre negozi include la verifica della revisione ed esclude il tempo del centro. CPU media in core per l'intero ciclo, incluso PostgreSQL.

| Prodotti per negozio | Ciclo | Centro | Negozio 1 | Negozio 2 | Negozio 3 | Tre negozi | CPU media |
| ---: | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 10.000 | Primo carico | 0,58 | 46,15 | 46,40 | 37,13 | 129,68 | 1,01 |
| 10.000 | Aggiornamento | 0,61 | 35,09 | 35,10 | 30,51 | 100,70 | 1,02 |
| 50.000 | Primo carico | 2,89 | 199,09 | 149,55 | 150,03 | 498,68 | 1,01 |
| 50.000 | Aggiornamento | 3,30 | 174,06 | 173,88 | 152,19 | 500,13 | 1,02 |

## Memoria e spazio prima del worker in MiB

| Prodotti | Fine ciclo | Picco cumulativo del container | Crescita DB centrale | Crescita tre DB negozi | Media per negozio |
| ---: | --- | ---: | ---: | ---: | ---: |
| 10.000 | Primo carico | 812,5 | 26,3 | 278,4 | 92,8 |
| 10.000 | Aggiornamento | 1.033,5 | 50,0 | 466,9 | 155,6 |
| 50.000 | Primo carico | 1.051,8 | 122,7 | 1.182,0 | 394,0 |
| 50.000 | Aggiornamento | 1.802,6 | 242,2 | 1.852,3 | 617,4 |

Il picco cgroup comprende Go, PostgreSQL e cache dei file. Nessun evento OOM. Durante il test maggiore, 64 campioni aggiuntivi di `memory.stat` a intervalli di 15 secondi hanno mostrato fino a 1,51 GiB nella categoria `file`, che include anche memoria condivisa. Il picco totale non equivale alla memoria privata dell'applicazione.

La crescita è misurata con `pg_database_size` rispetto alla base precedente al primo carico. Le righe di uno stesso taglio sono cumulative e non vanno sommate. I database includono spazio riutilizzabile. Restano esclusi registro, backup, immagini e log transazionali PostgreSQL. La directory `pg_wal` ha raggiunto circa 1 GiB nei campioni della prova maggiore. Una sola revisione di aggiornamento non consente di stimare la crescita mensile.

## Impatto del timer prima del worker

Il 14 dicembre il timer Ubuntu eseguiva una volta al minuto `tenant:schedule` e `tenant:work` per ogni negozio attivo. Con una pagina da 100 riferimenti per fornitore e un ultimo passaggio per chiudere una pagina piena, occorrono 101 o 501 cicli per negozio. Se ogni ciclo termina entro il minuto, il completamento è atteso dopo circa 1 h 40 min o 8 h 20 min dalla prima esecuzione. È una stima per il timer, distinta dal tempo di elaborazione misurato. I tre negozi ricevono ciascuno un passaggio nello stesso ciclo.

Il nuovo worker esegue le pagine consecutive. Prima di dimensionare la VPS misurare insieme latenza delle vetrine, connessioni e ritardo di propagazione. Il limite di 4 GiB collaudato qui riguarda esclusivamente il banco di importazione.

## Riproduzione

Dalla radice del progetto con Docker e Go, eseguire un comando alla volta. La versione corrente usa il worker. I dati sequenziali sono conservati come riferimento storico.

```sh
scripts/test-supplier-sync.sh 10000
scripts/test-supplier-sync.sh 50000
```

Estratti delle misure del test per [10.000 prodotti](sync-10000.txt) e [50.000 prodotti](sync-50000.txt). I campioni esterni di memoria e WAL sono stati raccolti separatamente durante l'esecuzione.
