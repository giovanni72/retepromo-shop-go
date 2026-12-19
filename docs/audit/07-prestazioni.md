# 07 · Prestazioni e capacità

[Indice](README.md) · Misure locali del 19 dicembre 2026

[Benchmark Linux](../../scripts/benchmark-network-linux.sh) eseguito nella VM Ubuntu OrbStack ARM64, 17 CPU logiche visibili, 31 GiB di RAM, 24 GiB disponibili all’avvio. Go 1.27.4, tre ripetizioni da un secondo per caso. Altri test erano in esecuzione sul Mac. Si riportano la mediana delle tre medie per operazione e l’intervallo dei tre P99. Il [benchmark](../../internal/shops/routing_benchmark_test.go) conserva fino a 65.536 campioni per esecuzione.

| Prova | Domini | Tempo per operazione | P99 min–max | Byte allocati per operazione |
|---|---:|---:|---:|---:|
| Routing | 1 | 386,5 ns | 709–959 ns | 264 |
| Routing | 10 | 393,1 ns | 583–958 ns | 264 |
| Routing | 100 | 346,4 ns | 625–708 ns | 264 |
| Routing | 1.000 | 316,8 ns | 459–750 ns | 264 |
| Dati del pannello | 10 | 6,589 µs | 14,208–16,333 µs | 6.176 |
| Dati del pannello | 100 | 91,222 µs | 1,859–2,039 ms | 65.568 |
| Dati del pannello | 1.000 | 943,745 µs | 4,058–4,307 ms | 598.052–598.068 |

Il routing usa un gestore sintetico HTTP 204. Il pannello costruisce dati in memoria. A 1.000 domini alloca circa 598 kB per chiamata. Misurare il pannello completo prima di decidere se paginare anche la raccolta dei dati. I byte allocati per chiamata non rappresentano RAM residente per negozio.

## Catalogo condiviso

[test-shared-catalog.sh](../../scripts/test-shared-catalog.sh) richiede almeno 1.000 originali. Il primo avvio nel solo archivio Git si è fermato per questo prerequisito. Il secondo, in un clone con 1.000 cartelle media copiate localmente, ha superato TestSharedCatalogLab in 64,67 s.

| Negozio sintetico | Import 1.000 prodotti | Risposte immagini | P50 | P95 | P99 | Massimo |
|---|---:|---:|---:|---:|---:|---:|
| 1 | 2,359 s | 1.000/1.000 | 0,283 ms | 0,478 ms | 0,868 ms | 2,633 ms |
| 2 | 2,533 s | 1.000/1.000 | 0,293 ms | 0,619 ms | 1,323 ms | 3,825 ms |
| 3 | 2,266 s | 1.000/1.000 | 0,272 ms | 0,530 ms | 1,224 ms | 3,312 ms |

990 gruppi di file distinti. Occupazione misurata 248.565.760 byte, senza incremento durante le tre importazioni. Il controllo con tre copie fisiche aggiunge 745.697.280 byte. Le chiamate alle immagini sono sequenziali e interne al gestore, senza latenza Internet.

**Limite decisionale.** I dati non consentono di stimare il numero di negozi per VPS. Per farlo servono carichi concorrenti su processi reali, letture e scritture, picchi di traffico a cache fredda e calda, frequenza degli errori, CPU, RSS e connessioni PostgreSQL. Restano da misurare cataloghi da 10.000 a 100.000 prodotti e da 1 a 50 negozi attivi. Nessun carico sintetico è stato inviato alla preview.
