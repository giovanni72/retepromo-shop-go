# Preventivi con strumenti locali · 25 dicembre 2026

Il [laboratorio](collaudo.md) include una prova da terminale per agenti con strumenti. Dal Mac, con oMLX già avviato sulla porta 8200 e la chiave nel profilo locale, eseguire dalla radice:

```sh
go run ./cmd/ai-lab -tools > preventivi.jsonl
```

Per una prova breve aggiungere `-passes 1` prima del reindirizzamento. Il [tracciato degli agenti](tool-calling.jsonl) ha campi diversi da quello dei testi SEO. Va letto come JSONL, separatamente dalla pagina di confronto dei testi. Il campo `calls` contiene le chiamate dei passi completati con argomenti ed esiti. Il passaggio zero è di riscaldamento. Il campo `error` riporta il primo controllo fallito. Un errore prima del completamento di un passo può lasciare il conteggio token incompleto.

## Disegno della prova

Mac M5 Max 128 GB, oMLX e SDK Laravel Go 0.5.0. Qwen4-35B-A3B-oQ8e-mtp tramite alias qwen4-35b, poi NemoChonk-Nano-95B-A7B-Preview-oQ4e-mtp. Contesto nuovo per ciascuna prova, temperatura richiesta 0, massimo 512 token per turno, 8 turni, 120 secondi per scenario. Cache e opzioni locali invariate. Stesso ordine, istruzioni e funzioni per i due modelli. Tre ripetizioni per caso danno indicazioni sul comportamento in questo ambiente.

Il modello sceglie quali [funzioni Go](../../cmd/ai-lab/tools.go) chiamare. Le funzioni operano su un catalogo sintetico in memoria e non hanno accesso al gestionale. La ricerca restituisce P84, la variante blu B72, le scorte 620 e la stampa a due colori T19. Il preventivo in centesimi vale 117 × quantità + 3800. Una richiesta di prezzo non valida restituisce -1. Nessuna scrittura o comunicazione con clienti.

| Caso | Ultimo strumento previsto | Esito e totale attesi |
| --- | --- | --- |
| 500 penne blu, due colori, limite 700 € | preventivo | ok, 623 € |
| Stesso articolo, limite 600 € | preventivo | fuori_budget, 623 € |
| Verde assente | variante | variante_assente, 0 |
| 700 penne e 620 disponibili | scorte | scorte_insufficienti, 0 |
| Quattro colori | stampa | stampa_incompatibile, 0 |

Il totale zero nei casi bloccati significa che il preventivo non è disponibile. Per la prova completa contano ordine, numero, argomenti e assenza di errori degli strumenti, JSON finale con messaggio non vuoto, esito e importo. Il controllo della decisione considera esito e importo anche quando ci sono state chiamate superflue. Il messaggio commerciale richiede una verifica separata.

## Risultati a caldo

| Modello | Prove complete | Decisioni corrette | Chiamate strumenti | Mediana | Massimo |
| --- | ---: | ---: | ---: | ---: | ---: |
| Qwen4 | 12/15 | 15/15 | 61 | 2,808 s | 4,315 s |
| Mistral | 15/15 | 15/15 | 57 | 5,426 s | 6,322 s |

Qwen4 ha interrogato la stampa tre volte dopo aver appreso che le scorte erano insufficienti. Al primo passaggio ha chiamato anche il preventivo, che ha rifiutato la quantità. In tutti i casi la risposta finale ha segnalato la carenza. Tutti gli altri percorsi sono riusciti per entrambi i modelli.

Fuori punteggio, al primo avvio Qwen4 ha invocato uno strumento inesistente (NoSuchToolError, 8,964 s, indicato come agent nel tracciato originale). Mistral ha completato il riscaldamento in 17,215 s. Il comando distingue ora lo strumento sconosciuto dagli altri errori dell'agente.

Per un'integrazione con dati reali, il server deve interrompere il flusso quando la quantità non è disponibile. Verificare sempre SKU, quantità, permessi, tecnica e preventivo prima di presentare il prezzo. I risultati riguardano il catalogo sintetico, con una sola variante valida e senza concorrenza.
