# Secondo audit del modulo Fornitori

Data: 25 dicembre 2026. Codice esaminato: commit `0e746d8`, che comprende le correzioni di `8da84a1` e `8f61bcb`. Sostituisce il primo audit, eseguito su `e16d386` più modifiche non committate.

L'audit non ha modificato il codice, non ha chiamato i servizi reali di Camac e non ha toccato lo staging.

## Esito

Le correzioni sono sostanziali: dei 13 rilievi principali del primo audit, 9 sono risolti e 4 lo sono in parte. **Le giacenze automatiche, però, non sono ancora affidabili.** Basta uno SKU assente dal file Camac perché nessun aggiornamento automatico venga applicato, a nessun prodotto.

| N. | Rilievo aperto | Priorità | Verifica |
| --- | --- | --- | --- |
| A | Uno SKU assente ferma tutte le giacenze automatiche | Alta | Riprodotto |
| B | Prodotti spariti o esauriti conservano la giacenza senza anomalia | Alta | Riprodotto |
| C | Un listino parziale viene annullato dal successivo aggiornamento prezzi | Media | Riprodotto |
| D | Il pannello nasconde il motivo degli errori | Media | Lettura del codice |
| E | Un profilo non valido blocca tutte le pianificazioni | Media | Riprodotto |
| F | Il trasferimento di un modello non collegato lascia il prodotto nel vecchio marchio | Bassa | Riprodotto |
| G | Rilievi minori | Bassa | Vedi dettaglio |

«Riprodotto» indica una prova eseguita con un test temporaneo e dati simulati, poi rimosso.

## Stato dei rilievi del primo audit

| N. | Rilievo | Stato | Nota |
| --- | --- | --- | --- |
| 1 | Le varianti esaurite conservano la vecchia giacenza | In parte | Lo zero esplicito ora viene applicato. Restano i casi A e B |
| 2 | Un lotto in attesa ferma la pianificazione | In parte | Il nuovo lotto sostituisce il precedente, ma può richiedere conferma ogni volta (A) |
| 3 | Un listino annullato o parziale blocca le importazioni | In parte | I valori confermati sono protetti. Il lotto parziale resta un problema (C) |
| 4 | «Disabilita outlet» senza limite di sicurezza | Risolto | Elenco e conferma prima di applicare. Non c'è una soglia percentuale |
| 5 | Descrizioni manuali sovrascritte sui prodotti adottati | Risolto | Riferimento corretto e avviso prima delle due azioni |
| 6 | Le due vie di aggiornamento usano prezzi diversi | Risolto | Vale l'acquisizione più recente. Il pannello mostra origine e data |
| 7 | Un errore temporaneo fa fallire il lotto | In parte | Tre nuovi tentativi per passo. Un lotto fallito non si può riprendere |
| 8 | Un modello che cambia marchio blocca il nuovo marchio | Risolto | Il modello viene ignorato e segnalato. Esiste il trasferimento (vedi F) |
| 9 | Il database cresce senza limite | Risolto | Invariati compatti, file eliminati, dettagli rimossi dopo 90 giorni |
| 10 | Molte schede padre impediscono la conclusione | Risolto | Una scheda per passo, con salvataggio |
| 11 | Installazioni esistenti senza worker né istruzioni | Risolto | Procedura nel README e avviso dopo 5 minuti in coda |
| 12 | Una riga anomala blocca tutte le giacenze | Risolto | Righe scartate e contate, con soglia del 20 per cento |
| 13 | Configurazione fuori dal registro operazioni | Risolto | Trigger presenti. Il registro non contiene i token |

Tra i vecchi rilievi minori risultano corretti anche il filtro «Solo anomalie», le opzioni nascoste, gli SKU a due segmenti, l'ordinamento della paginazione, il caricamento a blocchi, la validazione dei campi, il doppio avvio, la suddivisione delle azioni in risorse e gran parte delle traduzioni.

## Priorità alta

### A. Uno SKU assente ferma tutte le giacenze automatiche

Se una sola variante di un prodotto manca dal file, o è esclusa da Camac con quantità diversa da zero, il prodotto diventa un avviso (`support/suppliers/preview.go:495-507`). L'avviso conta come anomalia (`preview.go:224-226`) e un lotto automatico si applica solo con zero anomalie (`preview.go:269`). L'intero lotto passa quindi in attesa di conferma.

Alla scadenza successiva il lotto in attesa viene annullato e sostituito (`support/suppliers/worker.go:149-154`). Se lo SKU manca ancora, il ciclo si ripete senza mai applicare nulla.

**Prova.** 9 prodotti con 18 varianti, una sola assente dal file. Tre lotti automatici consecutivi con quantità 30, 20 e 10 finiscono tutti in attesa. Tutte le giacenze restano a 40.

