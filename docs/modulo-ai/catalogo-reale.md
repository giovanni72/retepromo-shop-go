# Remo in vetrina con i prodotti del negozio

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
