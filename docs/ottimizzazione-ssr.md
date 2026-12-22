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