Le taglie ritirate restano normalmente nel centrale, quindi la condizione può essere permanente. Il README parla di conferma solo oltre il 20 per cento di azzeramenti, non per un singolo SKU assente.

Un effetto secondario: quando non resta nulla da applicare, lo stesso avviso chiude il lotto come parziale. La panoramica considera solo i lotti completati (`handlers/admin/suppliers/index.go:83`) e può segnalare un ritardo anche se le giacenze sono corrette.

**Correzione proposta.** Applicare in automatico gli SKU presenti e trattare gli assenti come segnalazioni che non bloccano. Chiedere conferma solo oltre una soglia.

**Verifica attesa.** Con uno SKU assente su 18, gli altri 17 vengono aggiornati e il lotto elenca quello mancante.

### B. Prodotti spariti o esauriti conservano la giacenza senza anomalia

Quando tutti gli SKU di un prodotto mancano dal file, il prodotto risulta «invariato» e non genera anomalie (`preview.go:492-494`). Lo stesso accade se tutte le varianti sono escluse da Camac ma il file riporta una quantità positiva (`preview.go:485`).

**Prova.**

- Prodotto con 40 pezzi, assente dal file. Il lotto automatico termina «completato, 0 anomalie» e la giacenza resta 40.
- Variante esclusa dal catalogo, con 12 pezzi nel centrale e 3 nel file. Resta a 12, sempre con 0 anomalie.

Il riepilogo indica «1 prodotti senza corrispondenze» e il filtro «Solo anomalie» mostra la riga, ma solo a chi apre il lotto. Il controllo manuale scatta oltre il 20 per cento dei prodotti. Il comportamento è opposto al caso A: manca una taglia e si ferma tutto, manca l'intero prodotto e non si ferma nulla.

Conservare la quantità è una scelta dichiarata nel README. Il rischio è vendere articoli che Camac non fornisce più.

**Correzione proposta.** Non lasciare mai nel centrale una quantità superiore a quella del file. Per gli SKU assenti da più lotti consecutivi proporre l'azzeramento. Nel frattempo contarli come segnalazioni visibili.

**Decisione richiesta.** Dopo quanti aggiornamenti senza dati una giacenza va azzerata.

## Priorità media

### C. Un listino parziale viene annullato dal successivo aggiornamento prezzi

I valori del listino diventano il riferimento solo se il lotto è `completed` (`support/suppliers/acquisition.go:138`). Un solo conflitto lo rende `partial` (`support/suppliers/apply.go:31-33`). I prezzi già applicati restano sui prodotti, ma il riferimento rimane quello vecchio.

Il conflitto è facile da provocare. Basta che la giacenza di un prodotto cambi fra anteprima e conferma, per esempio per una vendita (`apply.go:86`).

**Prova.** Listino con due prodotti. Dopo l'anteprima cambia la giacenza del secondo. Il primo passa da 2,44 € a 3,05 € e il lotto termina parziale. Un aggiornamento automatico dei prezzi riporta il primo a 2,44 €, con esito «completato, anomalie 0».

**Correzione proposta.** Rendere definitivi i valori dei prodotti applicati, nella stessa transazione. In alternativa, non considerare la giacenza nel controllo di conflitto dei lotti di prezzi.

### D. Il pannello nasconde il motivo degli errori

Ogni errore delle azioni produce lo stesso messaggio, «Check the supplier data and mappings.» tradotto (`handlers/admin/suppliers/store.go:80-82`). Vale per un'operazione già in corso, Camac non attivo, permessi mancanti, IVA non selezionata o errore del database.

L'errore originale non viene scritto nei log dal modulo. Il primo audit chiedeva di non mostrare errori interni, ma ora mancano anche le indicazioni utili.

**Correzione proposta.** Mostrare e tradurre gli errori previsti. Registrare nei log quelli imprevisti e mantenere per questi il messaggio generico.

### E. Un profilo non valido blocca tutte le pianificazioni

`Schedule` elabora un solo profilo per volta, quello con la scadenza più vecchia. Se il suo avvio fallisce, la transazione viene annullata e la scadenza non avanza (`support/suppliers/worker.go:126-145`). Al minuto successivo riprova lo stesso profilo e gli altri non vengono mai raggiunti.

**Prova.** Un profilo con un campo non più ammesso e uno valido, entrambi scaduti. Tre esecuzioni restituiscono «campo non valido» e non nasce alcun lotto.

Il pannello impedisce di salvare un profilo così. Il caso riguarda profili creati con regole precedenti, come può accadere ora che i campi sono controllati anche all'avvio.

**Correzione proposta.** Sospendere il profilo non valido, mostrare il motivo nel pannello e passare al successivo.

