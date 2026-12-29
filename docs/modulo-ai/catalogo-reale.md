# Remo in vetrina con i prodotti del negozio

> Prova storica del prototipo conversazionale. Le vetrine pubbliche ora offrono la [ricerca AI in testata](README.md#ricerca-ai-nella-vetrina) e il configuratore classico.

Prova locale del 29 dicembre 2026. La [prima fase](conversazioni.md) misurava la qualità del dialogo su 50 conversazioni. Per la seconda fase abbiamo usato 20 scenari mirati per ciascuno dei due modelli oMLX. Il [registro della prova](catalogo-reale-omlx.jsonl) contiene le richieste sintetiche, le proposte del modello e le schede verificate dal negozio. Gli importi sono in centesimi di euro.

## Esiti

La versione corretta ha superato **40 controlli su 40**. In 30 casi il negozio ha mostrato proposte e negli altri 10 ha evitato di offrire un articolo incompatibile. Su **83 schede** riferite a 28 modelli di prodotto e 34 SKU distinti, gli importi hanno coinciso al centesimo con il configuratore. Le 71 personalizzazioni comprendono 59 stampe monocolore, 6 stampe digitali monocolore A7 e 6 ricami A7. Le altre 12 schede riguardano articoli neutri.

| Modello locale | Casi superati | Schede | Tempo mediano | 95° percentile | Solo verifica catalogo, mediana |
|---|---:|---:|---:|---:|---:|
| Qwen4 35B | 20/20 | 41 | 3,57 s | 4,98 s | 83,5 ms |
| Mistral 95B | 20/20 | 42 | 4,49 s | 9,20 s | 86,5 ms |

La prova finale è stata eseguita in sequenza, senza altri test oMLX contemporanei. Qwen era già in uso. Il primo turno di Mistral dopo il cambio ha impiegato 23,72 s, compresi nel campione. Questi tempi non misurano un avvio a freddo identico per entrambi i modelli.

Per la richiesta iniziale sui gadget con logo entrambi hanno proposto borracce e tazze, spiegandone l’utilità e chiedendo per quale occasione fossero destinate. I tre esempi hanno quantità diverse in base alla confezione. Il widget non evidenzia un vincitore tra totali di quantità diverse. Qwen è stato più veloce. La qualità della formulazione resta da valutare separatamente, ad esempio l’esordio «Con il logo tuo» è poco naturale.

### Prima della verifica finale

| Modello locale | Prima prova | Ripetizione sui tre casi da fiera | Schede verificate nella prima prova | Tempo mediano | 95° percentile |
|---|---:|---:|---:|---:|---:|
| Qwen4 35B | 20/20 | 3/3 | 41 | 4,16 s | 7,93 s |
| Mistral 95B | 18/20 | 3/3 | 36 | 5,27 s | 9,34 s |

Nella [prima prova completa](catalogo-iniziale-omlx.jsonl) Mistral ha scelto borracce e shopper in poliestere per due richieste da fiera con esclusione delle penne. Nessuna delle proposte rientrava nei 2 € per pezzo con logo. Il negozio ha correttamente evitato di mostrare prodotti oltre il limite, ma ha lasciato il cliente senza alternative.

Abbiamo aggiunto un secondo controllo per le richieste aperte di gadget da evento con quantità e budget. Se la prima selezione non dà risultati, il negozio cerca fino a quattro altre famiglie tra penne, matite, blocchi, taccuini, supporti per smartphone, portachiavi e shopper. Conserva le esclusioni e applica gli stessi controlli di disponibilità e prezzo. La regola non sostituisce un articolo richiesto esplicitamente.

La [ripetizione mirata](catalogo-eventi-omlx.jsonl) copre `fiera`, `cambio` e `no-penne` con entrambi i modelli. Tutti e sei i casi sono passati. Per `no-penne`, a parità di famiglie suggerite da Mistral rispetto alla prima prova, la seconda verifica ha trovato due matite e un supporto per smartphone.

Il controllo del prezzo ha dato lo stesso esito del configuratore su tutte le 77 schede della prima prova e le 15 della ripetizione mirata. Ogni modello ha 15 scenari con proposte e 5 con esito vuoto previsto.

### Esempi dal catalogo

| Richiesta | Esito verificato | Totale IVA inclusa, trasporto escluso |
|---|---|---:|
| Gadget con logo senza quantità | SUBLI MUG BOX, 108 tazze di esempio | 303,05 € |
| Gadget con logo senza quantità | ALUM DRINK 500, 100 borracce di esempio | 322,08 € |
| 500 penne rosse con logo | MARTA, `PRM-PD480RO`, monocolore su un lato | 115,90 € |
| 80 tazze con stampa | Proposta di verificare 96 pezzi, senza sostituire la quantità | — |
| Conferma di 96 pezzi | ICE COLOR MUG, `PRM-PC375AR` | 254,15 € |
| 100 polo uomo manica corta, taglia M | `CMC-BCID001-WH001-M`, ricamo A7 lato cuore | 694,18 € |

Gli altri quattro casi senza proposta riguardano il ricamo sulle penne, 100 borracce a 0,01 € ciascuna, portachiavi senza una lavorazione idonea al logo e 900.000 borracce neutre. Il test propone anche portachiavi neutri e verifica la differenza di comportamento.

## Come leggere la prova

Il laboratorio ha letto il catalogo locale di `demo.localhost` in sola lettura. Nello stato esaminato c’erano 1.727 prodotti pubblicati, 717 assegnazioni di codici di stampa e 19.683 varianti attive con prezzo e giacenza positiva. La copia delle 28 tabelle di catalogo, listino e configurazione è rimasta fuori dal repository. Sono esclusi ordini, account, indirizzi e contatti dei clienti.

Il [test](../../tests/feature/remo_catalogue_test.go) carica i dati in tabelle temporanee di PostgreSQL. Esegue la conversazione nel negozio, passa i nomi delle famiglie al worker locale e, quando il modello produce una frase di ricerca, interroga anche il vocabolario della ricerca AI. Il negozio riceve i filtri di variante e ricalcola le proposte come ospite, con destinazione Italia. Tre richieste includono una cronologia preparata per provare correzioni, mantenimento dei vincoli e conferma della quantità. Sono prove di singoli passaggi, distinte dai dialoghi completi della prima fase.

Per ciascuna proposta il test controlla famiglia, quantità, prezzo massimo quando presente, SKU attivo, scorta e combinazione di personalizzazione. Per il rosso verifica direttamente la famiglia cromatica della variante. Per il ricamo verifica anche la taglia M, la tecnica e la posizione. Richiede poi un preventivo indipendente a `POST /products/{slug}/quote` e confronta imponibile, totale con IVA e costo lordo della lavorazione. Non ci sono acquisti o prenotazioni.

Il campo `advice` contiene la risposta validata del worker con l’eventuale quantità recuperata dal negozio per la frase di ricerca. Il messaggio visibile può essere diverso. Per una quantità definita il widget scrive i totali calcolati dal negozio. In assenza di proposte segnala il problema e può proporre la confezione successiva. Il [test in Chromium](../../tests/remo-catalogue.mjs) riproduce le risposte registrate nel frontend compilato a 1.366 e 390 pixel, senza dipendere da richieste esterne o dalle immagini. Verifica gli esempi, i prezzi nelle schede e nella conversazione, il pulsante per 96 pezzi, la cronologia e il trasferimento della variante e della lavorazione alla scheda.

I tempi si riferiscono alla prova completa. Sommano `ai_ms`, `search_ms` e `catalogue_ms` per ogni richiesta. Comprendono l’eventuale caricamento del modello, la ricerca quando richiesta e il calcolo delle proposte. Escludono la preparazione iniziale delle famiglie, il controllo separato del preventivo e il browser. Il 95° percentile è il 19° valore ordinato su 20. Si tratta di una misura locale, influenzata dal carico di altre prove. Gli identificativi oMLX sono `qwen4-35b` e `NemoChonk-Nano-95B-A7B-Preview-oQ4e-mtp`.

## Limiti

- Il modello propone fino a quattro famiglie. Il negozio esamina al massimo 12 prodotti per famiglia in ordine di prezzo di partenza e restituisce fino a tre schede cercando di rappresentare famiglie diverse. Il minimo evidenziato vale per queste schede. L’assenza di risultati riguarda i candidati verificati.
- Ogni stima riguarda una sola variante e, quando richiesta, una lavorazione che ammette la grafica. Viene scelta quella meno costosa tra le opzioni compatibili. Il configuratore ricalcola i totali se cambiano quantità, ripartizione tra taglie e colori, posizione, formato o numero di stampe. Le giacenze possono cambiare.
- Le prove sono in italiano, in euro, con spedizione esclusa. Le regole sui vincoli testuali coprono espressioni comuni. Non certificano richieste ambigue, tecniche complesse, tempi di consegna o la qualità editoriale di ogni risposta.
- Le prove preliminari hanno individuato la sostituzione delle tazze quando le confezioni erano incompatibili, un filtro colore omesso, l’inclusione della manica lunga e la selezione dell’imbustamento come se fosse una stampa. La lettura delle descrizioni ha inoltre rivelato un portabicchiere classificato tra le borracce. Il controllo sugli accessori usa titolo e descrizione e non modifica il catalogo. I punteggi misurano il comportamento sul campione usato per le correzioni.

## Ripetere il collaudo

Il campione di prova presuppone un catalogo con le stesse famiglie, confezioni, disponibilità e lavorazioni. Con un altro listino verificare i risultati attesi. Avviare oMLX con entrambi i modelli locali e usare una connessione PostgreSQL in sola lettura al catalogo. Il worker usa le impostazioni locali in `~/.omlx/settings.json`. Il laboratorio crea il database temporaneo di test tramite Docker.

```sh
umask 077
work=$(mktemp -d)
psql -XAtq -d "$CATALOGUE_DB" -f scripts/remo-catalogue-fixture.sql > "$work/catalogue.json"
env -u DATABASE_URL -u DB_WRITE_URL \
  REMO_REAL_CATALOGUE="$work/catalogue.json" REMO_REAL_REPORT="$work/report.jsonl" \
  go test ./tests/feature -run '^TestRemoCatalogueLab$' -count=1 -v -timeout 20m
```

Il file del rapporto deve essere nuovo. Per isolare un caso si possono impostare `REMO_LAB_CASE=ricamo` e `REMO_LAB_MODEL=qwen4-35b`. Il test del browser richiede Playwright e Chromium locali. Dopo `npm run build:ssr`, eseguire `node tests/remo-catalogue.mjs` per il registro allegato oppure impostare `REMO_UI_REPORT` con il percorso di un rapporto completo. Eliminare la copia privata del catalogo al termine della verifica.

## Terza fase

Il 29 dicembre 2026 abbiamo ripetuto i 20 scenari per modello e verificato la nuova interfaccia su `demo.localhost:8000`. Il [registro della terza fase](interfaccia-omlx.jsonl) contiene i risultati delle 40 richieste di laboratorio. Le due conversazioni complete in Chromium sono prove aggiuntive.

### Come viene formulato il consiglio

Il modello interpreta la richiesta libera e sceglie le famiglie. Il negozio verifica disponibilità, colore, taglia, lavorazione e prezzo. Il cliente vede l’avanzamento della ricerca e poi la risposta verificata. Il browser evita di mostrare in tempo reale frammenti di testo del modello ancora da controllare.

Le motivazioni usano le caratteristiche presenti nella descrizione, la famiglia e l’occasione. Per esempio, una shopper con manici lunghi si può portare a spalla. Al prezzo più basso si affianca una spiegazione delle differenze d’uso quando disponibili. Il confronto considera le schede selezionate a parità di quantità. A parità di costo segnala l’ex aequo. Se ci sono due limiti di spesa considera il più restrittivo, al netto o al lordo dell’IVA secondo la richiesta. Sottrae i totali esatti, comprensivi della lavorazione prevista, prima di arrotondare i prezzi medi.

Nelle prime prove una correzione della sola quantità poteva cambiare le famiglie suggerite o perdere tutte le proposte. Ora i comandi rapidi per quantità, budget e stampa fanno ricalcolare al negozio le famiglie mostrate. I singoli articoli possono cambiare in base a prezzi, scorte e lavorazioni compatibili. Il messaggio e la risposta vengono mantenuti nella conversazione solo dopo una verifica riuscita.

### Risultati sul catalogo

| Modello locale oMLX | Scenari superati | Con proposte | Senza proposte come previsto | Schede verificate | Mediana | 95° percentile |
|---|---:|---:|---:|---:|---:|---:|
| Qwen4 35B | 20/20 | 15 | 5 | 41 | 3,97 s | 6,30 s |
| Mistral 95B | 20/20 | 15 | 5 | 43 | 5,60 s | 9,14 s |

Il configuratore ha confermato al centesimo le 84 stime su 30 modelli di prodotto e 36 SKU distinti. Le 72 personalizzazioni comprendono 59 stampe monocolore, 6 stampe digitali monocolore A7, 6 ricami A7 e una stampa DTF in quadricromia. Le altre 12 stime riguardano articoli neutri. I tempi seguono il metodo descritto sopra e risentono del carico della macchina. Il test copre i vincoli commerciali e la correttezza dei prezzi. La preferenza per una famiglia rispetto a un’altra rimane una valutazione commerciale.

### Due conversazioni sulla demo

Il [test Go](../../tests/feature/remo_demo_test.go) e il [percorso in Chromium](../../tests/remo-demo.mjs) usano la pagina iniziale, i dati Inertia, le fotografie e le pagine prodotto della demo. Solo il browser di prova carica gli asset nuovi. Per la conversazione e la ricerca interroga il worker locale su oMLX e usa il nuovo codice con la copia isolata del catalogo. Confronta inoltre le proposte iniziali a quantità definita con l’endpoint del negozio in esecuzione. Il collaudo mantiene la configurazione della demo e non effettua ordini.

In entrambi i percorsi il cliente parte da «Consigliami dei gadget da regalare con il mio logo» e precisa «Per una fiera, 500 pezzi, massimo 2 euro l’uno». Seleziona due proposte, chiede «Perché la seconda?», cerca alternative e torna alle prime schede. Poi abbassa il limite a 1,50 € al pezzo, passa a 200 pezzi, toglie e riapplica la stampa e apre la scheda con la bozza. Sono due turni di consulenza su oMLX per percorso. Le modifiche successive interrogano direttamente il catalogo.

| Prova | Confronto a 500 pezzi | Articolo scelto a 200 pezzi | Riscontri diretti sulla demo |
|---|---|---|---:|
| Qwen4, desktop a 1.366 px | MARTA 115,90 € e STAND 585,60 € | MARTA 70,76 € | 15 |
| Mistral, smartphone a 390 px | EVA 445,30 € e ZOE 579,50 € | EVA 214,72 € | 12 |

Gli importi includono stampa e IVA ed escludono il trasporto. Tutti i 27 riscontri, comprese le verifiche ripetute dopo le modifiche, coincidono per prodotto, SKU, quantità, prezzo lordo e costo lordo della stampa. La prova separata con le risposte registrate a 320, 390 e 1.366 px copre anche il passaggio da 80 a 96 tazze previa conferma, il confronto scritto tra prima e terza scheda e il riavvio della conversazione.

Per ripetere le prove con la copia privata preparata sopra, avviare la demo locale e oMLX. Servono Playwright risolvibile da Node e Chromium. Le disponibilità e le risposte dei modelli possono cambiare tra esecuzioni.

```sh
npm run build:ssr
REMO_UI_REPORT=docs/modulo-ai/interfaccia-omlx.jsonl node tests/remo-catalogue.mjs
env -u DATABASE_URL -u DB_WRITE_URL \
  REMO_REAL_CATALOGUE="$work/catalogue.json" REMO_DEMO_BROWSER=1 \
  go test ./tests/feature -run '^TestRemoDemo$' -count=1 -v -timeout 8m
```

## Quarta fase

Il 29 dicembre 2026 abbiamo provato il calcolo della quantità massima con 14 scenari per modello e una nuova copia in sola lettura del catalogo demo. Il [registro della prova](budget-omlx.jsonl) contiene le richieste sintetiche, le risposte intermedie del worker locale e le proposte verificate. Gli importi sono in centesimi. Per le domande sul massimo il cliente legge la risposta costruita con quantità, lavorazione, prezzo e margine calcolati dal negozio. Il testo intermedio del modello può ancora chiedere una quantità.

| Modello locale oMLX | Scenari superati | Schede | Tecniche alternative | Tempo mediano complessivo | Mediana verifica catalogo |
|---|---:|---:|---:|---:|---:|
| Qwen4 35B | 14/14 | 32 | 33 | 3,12 s | 100 ms |
| Mistral 95B | 14/14 | 32 | 33 | 3,83 s | 99,5 ms |

Per ciascun modello 11 casi hanno prodotto offerte. Negli altri tre il budget era insufficiente per una confezione, mancava un tetto complessivo o il cliente richiedeva il trasporto incluso. Gli scenari comprendono anche un cambio di budget, un limite complessivo insieme a uno unitario, imponibile, varianti di colore e taglia, materiale, merce neutra, ricamo lato cuore e una richiesta fissa di 100 polo.

Il configuratore ha confermato **130 importi su 130**, comprese le alternative e le ripetizioni, per 17 modelli di prodotto. Per i 112 preventivi a quantità massima il test ha controllato il confezionamento. In 106 casi la disponibilità permetteva di provare anche la confezione successiva, che superava almeno un limite. Negli altri sei la giacenza impediva di aggiungerla. I 18 preventivi a quantità fissa hanno mantenuto i 100 pezzi richiesti.

### Esempi con IVA inclusa e trasporto escluso

| Articolo | Lavorazione | Budget | Pezzi | Totale |
|---|---|---:|---:|---:|
| ALUM DRINK 500 PC484 | Monocolore | 500 € | 155 | 499,22 € |
| ALUM DRINK 500 PC484 | Quadricromia | 500 € | 122 | 497,13 € |
| ALUM DRINK 750 PC493 | Monocolore | 500 € | 142 | 497,20 € |
| STEEL DRINK PC413 | Monocolore | 500 € | 124 | 497,71 € |
| ICE COLOR MUG PC375 | Monocolore | 500 € | 192 | 461,45 € |
| Polo ID.001 /MEN BCID001, M | Ricamo A7 lato cuore | 800 € | 115 | 798,31 € |

Per la tazza PC375 il massimo corrisponde a quattro confezioni da 48. Per le borracce, specificare «in acciaio» esclude i modelli in alluminio con il solo tappo in acciaio. A parità di budget Remo mette in evidenza la differenza di 31 pezzi tra la PC484 in alluminio e la PC413 in acciaio.

Il negozio esamina fino a 12 candidati per famiglia, per un massimo di quattro famiglie. Presenta fino a tre prodotti e fino a tre tecniche per prodotto. Il massimo si riferisce al modello e alla tecnica indicati, con una sola variante e posizione per preventivo. Il [calcolo](../../handlers/shop/products/budget.go) verifica separatamente gli scaglioni perché uno sconto può rendere conveniente una quantità maggiore. Un [test dedicato](../../handlers/shop/products/budget_test.go) confronta il risultato con il calcolo di ogni confezione possibile in 176 combinazioni di regole, limiti e modalità IVA.

### Verifica sulla demo

Il percorso Chromium usa la demo locale sulla porta 8000, con gli asset nuovi caricati solo dal browser di prova e il codice aggiornato collegato al catalogo isolato come nella terza fase. Su desktop con Qwen4 e su smartphone con Mistral abbiamo provato la stessa richiesta di borracce per i clienti. Per ogni percorso il test ha confrontato sei proposte con il preventivo della scheda prodotto sulla demo e altre tre a 100 pezzi con il servizio di raccomandazione attivo. Tutti i 18 riscontri coincidono.

Il passaggio da quantità massima a 100 pezzi e ritorno ha mantenuto il budget senza una seconda chiamata al modello. Selezionando la quadricromia la bozza ha trasferito variante, 122 pezzi e combinazione di stampa. Sulla scheda prodotto restavano 2,87 €. Passando a 123 pezzi è comparso l’avviso di superamento, rientrato tornando a 122. Le prove non creano ordini e non modificano il modello configurato sulla demo.

Abbiamo ripetuto i 40 scenari precedenti e il percorso della fiera. A quantità fissa il negozio conserva la priorità delle famiglie diverse, così il cliente può continuare a riferirsi alla posizione delle schede. I 27 riscontri del percorso della fiera coincidono con la demo. Il passaggio da 80 a 96 tazze mantiene il messaggio iniziale alle tre larghezze di prova.

Per ripetere i due controlli, preparare la copia privata e gli asset come sopra, con oMLX, demo locale e Chromium disponibili.

```sh
env -u DATABASE_URL -u DB_WRITE_URL REMO_BUDGET_LAB=1 \
  REMO_REAL_CATALOGUE="$work/catalogue.json" REMO_REAL_REPORT="$work/budget.jsonl" \
  go test ./tests/feature -run '^TestRemoCatalogueLab$' -count=1 -v -timeout 18m
env -u DATABASE_URL -u DB_WRITE_URL REMO_BUDGET_LAB=1 \
  REMO_REAL_CATALOGUE="$work/catalogue.json" REMO_DEMO_BROWSER=1 \
  go test ./tests/feature -run '^TestRemoDemo$' -count=1 -v -timeout 8m
```
