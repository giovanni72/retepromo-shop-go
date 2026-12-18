# Fase 8 · Prestazioni del carrello e della scheda prodotto

> **Documento storico.** Misure e compatibilità al momento dell’introduzione
> di UI 3. Per la procedura di aggiornamento corrente consulta la
> [guida al configuratore](../configuratore.md).

13 dicembre 2026 · [Piano](../piano-implementazione-configuratore.md) · [Confronto con la fase 7](../configuratore-fase-7/README.md)

## Risultati locali

Nel caso di prova da 50 pezzi l'aggiunta al carrello richiede **21 query invece di 30**. La mediana scende da 11,00 a 6,36 ms. Le risorse iniziali del configuratore scendono da 359.682 a 83.509 byte senza compressione.

| Richiesta | Mediana fase 7 → 8, ms | Riduzione | p95 fase 7 → 8, ms | Query fase 7 → 8 |
|---|---:|---:|---:|---:|
| Scheda prodotto | 8,387 → 6,963 | 17,0% | 9,327 → 7,277 | 21 → 21 |
| Preventivo | 4,924 → 3,934 | 20,1% | 5,206 → 4,249 | 10 → 10 |
| Aggiunta al carrello | 11,005 → 6,355 | 42,3% | 11,550 → 7,077 | 30 → 21 |
| Riepilogo checkout | 10,701 → 8,613 | 19,5% | 12,762 → 9,295 | 27 → 26 |

[Campioni prima](../configuratore-fase-7/samples.json) · [Campioni dopo](samples.json) · [Risorse dopo](assets.json) · [Wizard desktop](it-wizard.png)

Stesso scenario della fase 7 su macOS ARM64, PostgreSQL 17 in Docker, server di test in processo e modulo firmato in un processo distinto su socket Unix. Tre cicli di riscaldamento e trenta misurati. I tempi includono il client di test e il database. Il checkout misura la lettura del riepilogo. La variazione è calcolata sui campioni originali. Le due serie sono state eseguite in momenti diversi. I tempi di produzione dipendono anche da hardware, carico e rete. Il vecchio motore integrato della fase 0 rimane più veloce nell'aggiunta al carrello (4,573 ms).

## Carrello

- Una lettura raggruppata recupera le varianti attive dei prodotti pubblici. Nel carrello le chiavi comprendono sia prodotto sia variante. Più righe dello stesso SKU mantengono le quantità aggregate per scorte e sconti.
- Durante l'inserimento le varianti vengono bloccate in ordine di ID. I prezzi osservati, le revisioni e l'aliquota vengono riutilizzati nella sola transazione. Il confronto non carica le etichette delle varianti necessarie soltanto alla visualizzazione. Capienza e verifica degli ordini precedenti condividono una query.
- La matrice dei prezzi viene serializzata direttamente in JSON. Se la verifica transazionale della stampa conferma che il listino è identico, la revisione usa quel listino. Le forniture senza verifica rileggono la matrice. Nessun prezzo viene conservato tra richieste.
- Restano i controlli su revisione, prezzo lordo, valuta, giacenza, file obbligatori, richieste duplicate e scaglioni. Il calcolo del modulo resta esterno alla transazione di scrittura.

## Risorse frontend

| Risorse iniziali senza compressione | Fase 7 | Fase 8 |
|---|---:|---:|
| JS del configuratore cliente | 295.155 B | 55.569 B |
| CSS del configuratore cliente | 64.527 B | 27.940 B |
| Totale scheda prodotto, 22 risorse | 819.504 B | 543.331 B |
| Carrello, 15 risorse | 439.314 B | 439.314 B |
| Checkout, 20 risorse | 449.672 B | 449.672 B |

Il totale della scheda si riduce del **33,7%**. I soli JS e CSS del configuratore diminuiscono del **76,8%**. Le immagini delle posizioni sono nel pacchetto, servite singolarmente quando necessarie. Il percorso amministrativo autenticato seleziona un JS e un CSS dedicati. I nomi pubblici `pilot.js` e `pilot.css` restano stabili sotto l'impronta del pacchetto. Il contratto UI 3 elenca le impronte delle risorse aggiuntive, che il supervisore verifica prima della riapertura. Il test iniziale impone un limite di 100.000 byte per le due risorse cliente. Chromium verifica che nessuna immagine di posizione venga richiesta prima dello step di stampa e decodifica l'immagine del fronte nel caso a posizione unica.

## Aggiornamento e compatibilità

1. Aggiornare prima base, supervisore e strumenti di gestione con supporto UI 3, mantenendo il pacchetto 3.0.1 se già installato. Il protocollo di calcolo e lo schema non cambiano. La nuova base accetta anche UI 2.
2. Compilare il modulo con `./scripts/build-configurator.sh 4.0.0 /privato/moduli.pem /privato/uscita all`. Seguire la [procedura di firma e approvazione](../configuratore-fase-6.md). Usare una nuova versione per ogni successiva distribuzione. I pacchetti locali in `packages/configuratore-fase-8/` sono firmati con una chiave di collaudo.
3. Installare il pacchetto 4.0.0 solo sulle basi aggiornate. Le versioni precedenti del supervisore non riconoscono UI 3. Verificare scheda, selezione di una stampa, immagini, listino admin e ordine. Per rientrare a una base UI 2 ripristinare prima un pacchetto compatibile mediante gli strumenti aggiornati. Seguire la [procedura di recupero](../configuratore-fase-7/README.md) per il rientro al motore integrato.

## Riproduzione

Con i [prerequisiti della fase 7](../configuratore-fase-7/README.md) e PostgreSQL di test isolato, eseguire dalla radice del progetto

```sh
risultati=$(mktemp -d)
./tests/configurator-migration.sh "$risultati"
./tests/configurator-pilot.sh
```

Per il secondo comando impostare `PILOT_TEST_DATABASE_URL` sul database usa e getta. Il primo crea i propri database. I test di migrazione hanno conservato 4 ordini per 2.320 €, 2 allegati, 122 combinazioni e 1.220 prezzi. Verificati anche isolamento della build base, aggiornamento del modulo, rientro, flussi IT/EN, carrello neutro e stampato, pannello admin, rifiuto delle pagine obsolete, SSR e cache. Superati i test Go, vet, i sei test Node, typecheck, controllo frontend e build SSR.

Sul banco Ubuntu ARM64 con unità systemd isolate è stato verificato l'aggiornamento dei pacchetti firmati 3.0.1 → 4.0.0 con controllo del prezzo e del pulsante, sonde attive e coesistenza di Koala e Stripe. La prova separata di guasto intenzionale ha ripristinato il pacchetto di test precedente. Per ripetere il test seguire la [procedura Linux](../configuratore-fase-6.md) passando a `tests/configurator-systemd.sh` dopo kit e repository le directory assolute dei pacchetti di fase 6 e fase 8 in questo ordine.
