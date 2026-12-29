# Remo in vetrina · 50 conversazioni commerciali

> Prova storica del prototipo conversazionale. Le vetrine pubbliche ora offrono la [ricerca AI in testata](README.md#ricerca-ai-nella-vetrina) e il configuratore classico.

Prova locale del 29 dicembre 2026 con oMLX. Il [campione](conversazioni.json) contiene 50 dialoghi sintetici di tre turni ciascuno, 47 in italiano e uno ciascuno in inglese, francese e spagnolo. Ogni modello ha ricevuto gli stessi messaggi. Ogni dialogo ha la propria cronologia, alimentata dalle risposte valide di quel modello.

## Come leggere la prova

Il [test](../../modules/ai-assistant/conversation_lab_test.go) chiama la stessa funzione di generazione del worker. Esegue un riscaldamento per modello, poi due dialoghi alla volta sullo stesso modello. Ogni prova completa comprende 300 turni misurati, più due riscaldamenti esclusi dai conteggi. Temperatura impostata a zero e limite di 512 token per generazione. Le credenziali sono lette da `~/.omlx/settings.json`. Le richieste restano sul Mac.

- Un dialogo supera i controlli quando tutti i turni hanno una risposta valida e nessuna segnalazione. Il test continua anche dopo un errore e termina con esito negativo se ci sono segnalazioni.
- I controlli considerano la forma della risposta, la prima proposta sui gadget con logo, le parole o cifre attese nell’ultimo turno, le esclusioni e il passaggio alla ricerca. Sono verifiche testuali. Possono scartare sinonimi o accettare suggerimenti commercialmente poco realistici. Il limite di un punto interrogativo non esclude due domande nella stessa frase.
- La durata misura un turno completo del worker, inclusa un’eventuale riformulazione. Il 95° percentile è il 143° valore ordinato su 150. I tempi dipendono anche dal carico locale. Non comprendono l’attesa del browser, la coda del negozio, la ricerca dei prodotti o il configuratore.
- La [prima prova](conversazioni-iniziali-omlx.jsonl) e la [seconda prova](conversazioni-omlx.jsonl) contengono le risposte originali del worker, con un record per turno. I campi `model`, `id` e `turn` identificano ogni risposta. `misses` registra le segnalazioni, `error` le chiamate senza risposta accettata. Si può ignorare `id=warmup`.
- In negozio, se è presente `advice.search`, il widget attende il catalogo e mostra l’esito verificato al posto del testo del modello. Il laboratorio conserva la proposta grezza del worker per consentirne la revisione. Il collegamento al catalogo si verifica separatamente.

## Risultati

| Istruzioni | Modello | Dialoghi senza segnalazioni | Turni validi | Scelte complete | Mediana | 95° percentile |
|---|---|---:|---:|---:|---:|---:|
| Prime | Qwen4 · 35B | 43/50 | 150/150 | 10/10 | 4,91 s | 8,49 s |
| **Prime** | **Mistral · 95B** | **49/50** | **149/150** | **10/10** | **7,08 s** | **12,28 s** |
| **Seconde** | **Qwen4 · 35B** | **48/50** | **149/150** | **10/10** | **4,23 s** | **5,74 s** |
| Seconde | Mistral · 95B | 44/50 | 150/150 | 6/10 | 5,93 s | 6,70 s |

Le righe in grassetto indicano le istruzioni scelte per ciascun modello. La scelta è avvenuta sullo stesso campione usato per la misura. Il numero di scelte complete indica quante volte il terzo turno ha proposto la ricerca attesa con i requisiti richiesti. Per le istruzioni scelte il [test del widget](../../tests/remo.test.mjs) verifica anche le 20 frasi di ricerca registrate dopo la rimozione dei riferimenti generici al logo. Tutte mantengono le caratteristiche controllate. Questo dato riguarda le frasi inviate alla ricerca, senza misurare la disponibilità reale dei prodotti.

Su 600 turni misurati, il worker ha restituito 598 risposte valide. La frase «Che articolo stai cercando?» non compare nelle risposte accettate. Il worker blocca esplicitamente questa formula. Nessuna delle due prove complete ha superato tutti i controlli.

## Cosa è cambiato

Nella prima prova Qwen citava anche il valore precedente in quattro riepiloghi. In altri tre dialoghi il vocabolario del controllo escludeva risposte plausibili, fra cui «montano» al posto di «montagna» e la proposta di una chiavetta USB. Mistral ha avuto una risposta scartata al secondo turno del caso `stock`. Nelle dieci ricerche finali Qwen aggiungeva riferimenti alla personalizzazione in sei richieste che non la indicavano, Mistral in tre.

Per la seconda prova abbiamo precisato che i riepiloghi devono usare solo i valori attuali richiesti. Abbiamo separato le proposte del consulente dai requisiti confermati dal cliente e riservato la frase di ricerca alle caratteristiche dell’articolo. Il widget conserva la preferenza di stampa espressa dal cliente. Domande, soglie e criteri automatici sono rimasti invariati.

Qwen ha eliminato i vecchi valori dai quattro riepiloghi e non ha aggiunto la stampa nelle dieci ricerche finali. Nel caso `fiere-estero` ha suggerito oggetti leggeri e pieghevoli senza menzionare bagaglio o volo. In `congresso` il secondo turno è stato scartato. Il riepilogo successivo ha quindi perso il numero dei partecipanti e l’esigenza di prendere appunti.

Mistral con le seconde istruzioni ha omesso il passaggio alla ricerca per polo, taccuini e borracce. Per le shopper ha chiesto nuovamente la quantità già indicata. Negli altri due casi segnalati ha proposto alternative non previste dal controllo, fra cui calzini e organizer da scrivania. Per questo motivo il worker usa le prime istruzioni con Mistral e le seconde con Qwen. La configurazione del negozio determina quale modello usare.

### Limiti commerciali

Per «Consigliami dei gadget da regalare con il mio logo» entrambi i modelli danno idee già al primo messaggio. Con fiera, 500 pezzi, limite di 2 euro e penne escluse, entrambi ricordano i vincoli. Qwen propone anche una borraccia termica. Il prezzo con stampa resta da verificare. Nei testi di Qwen compaiono anche parole inglesi fuori contesto e domande doppie con un solo punto interrogativo. La scelta del modello da sola non risolve la verifica del budget.

### Verifiche successive

Il controllo dei numeri poteva scartare un consiglio per un taccuino A5. La ripetizione diagnostica ha mostrato una risposta scartata con quel formato. Ora Remo distingue i formati della carta dalle cifre usate per prezzi e quantità. Può suggerire un taccuino A5, ma può filtrare per A5 solo se lo ha indicato il cliente. La correzione è successiva alle due prove complete. I dati della tabella restano quelli delle esecuzioni originali.

Le [ripetizioni mirate dopo la correzione](conversazioni-ripetute-omlx.jsonl) sono passate per tutti e sei i turni. Qwen ha suggerito il taccuino A5 e poi ricordato il congresso medico a Bologna, i 260 partecipanti e la necessità di prendere appunti. Mistral ha ricordato gli 800 pezzi senza garantire la disponibilità a magazzino. La causa dello scarto originario su Mistral non è stata riprodotta.

Con Qwen e un negozio temporaneo la sequenza «Consigliami dei gadget con il mio logo per una fiera, 100 pezzi» e «Mostrami le borse Alba» ha prodotto la ricerca «borse Alba 100 pezzi». Il negozio ha restituito i filtri `category=borse`, `brand=alba` e `quantity=100`.

## Ripetere la prova

Con oMLX in ascolto su `127.0.0.1:8200` e i [due modelli locali](../../internal/shopmodules/ai_models.json) disponibili, eseguire dalla radice del progetto

```sh
dir=$(mktemp -d)
REMO_LAB_REPORT="$dir/turni.jsonl" go test ./modules/ai-assistant -run '^TestRemoCommercialDialogues$' -timeout 45m -v -count=1
```

Il comando usa le istruzioni attuali. Per isolare un caso si possono aggiungere `REMO_LAB_CASE=congresso` e `REMO_LAB_MODEL=qwen4-35b`. Il percorso di uscita deve essere nuovo. Senza `REMO_LAB_REPORT` il test controlla la struttura dei 50 casi e salta le chiamate reali.

Per il percorso HTTP su due cataloghi temporanei servono Docker e i prerequisiti della suite di rete. Il primo comando usa un trasporto simulato, il secondo interroga oMLX.

```sh
NETWORK_TEST_OMLX=fixture bash scripts/test-shop-network.sh
NETWORK_TEST_OMLX=1 bash scripts/test-shop-network.sh
```
