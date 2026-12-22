# Ottimizzazione del rendering Inertia

## Fase 27 — Confronto ripetibile su OrbStack

Dalla radice del servizio nella VM Linux con due CPU disponibili (0 e 1), indicare il percorso dello script nel checkout montato e due directory di release. Scegliere esclusivamente percorsi pubblici Inertia della preview locale.

```sh
python3 "$REPO/scripts/benchmark-ssr.py" "$OLD" "$NEW" \
  --node bin/node-22.24.0 --host demo.localhost:8000 \
  --page /login --page /en/login \
  --page /products/adults-authentic-sweat-je262m-ed7e5cbf-78492 \
  --page /en/products/adults-authentic-sweat-je262m-ed7e5cbf-78492
```

Le pagine sono lette una volta dalla 8000, senza credenziali, e riutilizzate per ogni versione. Lo script crea copie temporanee, cambia porta e abilita la raccolta forzata solo nei processi di prova. Il JSON riporta PSS, RSS, memoria privata modificata, heap ed external in MiB, tempi medi, mediani e p95 in ms per blocco, memoria dopo l’inattività e scarto finale rispetto alla prima release. Per la memoria complessiva confrontare PSS. La somma RSS conta più volte le pagine condivise. Il confronto non misura il tempo di risposta del database o del browser.

Usare `--concurrency 4 --batches 16 48 --idle 2` per la prova concorrente. Controlli su disponibilità, risposte, stabilità dei due worker e soglia di 500 MiB PSS ai punti di misura. Per pagine protette e combinazioni linguistiche usare i test applicativi con sessioni di prova.

Audit dev.319 con quattro pagine IT/EN e 2 secondi di inattività. Su 3.072 rendering PSS da 134,62 a 395,08 MiB, heap finale 60,24 MiB, mediana ultimo blocco 3,828 ms. Verificati anche 64 rendering concorrenti e confronto doppio della stessa release. La scrittura atomica dei report evita campioni parziali.

## Fase 28 — Coordinatore

La build SSR standard produce `bootstrap/ssr/app.js` come coordinatore Node e `assets/renderer-main.js` come ingresso Inertia dei worker. Il comando systemd e il formato della release rimangono invariati. La build pilota del configuratore continua ad esportare direttamente il renderer. Solo i worker caricano Vue, servono le rotte HTTP e compilano le pagine. Il loro numero segue come prima le CPU disponibili.

Il coordinatore riceve shutdown dal worker, gestisce SIGINT e SIGTERM e sostituisce i worker terminati accidentalmente. Al quarto guasto entro 30 secondi termina con errore per restituire il controllo al gestore del servizio. Il rollback seleziona la release firmata precedente completa di launcher e asset.

Audit con 65 test Node, inclusi ripristino, spegnimento e arresto per errori ripetuti, tipi, lint e build SSR. Sulla VM la copia isolata ha avviato due worker, servito 144 rendering IT/EN e misurato 108,19 MiB PSS iniziali.

## Fase 29 — Layout e guide

Il resolver Inertia prepara il layout amministrativo solo nelle sue pagine. Attende il modulo prima del montaggio per conservare la sequenza di inizializzazione della navigazione. I componenti di benvenuto e dei primi passi sono asincroni. Dashboard, guida e pagine con onboarding caricano il dizionario della lingua richiesta prima del rendering. Le quattro raccolte `guides.<lingua>.json` conservano integralmente i dati della raccolta originale. Nel modulo amministrativo autonomo del configuratore rimangono disponibili insieme anche senza navigazione Inertia.

Audit con tipi, 65 test Node, build SSR e configuratore, confronto dei JSON, Chrome desktop e mobile. Il test di navigazione ha intercettato una modifica inattesa dell’URL del centrale in presenza di un layout asincrono. Risolto anticipando il caricamento nel resolver. Controllato che la guida italiana non scarichi traduzioni extra e quella francese carichi solo il francese. Il file di ingresso del renderer è sceso da 591 a 190 kB prima della compressione.