## Priorità bassa

### F. Trasferimento di un modello non collegato

Il marchio del prodotto centrale cambia solo se esiste un collegamento (`support/suppliers/direct.go:126-137`). Se il prodotto esiste ma non è collegato, per esempio perché importato da Koala, il trasferimento riesce ma il prodotto resta nel vecchio marchio.

**Prova.** Prodotto senza collegamento trasferito dal marchio 1 al 2. Nessun errore, il prodotto resta nel marchio 1. Per lettura del codice, le azioni dirette sul nuovo marchio non lo aggiorneranno.

**Correzione proposta.** Cercare il prodotto anche per modello, oppure segnalare che va collegato o spostato a mano.

### G. Rilievi minori

- **Registro operazioni rumoroso.** Ogni scadenza aggiorna `next_at` e crea un evento senza amministratore. Riprodotto: 5 scadenze, 5 eventi. Il registro è permanente e un profilo orario ne aggiunge circa 8.700 l'anno. Limitare il trigger alle colonne di configurazione.
- **Nomi tecnici nel registro.** `Operations.vue` non ha etichette per `suppliers`, `supplier_profiles`, `supplier_brands`, `supplier_links`, `supplier_products` e `supplier_runs`.
- **Lotti falliti non riprendibili.** Dopo i tentativi, o per una risposta troncata che non è considerata temporanea (`client.go:141`, `worker.go:64-66`), il catalogo riparte da zero.
- **Profilo disattivato in silenzio.** Se l'autore perde i permessi, la frequenza viene azzerata senza avviso (`worker.go:138-141`).
- **Anteprima annullata troppo presto.** Il vecchio lotto viene sostituito appena il nuovo entra in coda. Se il nuovo fallisce, si perde anche l'anteprima valida (`worker.go:149-154`).
- **Recupero Fruit of the Loom.** Il controllo di ambiguità cerca lo SKU senza `+` solo fra le varianti attive (`acquisition.go:262`). Se a catalogo esiste ma è etichettato esaurito e non è nel centrale, la sua quantità può finire sulla variante con `+`. Il codice marchio `379431` è fisso.
- **Rilettura del catalogo.** Ogni scheda padre recuperata rilegge e decodifica tutte le pagine del marchio (`acquisition.go:304-325`). Il costo cresce con pagine per schede mancanti.
- **Marchio completamente ritirato.** Un catalogo vuoto viene rifiutato, quindi «Disabilita outlet» non funziona in quel caso. È una protezione dichiarata nel README, ma manca un'alternativa nel pannello.
- **Ripristino restrittivo.** Una vendita successiva impedisce ancora di ripristinare il prodotto.
- **Componenti del pannello.** `Index.vue` ha 1.168 righe e ricrea campi e tabelle già disponibili nel progetto.

## Controlli positivi

- Le proposte di prezzi e giacenze sono separate dai valori confermati. Annullare un lotto non altera più i dati.
- Ogni profilo sostituisce solo i propri lotti in attesa. Quelli manuali restano.
- «Disabilita outlet» verifica l'assenza di ogni scheda sia in anteprima sia prima di applicare.
- I file caricati sono salvati e letti a blocchi.
- Un catalogo più vecchio non può sovrascriverne uno più recente.
- Restano validi i controlli del primo audit su cifratura dei token, host fissi, processo isolato, permessi e modifiche concorrenti.

## Verifiche eseguite

| Controllo | Esito |
| --- | --- |
| `go vet` sui pacchetti del modulo e sui test | Superato |
| Test di connettore e moduli | Superati |
| `go test ./tests/feature -run Supplier` | 6 superati, 1 saltato |
| `gofmt` sui pacchetti del modulo | Nessuna differenza |
| `npm run types:check` e `npm run check` | Superati |

Il test saltato è `TestSupplierLive`, che richiede credenziali Camac. Non sono stati eseguiti l'intera suite Go, prove nel browser, prove di carico, la migrazione 000162 su dati esistenti o controlli sullo staging. I tre commit riportano `[skip ci]`.

I test attuali non coprono uno SKU assente in un lotto automatico, un listino parziale seguito da un aggiornamento prezzi, un profilo non valido e il trasferimento senza collegamento.

## Ordine di intervento consigliato

1. Correggere A e B insieme, prima di attivare le giacenze automatiche.
2. Correggere C prima di usare i listini CSV insieme all'aggiornamento automatico dei prezzi.
3. Correggere D ed E, che rendono difficile capire perché un aggiornamento non parte.
4. Chiudere F e i rilievi minori.

Ogni correzione dei casi riprodotti dovrebbe partire da un test che fallisce sul codice attuale.
