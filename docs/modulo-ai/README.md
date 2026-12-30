# Modulo AI di RetePromo Go

## Configurazione multi-negozio

Il pacchetto opzionale **Assistente AI** (`ai-assistant`, versione 1.13.0) include il worker compilato con Laravel Go 0.7.0 e comunica su socket Unix per usare oMLX. Il modello scelto per ciascun negozio serve la ricerca, Remo e l’anteprima delle descrizioni. Il [laboratorio comparativo](collaudo.md) usa dati di prova separati.

### Configurazione dal centrale

1. Installare il pacchetto con una versione della base che conosca il modulo e la migrazione del registro. Attivarlo in **Moduli**. Il supervisore gestisce il processo dedicato. Il controllo di salute verifica il processo, mentre la connessione al modello viene provata al salvataggio.
2. In **Negozi → dettaglio del negozio locale o remoto → Gestisci moduli** assegnare **Assistente AI**. La riga compare quando il modulo è disponibile e assegnato. Il proprietario del centrale apre **Configura LLM**. Prima di salvare lo stato è **Da configurare**.
3. Selezionare **Qwen4 · 35B** (preselezionato) oppure **Mistral · 95B**, inserire la password del centrale e scegliere **Verifica e attiva**. La prova chiede al modello una conferma sintetica. Se fallisce, il modello precedente rimane invariato. La modifica viene registrata nella cronologia del dominio.
4. Scrivere pochi fatti sul prodotto e scegliere **Genera anteprima**. La risposta rimane nella pagina. Il server ricava il modello dalla configurazione salvata per quel dominio. Per cambiare modello ripetere la verifica. La rimozione dell'assegnazione cancella la scelta. La disattivazione globale blocca le chiamate.

### Remo in amministrazione · strumenti guidati

Aggiornare la base con le migrazioni fino alla 174 e il worker **1.13.0** su ogni nodo interessato. Se il modulo è attivo, aprire **Remo** nella barra superiore dell’amministrazione. Servono il permesso di lettura prodotti e una sessione personale. Le sessioni di assistenza aperte dal centrale non accedono alla cronologia del proprietario.

- Dal centrale e dai negozi, **Remo** apre gli strumenti in basso al centro. Si può usare anche **⌘ K** o **Ctrl K** da fuori dei campi di modifica. **Esc** minimizza il pannello e poi lo chiude. La ricerca libera del cliente in vetrina resta separata.
- Trascinare la maniglia in alto per spostare la finestra. Un doppio clic sulla maniglia o **Ricentra** ripristina la posizione iniziale. **Espandi** mostra più messaggi. **Minimizza** lascia visibile lo stato del lavoro. Fare clic su **Risultati pronti** per leggere la risposta. La pagina resta utilizzabile anche durante l’elaborazione.
- Le operazioni usano il gruppo scelto alla partenza. Un ricaricamento completo interrompe l’attesa. Per recuperare una risposta già salvata aprire **Conversazioni**. **Nuova conversazione** riporta al contesto della pagina corrente.
- Nel pannello centrale il proprietario può scegliere **Remo → Impostazioni → Modello amministrativo** anche prima di configurare la vetrina del catalogo. Senza modello ereditabile occorre sceglierne uno.
- Nel negozio occorrono assegnazione e modello verificato nel modulo AI. Le impostazioni del pannello valgono per quel negozio. Inizialmente Remo è abilitato e usa il modello del modulo. Il proprietario può disattivare il pannello o scegliere un altro modello locale. La coda, i limiti e il server di inferenza restano quelli del dominio.
- Nell’elenco prodotti, **Cerca in** usa tutti i risultati dei filtri attuali oppure le righe spuntate, se presenti. Scegliere **Prodotti della pagina corrente** per lavorare solo sulle righe mostrate, senza spuntarle. Cambiando pagina, Remo segue le nuove righe. Le anteprime già aperte conservano il gruppo di partenza. Sono disponibili anche il prodotto aperto, i risultati precedenti e l’intero catalogo.
- In **Catalogo → Colori**, [Completa colori mancanti](../guida-negozio.md#completare-i-colori-con-remo) cerca i colori usati senza campione o tutti quelli mancanti. Il worker **1.13.0** interroga il modello locale di Remo per gruppi di massimo otto nomi italiani e inglesi, con l’eventuale marchio selezionato e la stima HEX ricavata localmente dalla miniatura. Il modello non riceve foto né identificativi di catalogo. Il gestionale verifica ordine, numero delle risposte e formato dei codici, fino a tre HEX per colore. I valori già presenti nella palette hanno la precedenza. Solo una scelta esplicita associa un’immagine esistente.
- **Elabora in automatico** fissa gli ID del gruppo selezionato e richiede una sola conferma. La scheda aperta coordina i lotti da 50. Ogni lotto ricontrolla filtri, permessi e assenza di campioni prima della scrittura. Il modello segnala con `certain` le tinte univoche. Il coordinatore scarta le risposte dubbie, i duplicati, le stime da foto e le divergenze dalla stima del nome (numero di tinte diverso o scarto maggiore di 48 su un canale RGB). Per gli altri risultati rilascia una firma legata all’anteprima, al colore e agli HEX. Il server accetta in automatico solo proposte firmate o corrispondenze esatte con la palette e tiene separati i casi ambigui. Le anteprime per la revisione degli incerti vengono rinnovate alla lettura senza ripetere l’inferenza.
- Appena si apre Remo, i contatori mostrano quanti prodotti del gruppo sono senza codice stampa, categoria o immagine, in bozza o esauriti. Cambiando pagina, filtri o selezione i conteggi si aggiornano. Per gli esauriti si considerano solo le scorte gestite e, sui prodotti con opzioni, le varianti attive.
- Con **Cerca prodotti** scegliere marca, stato, categoria, codice stampa o anomalie. Il testo cerca nome, modello o SKU e, se selezionato, anche la descrizione. **Altri filtri** include tipologia, modello, prezzo, scorte e data di modifica. Il numero di risultati si aggiorna prima di premere **Mostra risultati**. **Azzera filtri** mantiene gli ID selezionati. Per ricominciare dall’intero catalogo scegliere **Tutto il catalogo** in alto.
- Con **Analizza catalogo**, **Verifica selezione** o **Verifica scheda** si salva un riepilogo del gruppo. Se ci sono prodotti senza categoria, il collegamento apre quel sottoinsieme. Nella scheda Remo può proporre prodotti correlati, della stessa categoria o marca. Dalle pagine categorie e codici stampa evidenzia l’abbinamento pertinente. In sola lettura **Mostra prodotti** apre i risultati senza modificare il catalogo.
- Nella lista ordini, chi può leggere gli ordini dispone dei pulsanti **Da evadere** e **Totale ordini**. Il primo considera gli ordini in attesa di spedizione o in preparazione. Il secondo comprende tutti gli ordini confermati. I totali lordi sono suddivisi per valuta ed escludono gli annullati. **Mostra ordini** apre l’elenco corrispondente. Questi riepiloghi vengono calcolati dal gestionale e rimangono fuori dalla cronologia prodotti.
- Conteggi e ricerca guidata usano il gestionale e non richiedono inferenza. Il modello verifica le istruzioni, controlla i dettagli visivi richiesti e interviene sulle altre righe incerte quando si sceglie **Analizza con AI locale**. L’apertura del pannello e il conteggio durante la compilazione non aggiungono messaggi. Ogni database conserva risultati e filtri per operatore. Il pannello mostra gli ultimi 100 scambi. **Apri elenco prodotti** riesegue i filtri sui dati correnti.

### Istruzioni personalizzate di Remo

Il titolare apre **Remo → Impostazioni → Istruzioni di Remo** oppure il collegamento nelle impostazioni dell’assistente AI. Serve una sessione personale. Il centrale e ciascun negozio conservano testi e versioni nel proprio database. Le istruzioni riguardano gli abbinamenti in amministrazione. La ricerca del cliente e i preventivi in vetrina restano separati.

1. Scegliere **Istruzioni generali**, **Abbinamento categorie** oppure **Abbinamento codici stampa**. Scrivere un’istruzione per riga, fino a 20 righe, 400 caratteri per riga e 4.000 in tutto per sezione. Usare **Riferimenti del catalogo** per inserire una sigla o un percorso completo, soprattutto se più categorie hanno lo stesso nome.
2. Scrivere per esempio «Lascia gli articoli in pelle da verificare a mano», «Assegna gli zaini alla categoria Viaggi» o «Per le polo e le felpe usa il codice A02», sostituendo le destinazioni con quelle del negozio. Si possono indicare fino a due categorie congiunte o un solo codice stampa. Specificare i termini che distinguono una variante, per esempio cotone o poliestere.
3. Con **Attiva al salvataggio** selezionato, premere **Verifica istruzioni**. Remo invia le righe al modello locale configurato, poi verifica termini e destinazioni nel catalogo corrente. Controllare i criteri riconosciuti, comprese alternative ed esclusioni. Riformulare le righe ambigue o troppo complesse. Per le condizioni visive controllare la voce **Da controllare in foto**. Le regole non supportano calcoli e percentuali esatte. Se il modello non risponde provare con meno righe. Il controllo non salva il testo.
4. **Prova istruzioni** confronta la classificazione standard con quella personalizzata su un massimo di 500 prodotti ancora senza abbinamento. Mostra fino a 20 esempi, dando precedenza a quelli interessati. Per provare un prodotto specifico cercarne il nome, il modello o lo SKU. Con le istruzioni generali si può scegliere il tipo di abbinamento da simulare.
5. Premere **Salva istruzioni** entro 30 minuti dalla verifica. Si salva solo la sezione aperta. Per sospenderla mantenendo il testo, togliere la spunta, verificare e salvare. **Storico versioni** mostra le ultime 20 versioni per sezione. **Ripristina in bozza** riporta il testo nell’editor e consente di verificarlo prima di salvarlo come nuova versione.

Le regole vengono riutilizzate localmente su nome, modello, marchio, descrizione, attributi e, per la stampa, categorie del prodotto. Quelle specifiche prevalgono sulle generali. In assenza di istruzioni pertinenti vale il comportamento standard. Un conflitto fra regole applicabili dello stesso livello, una destinazione modificata o la richiesta di controllo manuale lasciano la riga **Da verificare**. La matita permette la scelta manuale. Un nuovo parere AI non sostituisce questa verifica.

Nell’anteprima aprire **Istruzione del negozio** per leggere la riga pertinente. Gli operatori abilitati agli abbinamenti possono vedere queste righe, quindi evitare dati riservati. Il salvataggio di una versione invalida le anteprime aperte. Le assegnazioni già confermate restano valide e l’annullamento mantiene i controlli previsti. Soltanto **Conferma abbinamenti** scrive nel catalogo.

#### Istruzioni visive

Nel centrale e in ogni negozio con Assistente AI attivo, scegliere un modello locale multimodale. Per aggiungere una condizione fotografica basta scriverla nella sezione pertinente. Le istruzioni già salvate conservano i criteri originali. Per aggiungere il controllo delle foto a una vecchia regola, modificarla e ripetere **Verifica istruzioni**.

| Esempio | Come lo interpreta Remo |
| --- | --- |
| Per le polo in cotone usa il codice A02. | **Solo testo**. Cerca tipo e composizione nei dati della scheda. |
| Se in foto si vede un cappuccio, lascia da verificare. | **Solo foto**. Senza un filtro testuale, il controllo può riguardare tutto il gruppo. |
| Per le felpe con zip intera visibile in foto usa la categoria «Felpe con zip». | **Testo e foto**. Cerca le felpe, poi controlla la lunghezza della cerniera. |
| Per le polo con un taschino sul petto visibile in foto usa il codice A03. | **Testo e foto**. Verifica il taschino sulle polo che possono ricevere un codice stampa. |

Usare i percorsi e i codici di **Riferimenti del catalogo**. Per limitare il lavoro, indicare un tipo di prodotto o un marchio. Verificare sempre che il dettaglio riconosciuto mantenga le eventuali negazioni. Se una riga comprende troppe alternative, dividerla in condizioni semplici. Il dettaglio visivo può contenere fino a 160 caratteri. Più di 12 dettagli nuovi da controllare insieme sullo stesso prodotto richiedono una verifica manuale.

**Prova istruzioni** confronta i risultati testuali sui primi 500 articoli idonei. Per la parte fotografica elabora in sequenza il campione mostrato, fino a 20 articoli, con precedenza alle righe che richiedono foto. Per vedere un prodotto in particolare, cercarne il modello o lo SKU. **Interrompi verifica foto** conserva gli esiti visibili. **Riprendi verifica foto** continua le righe in attesa finché l’anteprima è valida.

**Abbina categorie** e **Abbina codici stampa** avviano automaticamente le verifiche fotografiche pertinenti, anche quando il criterio standard avrebbe già proposto un abbinamento. Tenere aperta la pagina. Si può ridurre Remo e interrompere l’analisi. Le proposte visive iniziano senza spunta. Controllare il dettaglio, la motivazione e la destinazione prima di selezionarle. **Apri prodotto e foto** apre la scheda in una nuova scheda del browser. Per una verifica interrotta usare **Analizza con AI locale** sulle righe rimaste in attesa.

- **Confermato** indica che le foto mostrano il dettaglio richiesto. Se due istruzioni dello stesso livello indicano destinazioni incompatibili, scegliere a mano.
- **Escluso** indica che le foto mostrano il contrario. Remo valuta le altre regole applicabili e infine la proposta standard.
- **Da verificare** indica che la foto manca, il particolare è nascosto, la scheda è discordante o l’analisi è incerta. In questi casi la regola visiva non autorizza alcuna assegnazione. Si può correggere la scheda o scegliere la destinazione con la matita.

Una foto può aiutare a distinguere una zip intera da una corta. Per materiale, misure esatte e compatibilità di stampa servono dati tecnici. La persona che indossa un capo non determina la categoria. Per i codici stampa restano necessari il configuratore, le opzioni e almeno una variante attiva.

**Dalla memoria** segnala una verifica precedente dello stesso dettaglio per quel prodotto. Anche la simulazione può registrare un’osservazione certa. Il database del singolo catalogo conserva il dettaglio, l’esito positivo o negativo, la motivazione, la data e un’impronta delle foto analizzate, del nome, della descrizione, degli attributi e del profilo del modello. La tabella `admin_remo_vision` non duplica le immagini. Modificare la destinazione mantenendo il medesimo dettaglio permette di riutilizzare l’osservazione anche fra categorie e stampa. Cambiare il dettaglio, le foto esaminate, i dati confrontati, il modello o la versione del worker richiede una nuova verifica. Gli esiti incerti non entrano in memoria. L’eliminazione del prodotto rimuove le sue osservazioni.

Il nodo invia al worker solo le condizioni ancora da controllare, i dati della scheda utili al confronto e fino a due foto locali autorizzate. Il catalogo applica le priorità e decide la destinazione. Una simulazione non produce conferme utilizzabili. Prima della conferma delle proposte visive il server ricontrolla le foto, il profilo e la validità dell’anteprima. Se sono cambiati, ripetere l’abbinamento.

### Remo in amministrazione · fase 2 · Abbinamento categorie

Il centrale lavora sul proprio catalogo. Ogni negozio usa i propri prodotti e il proprio albero delle categorie. L’operatore deve accedere con una sessione personale e avere i permessi di lettura e modifica multipla prodotti (`products.read` e `products.bulk`). Per analizzare anche le schede incerte aggiornare la base, il worker **1.7.0** e il ponte oMLX su OrbStack. La migrazione 170 conserva nella conversazione i riferimenti agli articoli esclusi e a quelli da analizzare.

1. Per limitare l’intervento, filtrare l’elenco, selezionare le righe o eseguire prima una ricerca guidata. Controllare **Cerca in** e il totale del gruppo prima di avviare l’abbinamento.
2. Scegliere **Abbina categorie**. L’anteprima considera fino a 500 schede alla volta, comprese le bozze. Esclude ogni prodotto che abbia già almeno una categoria.
3. Controllare i percorsi proposti e la motivazione. Per i casi **Da verificare** scegliere una categoria con la matita oppure richiedere un parere all’AI locale e selezionare le proposte da accettare. La matita permette anche di sostituire una proposta con una categoria scelta a mano. Si possono togliere singole spunte. La ricerca per nome, codice o categoria filtra la vista e conserva le selezioni nascoste. Usare **Deseleziona i prodotti nascosti** per limitare la conferma alle righe visibili. Controllare il totale in **Selezionati** prima di procedere.
4. Scegliere **Applica abbinamenti** e poi **Conferma abbinamenti**. Solo ora Remo scrive le righe selezionate e salva nella conversazione il riepilogo con il collegamento ai prodotti. Se nel frattempo cambia la revisione di una scheda selezionata o l’elenco delle categorie disponibili, l’intero lotto si ferma. Usare **Ricalcola proposte**.
5. Se necessario, scegliere **Annulla ultimo abbinamento** e confermare. L’annullamento è disponibile fino a 30 minuti nella stessa sessione, prima di aprire un’altra anteprima, cambiare conversazione o ricaricare la pagina. Richiede che i dati siano ancora invariati. Anche l’anteprima scade dopo 30 minuti. Per proseguire usare **Lotto successivo**. **Salta lotto senza applicare** lascia invariate tutte le righe mostrate.

La prima classificazione usa regole locali su nome, descrizione e attributi. Cerca categorie attive senza sottocategorie, con tutti i livelli superiori attivi. Per esempio, una maglietta unisex a manica corta può ricevere entrambe le categorie uomo e donna se sono disponibili. Un’indicazione incompleta o ambigua richiede una verifica. Questa prima analisi avviene senza chiamare il modello. L’abbinamento lascia invariati i codici stampa e la configurazione dei menu della vetrina.

#### Capire perché un prodotto è rimasto senza categoria

- In **Cerca prodotti** scegliere il marchio, per esempio Russell, poi **Categoria → Senza categoria** e **Mostra risultati**. Usare **Perché sono senza categoria?** sotto il risultato. Il menu presenta i marchi del catalogo corrente e i percorsi delle categorie anche quando i nomi si ripetono.
- Remo conta le schede senza categoria nel gruppo richiesto e ripete la verifica sull’albero e sugli esempi attuali. Raggruppa le motivazioni e distingue le proposte già disponibili per la conferma. Su cataloghi grandi spiega i primi 500 articoli e indica quando conviene restringere la ricerca.
- **Apri elenco prodotti** mostra le schede interessate. **Analizza con AI locale** apre l’anteprima sugli articoli dubbi della risposta, ricontrolla le schede ancora senza categoria e avvia l’analisi solo per quelle che richiedono ancora una verifica. Nessun risultato viene selezionato automaticamente in questa modalità.
- Dopo una conferma parziale, scegliere **Perché sono senza categoria?**. Il contesto **Esclusi dal lotto** identifica le righe non selezionate in quel lotto, anche dopo aver riaperto la conversazione. La risposta distingue i dati attuali dal conteggio registrato. Le operazioni precedenti alla migrazione 170 conservano solo i dati che erano già stati salvati.
- Chiudendo una semplice anteprima, gli articoli non selezionati restano richiamabili nella scheda corrente. Per azzerare il contesto usare **Nuova conversazione** e controllare **Cerca in**. Una richiesta di spiegazioni richiede la lettura prodotti. Per avviare l’analisi fotografica serve anche il permesso di modifica multipla.

#### Magliette e T-shirt

Quando il negozio distingue le linee uomo e donna, una T-shirt adulta di taglio standard, classico o regular può ricevere la proposta uomo. Hanno la precedenza un percorso generico adatto nel negozio, i suoi esempi e le indicazioni specifiche del modello. “Ladies” o “taglio femminile” orientano verso donna. Una vestibilità slim o sciancrata da sola richiede verifica. Remo tiene distinti i capi da bambino e gli articoli dichiarati unisex. Se la lunghezza della manica è incerta, si può chiedere al modello di verificarla sulle foto. La persona che indossa la maglietta non determina la categoria.

#### Analizza con AI locale

1. Aprire **Abbina categorie → Da verificare**. Il pulsante sulla riga analizza un solo articolo. Per categorie e codici stampa, **Prodotti per analisi** parte da **Tutti i rimanenti**. Scegliere 10, 25, 50, 100, 200 o 500 per limitare ogni avvio alle prime righe ancora da analizzare che corrispondono ai filtri dell’anteprima. **Analizza con AI locale** indica il numero effettivo di prodotti. Ad esempio, con 87 prodotti e limite 50, il primo avvio ne analizza 50 e il successivo 37. Le verifiche fotografiche automatiche delle istruzioni restano separate.
2. Si può ridurre Remo mentre lavora. Tenere aperta la pagina. Riducendo Remo o ricalcolando le proposte dello stesso lotto si conservano i filtri e il limite scelto. Il lotto successivo mantiene il limite e riparte senza filtri interni. Un nuovo abbinamento riparte da **Tutti i rimanenti**. **Interrompi analisi** conserva nella vista i risultati ricevuti. Per riprendere, tornare a **Da verificare** e usare di nuovo **Analizza con AI locale**. In caso di lotti grandi restringere il filtro, tenendo conto dei 30 minuti di validità dell’anteprima.
3. In **Esiti AI** verificare il percorso, la motivazione e il numero di foto. Se gli indizi non bastano, il prodotto resta da verificare. Si può riprovare o scegliere la categoria a mano. Le proposte AI partono senza spunta. La conferma include anche i prodotti selezionati fuori dal filtro corrente, indicati con un conteggio separato. Per limitare l’intervento alle sole proposte AI, togliere prima le altre spunte in **Selezionati**.

Remo usa il modello locale configurato per il catalogo corrente. Per le immagini scegliere un modello multimodale. Il collaudo con oMLX usa **Qwen4 · 35B**. Per ciascuna analisi il modello riceve nome, descrizione (fino a 4096 caratteri), attributi (fino a 2048 caratteri) e fino a due foto ridotte a 512 pixel sul lato maggiore. Remo cerca fra le prime otto immagini della scheda, della galleria e delle varianti attive. Usa la libreria locale e le immagini condivise autorizzate per quel prodotto. In assenza di foto leggibili compare **Solo testo**. Non vengono scaricate immagini da indirizzi esterni.

Il modello può suggerire una categoria finale attiva fra i percorsi del catalogo corrente. Quando disponibili, Remo include fino a due titoli di esempio per categoria, presi da articoli assegnati a una sola categoria di quel catalogo. Con alberi oltre 512 categorie finali o 48 KiB di percorsi, Remo dà priorità alle parole presenti nella scheda e segnala **Categorie preselezionate**. Il centrale e ciascun negozio mantengono alberi ed esempi indipendenti. L’analisi da sola non modifica i prodotti.

#### Se il negozio personalizza le categorie

L’albero iniziale è un punto di partenza. Ogni anteprima usa i nomi, i percorsi e gli esempi nel database corrente. Il negozio può cambiare ordine, livelli e denominazioni in autonomia. Per esempio, Remo può riconoscere una maglietta da donna a manica corta anche nel percorso **Per lei → Magliette → Maniche corte**. Se esistono due categorie **Diari**, la parola “viaggio” nel titolo aiuta a distinguere **Viaggio → Diari** da **Scuola → Diari**.

Con nomi di fantasia come **Linea Aurora**, assegnare alla categoria alcuni prodotti rappresentativi. Si può usare la matita nell’anteprima e confermare solo queste righe. Alla ricerca successiva Remo usa anche le schede già classificate in una sola categoria. Per contenere i tempi considera fino a 64 prodotti per categoria, partendo dagli ID prodotto più alti. Una variante dello stesso articolo può bastare. Per estendere il suggerimento a modelli diversi di una tipologia riconosciuta con caratteristiche specifiche servono almeno due esempi concordi. Le proposte basate su esempi sono indicate in elenco. In caso di conflitto o indizi insufficienti controllare le righe **Da verificare**. Le assegnazioni annullate smettono di fornire esempi.

Il riordino fra categorie sorelle e le modifiche al menu della vetrina non richiedono un ricalcolo. Spostamenti e rinomine conservano le associazioni esistenti tramite l’ID della categoria. Se cambia un percorso disponibile mentre si esamina un lotto, Remo blocca la conferma e richiede una nuova anteprima. Le categorie disattivate e quelle che acquisiscono sottocategorie escono dalle destinazioni proposte.

### Remo in amministrazione · fase 3 · Codici stampa

Il centrale e ciascun negozio hanno un catalogo di stampa indipendente. Per usare **Abbina codici stampa** servono Remo, il configuratore operativo e i permessi di lettura, modifica e modifica multipla prodotti. La verifica con l’AI locale richiede il worker **1.7.0** o successivo.

1. Scegliere prima il gruppo di prodotti con i filtri della pagina, la selezione o **Cerca prodotti**. Controllare **Cerca in**. In sola lettura o quando mancano codici utilizzabili, il pulsante mostra soltanto gli articoli interessati.
2. Premere **Abbina codici stampa**. Il lotto contiene fino a 500 prodotti senza codice, comprese le bozze. Per abbinare una scheda servono opzioni e almeno una variante attiva. I codici disponibili hanno almeno una combinazione con tecnica e posizione attive e prezzi per tutti gli scaglioni attivi.
3. Controllare le proposte filtrando per codice, nome o modello. Per applicare soltanto la selezione visibile usare **Deseleziona i prodotti nascosti**. La conferma riepiloga il totale per ciascun codice. Remo confronta la descrizione locale di ciascun codice con titolo, descrizione, attributi e categorie del prodotto. Per esempio, un negozio può usare un codice per “Polo e Felpe” e un altro può separarli. Le sigle e gli ID non determinano il significato. Con nomi di fantasia possono aiutare almeno due esempi concordi dello stesso catalogo. Remo considera fino a 64 assegnazioni recenti per codice in ordine di ID prodotto decrescente, fino a 2.048 in tutto, escludendo le schede con esclusioni di stampa.
4. In **Da verificare** usare la matita per scegliere un codice oppure **Analizza con AI locale** per confrontare la scheda e fino a due foto con i codici disponibili e gli eventuali esempi locali. Le proposte AI richiedono selezione esplicita. In assenza di un codice adatto lasciare la scheda deselezionata.
5. Con **Applica abbinamenti** controllare il numero di righe, comprese quelle selezionate fuori dal filtro visibile. **Conferma abbinamenti** assegna i codici con minimo di stampa 1 e senza esclusioni. Per minimi o esclusioni specifici usare la scheda prodotto. I prodotti già abbinati restano invariati. In caso di modifica alle schede selezionate, ai codici o ai prezzi disponibili, ricalcolare l’anteprima.
6. La conversazione conserva il riepilogo. **Esclusi dal lotto** permette di riprendere i prodotti lasciati senza codice. L’anteprima e, dopo la conferma, il comando **Annulla ultimo abbinamento** sono validi ciascuno per 30 minuti nella sessione corrente. L’annullamento si ferma se nel frattempo sono cambiate le schede, le assegnazioni, il minimo o le esclusioni.

### Ricerca AI nella vetrina

Nelle vetrine pubbliche l’unica funzione AI per i clienti è la ricerca in testata. In **Impostazioni → Aspetto → Ricerca AI** il proprietario può personalizzare il nome e il personaggio che compaiono nella barra. Sulla scheda prodotto si usa il configuratore classico, se disponibile.

Aprire **Cerca con Remo** o la lente con il simbolo AI sul telefono. Inserire un codice, un nome oppure una descrizione come «borracce blu disponibili». Dopo una ricerca interpretata, **Modifica la ricerca** riapre la frase originale. La ricerca ordinaria resta disponibile anche senza modulo AI o modello.

La vecchia impostazione `assistant_mode` viene ignorata anche se era impostata su `full`. La chat, le proposte conversazionali e la configurazione assistita sono escluse sia dall’interfaccia sia dalle richieste al server dei negozi. Gli operatori autorizzati conservano gli strumenti del catalogo centrale e di Remo in amministrazione.

Per verificare la demo con il catalogo locale, il personaggio Remo, oMLX e Chromium attivi, eseguire `node tests/remo-search-demo.mjs` con Playwright disponibile per Node. Il test apre la vetrina sulla porta 8000, controlla i filtri e apre la fornitura personalizzata per PRM-PC484. Verifica anche che il browser non carichi la chat.

Dalla preview 373 la disponibilità dipende dal modulo e dal modello del singolo negozio. Le vecchie liste `SHOPS_AI_SEARCH_DOMAINS` e `SHOPS_AI_ASSISTANT_DOMAINS` sono ignorate. Prima di aggiornare controllare quali negozi hanno già un modello e il modulo assegnato. I nuovi negozi partono senza modello.

Il proprietario del centrale apre **Impostazioni → Intelligenza artificiale** (`/admin/settings/ai`) per scegliere il modello del catalogo centrale e impostare i limiti delle richieste. Con **Verifica e attiva** conferma la modifica usando la propria password. Nella stessa pagina può provare una descrizione senza salvare il prodotto e aggiornare le statistiche del servizio. Le impostazioni dei singoli negozi restano nelle rispettive schede in **Negozi**.

Prima del primo salvataggio è possibile indicare il modello iniziale del servizio web con `SHOPS_CATALOG_AI_MODEL=qwen4-35b`. Senza questa variabile la scelta iniziale è vuota. La prima scelta salvata nel registro prevale sulla variabile anche dopo un riavvio. L’accesso al catalogo richiede una sessione operatore valida.

**Più VPS**. Installare e attivare il modulo sul nodo che ospita il negozio e predisporre su quel nodo il collegamento privato a oMLX. Il centrale invia il comando al nodo assegnato, che verifica il modello tramite il proprio worker. Il trasferimento completo conserva modello e versione. Le credenziali rimangono sul nodo. Verificare la disponibilità del modello sulla destinazione prima del trasferimento.

**Collaudo**. Con oMLX disponibile eseguire `NETWORK_TEST_OMLX=1 bash scripts/test-shop-network.sh` per provare assegnazione, ricerca, suggerimenti, blocco della chat pubblica, Remo in amministrazione, revoca e accesso operatore su un registro temporaneo. Eseguire `bash scripts/test-transfer.sh` per controllare il trasporto della configurazione e il rifiuto di riferimenti obsoleti.

La lente nell’intestazione cerca nell’intero negozio, senza ereditare i filtri della pagina precedente. Dopo tre caratteri e 280 ms di pausa mostra fino a cinque prodotti pubblici con immagine, nome, codice e prezzo del gruppo cliente. I suggerimenti usano il catalogo locale. Il controllo rapido all’invio e i suggerimenti condividono il limite di 90 richieste al minuto.

Con **✦ AI** attivo, premere **Cerca** o **Invio** per interpretare la richiesta.

- I codici modello e gli SKU esatti delle varianti attive hanno precedenza, anche quando contengono spazi. I riferimenti singoli con cifre restano letterali.
- Per una parola singola il negozio riusa l’esito dei suggerimenti o verifica il catalogo se si preme subito Invio. Prova prima il testo, poi i sinonimi locali e alcune correzioni ortografiche. Se manca un riscontro, chiede al modello un termine o un filtro del catalogo. Sulla demo provare `biro`, poi ripetere la ricerca.
- Per una frase come `magliette rosse Russell` il modello estrae i filtri. Se una categoria dedotta azzera i risultati, il negozio la rimuove solo se trova prodotti mantenendo marchio, colore e disponibilità. Le categorie nominate dal cliente restano applicate.

Dopo i riferimenti esatti, l’ordinamento privilegia il titolo esatto e i nomi che iniziano con il termine o una sua variante. Seguono le parole interne, le corrispondenze parziali e i richiami nella descrizione. Per esempio con `penne` le penne precedono portapenne e agende che le menzionano. Lo stesso ordine vale per suggerimenti e pagine successive. Il termine effettivo compare nel titolo e nell’indirizzo dei risultati. Paginazione e filtri laterali non interrogano il modello.

Il negozio applica CSRF e un limite di 12 ricerche POST al minuto per IP ospite. Il controllo GET di /ai-search ha una quota separata di 60 richieste al minuto per negozio e indirizzo IPv4 o prefisso IPv6 /64, prima delle interrogazioni al registro AI e al worker. Fornisce al centrale solo il vocabolario pubblico della ricerca. Il centrale seleziona il modello dal registro del dominio, controlla il modulo prima e dopo l’inferenza e conserva per cinque minuti al massimo 512 interpretazioni in memoria, separate per negozio, lingua, configurazione, versione e vocabolario. A cache piena sostituisce la risposta più vecchia. Il browser riceve filtri e nessuna credenziale. In caso di errore o timeout viene cercata la frase originale.

La ricerca seleziona fino a otto parole della richiesta, cerca i titoli pubblici pertinenti nella lingua del negozio (fino a dodici per parola) e completa il vocabolario con 64 articoli recenti. Per una parola singola senza riscontri nei titoli aggiunge fino a 48 termini iniziali frequenti nei nomi pubblici, così il modello può riconoscere anche famiglie assenti dagli ultimi arrivi. I nomi e le traduzioni sono letti dal catalogo corrente, senza copie da rigenerare. Il modello riceve fino a 100 termini, 50 categorie e 20 marchi nominati nella frase, entro 6000 byte complessivi di input JSON. Il filtro dei marchi considera tutti i marchi attivi. Questi limiti riguardano il vocabolario fornito al modello. Il catalogo applica i filtri su tutti i prodotti pubblici. Colore e disponibilità sono controlli distinti a livello prodotto. Prezzi, quantitativi e giacenza per singola combinazione richiedono ulteriori verifiche.

### Worker e verifica

Aggiornare insieme base, worker 1.13.0 e, per OrbStack, entrambe le estremità del ponte. Le richieste al worker includono l’identità dell’inferenza ricavata dal registro del nodo. Il catalogo ha l’identità riservata `@catalog`. In **Configura LLM** il centrale sceglie modello, alias locale, concorrenza, posti in coda, attesa e timeout. L’identità segue il negozio anche dopo un trasferimento. Le credenziali rimangono sul nodo.

Ogni negozio ha una coda separata. Il worker dà precedenza alle richieste della vetrina e alterna i negozi in attesa. I valori iniziali sono 2 richieste simultanee, 10 posti in coda, 5 secondi di attesa e 30 secondi di timeout. All’avvio il nodo prova in background i modelli assegnati e ripete il controllo dopo un riavvio del worker. Una prima ricerca può ancora arrivare durante il caricamento.

Il centrale può consultare per negozio richieste, attese, tempi, errori e token. I contatori sono in memoria sul worker, si azzerano al riavvio e non vengono trasferiti. Per impostazione iniziale un guasto del worker AI non blocca la disponibilità del centrale. Il modulo può essere reso obbligatorio per il controllo di disponibilità. Il cambio di piano continua a richiedere un pacchetto valido.

Con l’alias `local` le inferenze dei negozi condividono la capacità fisica di oMLX. Per dedicare anche un server a un negozio, predisporre un collegamento loopback privato sul nodo, quindi aggiungere nel file privato del modulo una voce `backends` indicizzata per alias. Ogni voce richiede `inference_id` uguale all’identità visualizzata dal centrale, `port` tra 1024 e 65535 diversa da 8200 e `api_key` del servizio. Predisporre lo stesso alias associato alla stessa identità sulla VPS di arrivo prima del trasferimento. Un alias mancante o di un altro negozio interrompe la richiesta senza ripiego sul servizio condiviso.

Il processo del modulo accetta esclusivamente Chat Completions su loopback. Il servizio predefinito è `http://127.0.0.1:8200/v1`. Usa il file privato `ai-assistant.settings.json` nella radice dei moduli oppure, se assente, `~/.omlx/settings.json` dell'utente che avvia il worker. Il formato richiesto è quello di oMLX con il campo `auth.api_key`. Permessi 0600. Nessuna chiave nel registro dei negozi o nel browser. Su una VM il loopback identifica la VM stessa. Prima dell'attivazione in OrbStack occorre un collegamento privato al servizio del Mac e una credenziale locale del worker. Non esporre la porta sulla rete pubblica.

### Collegamento privato della preview OrbStack

Il LaunchAgent utente `it.retepromo.preview.omlx` avvia con Python 3 la copia di [orbstack-omlx.py](../../scripts/orbstack-omlx.py) installata in `~/.local/share/retepromo-omlx/bridge.py`. Copiare anche [ai_models.json](../../internal/shopmodules/ai_models.json) accanto a `bridge.py` a ogni aggiornamento. Il file definisce i modelli autorizzati anche per base, worker, interfaccia e laboratorio. Il Mac deve avere una sessione utente attiva, OrbStack e oMLX avviati. Il processo apre un canale standard di input e output con `vps-node-1-centrale`. Nella VM ascolta solo su `127.0.0.1:8200` e genera al primo avvio una credenziale privata del worker. La chiave oMLX viene letta sul Mac a ogni chiamata. Per trasportare le foto il ponte accetta richieste fino a 1 MiB. Il ponte associa ogni risposta alla richiesta, annulla le connessioni scadute e gestisce fino a 16 richieste in parallelo, limitate ai due modelli previsti e senza streaming. Il laboratorio comparativo sulla 8211 è indipendente.

Con il worker 1.13.0 aggiornare anche il ponte e riavviare il LaunchAgent. I ponti precedenti rifiutano con HTTP 422 le richieste di Remo per i colori sopra 512 token prima di raggiungere oMLX. Il ponte mantiene questo limite per le risposte ordinarie. Per i formati strutturati di Remo ammette fino a 768 token per le tinte e la loro affidabilità (`colors`), 3.072 per interpretare le istruzioni (`rules`) e 2.432 per le osservazioni sulle foto (`observations`). Il worker chiede 128 token più 192 per ciascuna delle 1–12 condizioni visive. I limiti riguardano la risposta, non la lunghezza dei dati inviati.

Per il collaudo controllare che il worker e il ponte usino lo stesso elenco di modelli. Provare una regola in linguaggio naturale che richiede il modello e una foto con almeno tre condizioni nuove. Con tre condizioni il worker chiede 704 token. Verificare anche la ricerca in vetrina e l’isolamento tra centrale e negozio.

Per la diagnosi controllare sul Mac `launchctl print gui/$(id -u)/it.retepromo.preview.omlx` e nella VM `systemctl --user status retepromo-module-ai-assistant`. Dopo modifiche allo script aggiornare la copia installata e riavviare il LaunchAgent. Il controllo completo è **Genera anteprima** dal dettaglio negozio. Se oMLX è spento il worker può comunque risultare attivo.

Per la prova ripetibile senza modelli usare `go test -count=1 -run '^TestAIShopNetwork$' .` con Docker disponibile. La simulazione sostituisce il trasporto HTTP verso oMLX solo nel binario temporaneo del worker. Per il ponte eseguire `python3 -I tests/test_omlx_bridge.py`.

Dalla radice del progetto, per il test HTTP con un negozio temporaneo e oMLX già avviato sul Mac:

```sh
NETWORK_TEST_OMLX=1 bash scripts/test-shop-network.sh
```

Per costruire i pacchetti firmati con una chiave autorizzata usare `scripts/build-ai-assistant.sh 1.13.0 PERCORSO_CHIAVE DIRECTORY_OUTPUT all`. La compilazione non installa né attiva il modulo. La prova di firma usa chiavi temporanee separate dalla distribuzione.

Il resto del documento descrive il progetto esteso. API dedicate, provider cloud, crediti, lavorazioni in coda e integrazione nell'editor prodotto sono ancora da implementare. Il selettore locale non richiede al negoziante di configurare nulla.

## Un solo LLM attivo per dominio

Solo gli amministratori autorizzati del centrale configurano il collegamento LLM di ciascun negozio con modulo AI attivo. Un unico modello serve tutte le funzioni del dominio. Negozi diversi possono usare modelli diversi contemporaneamente. Il negoziante può indicare il provider desiderato e fornire una propria chiave, ma la configurazione resta al centrale.

| Dominio | Scelta di esempio | Chi gestisce il collegamento |
| --- | --- | --- |
| Centrale | Qwen4 locale tramite oMLX, alias `qwen4-35b` | Proprietario della piattaforma |
| Negozio demo | Qwen4 sullo stesso servizio oMLX tramite accesso condiviso autorizzato | Centrale, senza consegnare la chiave al negozio |
| Negozio A | Modello scelto dal negoziante con la propria API cloud | Centrale, con chiave dedicata ad A |
| Negozio B | Modello scelto dal negoziante su un proprio server compatibile e raggiungibile | Centrale, con collegamento dedicato a B |

Sono esempi di configurazione prevista. Non creano negozi né attivano connessioni. Il confronto sequenziale tra Qwen4 e Mistral rimane una prova isolata del [laboratorio](tool-calling.md), senza effetti sulla scelta operativa.

## Prima esperienza

Nel pannello del centrale l'operatore apre una scheda salvata, sceglie **Proponi descrizione e SEO**, lingua e tono. Vede i dati che saranno usati, il modello locale selezionato e il confronto tra originale e proposta. Può copiare singoli campi nel form, modificarli o scartarli. Salva con l'azione già esistente. Nessuna pubblicazione automatica. Seconda prova nello stesso editor di un negozio autorizzato.

In laboratorio tutta l'inferenza rimane sul Mac. Nessun credito esterno, chiave cloud o servizio internet necessario durante le prove con modelli già scaricati. Se il modello è spento, l'editor resta utilizzabile. La vendita, la ricerca ordinaria, il carrello e il checkout devono sempre funzionare senza AI.

## Confini e distribuzione

```mermaid
flowchart TD
  A[Pannello centrale o negozio] --> B[Applicazione del dominio]
  V[Vetrina futura] --> B
  B --> C[Permessi, dati minimi, bozze nel dominio]
  C --> D[Client autorizzato del modulo]
  D --> E[Coordinamento centrale di quote e richieste]
  E --> F[Modulo AI su socket privato]
  F --> L[Unico collegamento del dominio]
  L --> M[Modello scelto su servizio condiviso oppure API propria]
  C --> G[Catalogo, configuratore e checkout del dominio]
```

- **Base**. Riutilizzare il registro di [internal/shopmodules](../../internal/shopmodules/bundle.go) e il ciclo descritto in [Estendere i moduli](../architettura.md#estendere-i-moduli). Proposta di pacchetto firmato `ai-assistant`, capacità `ai-inference`, versione del contratto dati separata dal protocollo del pacchetto. Eseguibile in `modules/ai-assistant` con `--describe-module` e `serve`. Client in `services/`. Nessun secondo sistema di installazione.
- **Centrale**. Un solo coordinatore nel processo autorizzato gestisce assegnazioni, quote e registrazione consumi. Il modulo esegue le chiamate tramite l'SDK `go.laravel.com/ai` della [versione installata](../../go.mod). Riceve solo i dati della singola operazione. Nessun accesso diretto ai database dei negozi. Il centrale ha un proprio ambito di utilizzo distinto.
- **Negozio**. Il processo del dominio decide cosa è accessibile all'operatore, mantiene testi, cronologia e proposte nel proprio database e valida il risultato. Il browser non seleziona tenant, URL, credenziali, strumenti o modello arbitrario. Il server ricava l'identità dal contesto autenticato e il centrale verifica assegnazione e nodo attuali. Anche le richieste di stato e annullamento sono isolate.
- **Un nodo**. Collegamento privato autenticato su socket Unix. Esporre al negozio solo il canale autorizzato per quel dominio, mai il socket diretto del provider. Verificare avvio e isolamento in `shop_process.go`. Per più nodi estendere il trasporto privato seguendo [il catalogo remoto](../../services/catalog_node.go), con identità nodo e negozio verificate, scadenza, protezione dai replay e revoca dopo trasferimento. Nessuna porta di inferenza pubblica. Prima versione limitata al nodo locale.
- **Vincolo operativo**. Il worker non apre il registro esclusivo SaaS. Chiede al coordinatore una prenotazione e conserva nel proprio dominio solo gli identificativi delle operazioni. Centrale indisponibile → nuove richieste AI sospese, nessun accesso diretto alternativo al modello.

## Configurazione dei provider

### Centrale → Negozi → Configurazione del negozio → AI

La sezione **AI** compare nella configurazione del negozio selezionato solo quando il modulo è attivo e assegnato a quel negozio. Verificare anche sul server ruolo centrale, dominio e stato del modulo a ogni lettura, prova e modifica. Nessuna rotta di configurazione nel pannello del negoziante, nemmeno per chi possiede la chiave.

1. Mostrare lo stato e un solo selettore **LLM da utilizzare**, con provider e modello in ogni voce. Esempi: «oMLX · Qwen4 35B» e «oMLX · Mistral 95B». Elencare solo connessioni condivisibili e quelle dedicate al negozio corrente.
2. **Aggiungi collegamento dedicato** permette al centrale di inserire provider, endpoint compatibile, chiave del negozio e modello richiesto. Se il provider offre un elenco, consentire la scelta da elenco o l'inserimento manuale dell'identificativo.
3. **Verifica e attiva** prova autenticazione, modello e capacità con dati sintetici. Mostrare le funzioni disponibili e salvare la scelta solo per il negozio aperto. Registrare operatore, dominio, data e passaggio tra modelli, senza segreti.
4. Con modulo attivo e nessun LLM assegnato mostrare **Da configurare** al centrale e bloccare l'inferenza. Nessuna eredità automatica. Se il modulo viene disattivato, nascondere la sezione e revocare subito l'uso del collegamento anche per i job in coda. Alla riattivazione verificare la configurazione prima di riprendere.

Il laboratorio sul Mac rimane solo locale. Le connessioni esterne sono una predisposizione del modulo.

| Profilo proposto | Trasporto SDK | Credenziali e costi | Stato iniziale |
| --- | --- | --- | --- |
| Mac con Ollama | `ai.Ollama` | Servizio privato, capacità locale | Candidato alla prova |
| Mac con oMLX, MLX o llama.cpp | `ai.OpenAICompatible` | Endpoint privato controllato | Qwen4 per le prove locali |
| Server GPU privato | Protocollo verificato sul server | Canone infrastruttura o costo interno | Disabilitato |
| Cloud con API native | Provider SDK OpenAI, Anthropic o Gemini | Contratto centrale a consumo, prepagato o con quota inclusa | Disabilitato |
| Altri endpoint API | Compatibilità OpenAI da provare per modello | Abbonamento o consumo | Disabilitato |
| Chiave del negozio (BYOK) | API nativa o compatibile configurata dal centrale | Fatturazione del negoziante, segreto isolato per dominio | Disabilitato |

**Connessione gestita dal centrale**. Nome, ambiente, indirizzo autorizzato, protocollo, riferimento al segreto, titolare, regione, conservazione dati, usi consentiti, eventuale scadenza del contratto, timeout, concorrenza e stato dell'ultima prova. Tenere i segreti cifrati con chiave esterna al database e consentire sostituzione e revoca senza restituire il valore. Nessuna chiave nei job, nei log o nelle proprietà Inertia. Dopo il salvataggio mostrare solo lo stato della chiave. Una credenziale privata del negozio è utilizzabile solo nel suo dominio. Per URL personalizzati verificare protocollo HTTPS, certificato, indirizzi risolti e destinazione effettiva. Bloccare redirect, loopback, reti interne e servizi di metadati. I servizi privati come oMLX richiedono un canale dedicato configurato dall'infrastruttura. Il localhost del server SaaS non identifica il computer del negoziante.

**Scheda modello**. Identificativo effettivo, versione o digest, contesto, output massimo, lingue provate, modalità supportate e risultati per testo, JSON conforme allo schema, streaming, strumenti, immagini, audio ed embeddings con dimensione. Una funzionalità è disponibile solo dopo una prova riuscita sul profilo specifico. Un cambio di modello o protocollo invalida la verifica. Niente nomi commerciali o listini fissi nel codice.

**Esecuzione**. Risolvere il collegamento dal dominio autenticato. Per utilizzare una funzione occorrono modulo e funzione abilitati, permessi, dati autorizzati, capacità verificata del modello e quota disponibile. Se manca una capacità, indicare il motivo e lasciare disponibili le altre funzioni. Nessuna chiamata a un secondo modello per completare un passaggio. Anche immagini, audio e ricerca semantica restano sospesi se richiedono un altro modello.

**Cambio manuale**. Verificare il candidato prima della sostituzione. Se la verifica fallisce, conservare la configurazione precedente. Sospendere nuove richieste del dominio durante il passaggio, lasciare terminare quelle in corso e aggiornare atomicamente il riferimento attivo con la sua versione. Mettere in pausa le attività accodate con una versione precedente fino a conferma. Nessun invio di vecchie conversazioni a un nuovo provider senza autorizzazione. I collegamenti condivisi fanno riferimento a una versione precisa. Se il centrale passa a Mistral per i propri test, il demo resta su Qwen4 finché il suo collegamento non viene cambiato esplicitamente.

**Guasti e costi**. Se il modello è offline, la chiave è scaduta o il credito è esaurito, sospendere le richieste interessate e informare il centrale. Nessun passaggio automatico al centrale, a un'altra chiave o al cloud. Con API propria il fornitore fattura al negoziante. Tenere separati limiti applicativi e costi del servizio condiviso. Per il laboratorio bloccare ogni destinazione esterna, redirect e download automatico.

## Primo contratto applicativo

Operazione proposta `catalog.copy.v1`. I dati di controllo restano nell'applicazione. Il modello riceve solo il contenuto di `input` e le istruzioni versionate. La chiave idempotente vale per dominio, attore e operazione. Stessa chiave con dati diversi → conflitto.

```json
{
  "operation": "catalog.copy.v1",
  "request_id": "test-001",
  "product_id": 42,
  "revision": 7,
  "input": {
    "locale": "it",
    "tone": "professionale",
    "name": "Borraccia Alba",
    "facts": ["Acciaio inox", "Capacità 500 ml", "Colore blu"]
  }
}
```

Risposta attesa dal modello, in testo semplice con struttura chiusa.

```json
{
  "description": "Borraccia Alba in acciaio inox blu con capacità di 500 ml.",
  "seo_title": "Borraccia Alba blu da 500 ml",
  "seo_description": "Scopri Alba, la borraccia blu in acciaio inox da 500 ml.",
  "warnings": []
}
```

1. Richiedere il permesso di modifica prodotto e quello di generazione. Leggere la revisione salvata. Se la scheda contiene modifiche non salvate, avvisare prima della generazione. Escludere prezzi, margini, clienti, note interne e HTML attivo. Considerare i testi importati dati non attendibili. Nessuno strumento disponibile in questa operazione.
2. Richiedere solo fatti documentati. Dati mancanti o contraddittori vanno segnalati in `warnings`. Se mancano elementi sufficienti, restituire campi vuoti con avviso e bloccare l'applicazione. Vietare affermazioni su certificazioni, disponibilità e tecniche di stampa non fornite.
3. Decodificare senza accettare campi estranei. Validare tipo, lingua richiesta, lunghezze e formato secondo [i campi del catalogo](../../support/catalog/product_fields.go). Segnalare misure nuove o discordanti. Lo schema JSON da solo non garantisce la correttezza commerciale. Revisione umana obbligatoria.
4. Associare la proposta a prodotto, revisione, lingua, autore e impronta dei dati sorgente. Verificare nuovamente autorizzazioni e revisione prima di applicare. Preservare modifiche intervenute nel form e non sostituire contenuti formattati senza conferma. Usare [ProductForm](../../handlers/admin/products/products.go) e il normale salvataggio, incluse le traduzioni. Scartare proposte obsolete e consentire la rigenerazione.

## Pannelli e dati

| Superficie proposta | Azioni | Ambito |
| --- | --- | --- |
| Centrale → Moduli → AI | Installa, attiva, verifica servizio e worker, sospende | Pacchetto e stato tecnico |
| Centrale → AI → Connessioni e modelli | Verifica collegamento, prova capacità, sceglie il proprio LLM e gestisce gli accessi condivisi | Profili privati, cloud e locali |
| Centrale → Negozi → Configurazione del negozio → AI | Seleziona un LLM, verifica il collegamento, assegna funzioni e limiti | Singolo negozio, con valori iniziali dal [piano](../piano-abbonamenti.md) modificabili dal centrale |
| Centrale → AI → Consumi | Riepilogo per negozio, periodo, funzione e modello, anomalie, interruzione immediata | Metadati aggregati senza contenuti |
| Negozio → AI | Tono, lingue, utilizzo, operazioni e annullamento. Nessun controllo su modello o connessione | Solo il proprio dominio |
| Editor e futura vetrina | Azioni contestuali con anteprima, errori comprensibili e ritorno al flusso ordinario | Permessi dell'utente corrente |

Separare i permessi di amministrazione provider, assegnazione, lettura consumi, generazione, elaborazione massiva e approvazione. I ruoli della vetrina non accedono agli strumenti amministrativi. Nessuna modifica automatica ai prezzi dei piani esistenti.

| Archivio proposto | Contenuto e vincoli |
| --- | --- |
| Database applicativo centrale | Un solo riferimento attivo versionato per dominio, credenziali protette per titolare, capacità provate, regole versionate, budget e movimenti. Un solo movimento finale per richiesta e tentativo. Il registro di rete resta responsabile dell'assegnazione modulo. |
| Database del dominio | Operazioni, autore, revisione, lingua, stato, scadenza, proposta e versione del prompt. Unicità della chiave idempotente nel suo ambito. Eventuali conversazioni separate per utente e sessione. |
| Coda del dominio | Solo riferimenti opachi. Rileggere permessi e dati al momento dell'esecuzione. |
| Log e metriche | ID di correlazione, stato, tempi, modello, token, costo e codice errore. Escludere prompt, risposte integrali, immagini, segreti e dati personali dai log. |

Prima proposta di conservazione per il laboratorio: bozze fino a 24 ore, nessuna memoria conversazionale, pulizia dopo scadenza. Conservazione e trattamento in produzione da definire per classe di dato. Un dominio eliminato deve perdere accessi, credenziali, code, bozze e indici dedicati. Dopo un ripristino riconciliare le operazioni con il centrale prima di riprendere.

## Quote, costi e continuità

Distinguere tre misure nei report. Il costo fatturato dal provider, il consumo tecnico e gli eventuali crediti commerciali del negozio sono grandezze diverse. Per il Mac registrare tempi e token senza attribuire una tariffa API. I limiti locali proteggono RAM, capacità e tempi di attesa.

- **Preventivo**. Per ogni profilo definire finestre e fuso di rinnovo, richieste, token in ingresso e uscita, simultaneità, prezzo unitario con valuta e validità, eventuali limiti condivisi tra modelli. Distinguere abbonamento senza extra, quota con eccedenze, prepagato, consumo e capacità privata. Annotare stime e valori effettivi separatamente. Niente addebiti presunti quando manca il dato.
- **Prenotazione**. Controllare atomicamente plafond globale, profilo, dominio e funzione prima di inviare. Riservare il limite superiore con input, output massimo e possibili passaggi. Per un tetto monetario rigido, se il massimo non è determinabile bloccare la chiamata. Usare unità monetarie intere di precisione sufficiente. Al termine riconciliare il consumo e liberare il residuo. Se il provider non conferma l'esito, mantenere la riserva in verifica.
- **Esaurimento**. Nessuna ricarica automatica o eccedenza predefinita. Mostrare insieme motivo, prossima disponibilità e possibilità di annullare. Limiti anche per sessione e utente in vetrina. Per chiamate multiple fissare tempo totale, passi, token e costo massimo.
- **Coda**. Avviare il worker dedicato all'attivazione, verificarne la salute e fermarlo alla disattivazione sicura. Registrare i job in `jobs.All` tramite il bootstrap esistente. Separare richieste interattive e lotti, dare precedenza alle prime e ripartire i turni fra negozi. Prima prova con una sola inferenza simultanea sul Mac. Ogni articolo di un lotto ha esito e chiave propri.
- **Errori**. Stati proposti: in attesa, prenotata, in esecuzione, proposta pronta, fallita, da riconciliare, annullata, scaduta. Su rifiuto temporaneo certo rispettare l'attesa indicata e limitare i tentativi. Dopo timeout con esito incerto non ripetere alla cieca. Rifiutare risposte tardive di operazioni annullate, scadute o non più autorizzate. Un'uscita invalida può avere consumato token.
- **Disattivazione**. Bloccare nuovi invii, fermare i lotti, annullare ciò che è ancora in coda, riconciliare richieste partite e poi consentire rimozione o trasferimento. Prevedere spegnimento globale, per profilo e per negozio. Riattivare senza ripetere attività già completate.

## Estensioni previste

Ogni riga è una funzione assegnabile separatamente. La disponibilità dipende dalle prove sul modello. La prima implementazione richiede solo testo e risposta strutturata.

| Funzione | Dati e integrazione | Regola operativa |
| --- | --- | --- |
| Testi, SEO, traduzioni e attributi | Catalogo e lingue attive | Proposte per campo e lingua. Rielaborare solo le fonti cambiate. |
| Arricchimento massivo | Importazione Koala esclusivamente centrale, lotti su catalogo locale per i negozi | Avvio separato dall'import. Un guasto AI non blocca la sincronizzazione. |
| Ricerca semantica | Embeddings centrali per contenuti condivisi autorizzati, indice separato per modifiche locali | Conservare la ricerca esatta per codice. Filtrare nel dominio prima del recupero e ricontrollare visibilità. Versionare modello, dimensione e lingua, ricostruire prima di cambiare indice. |
| Assistenza al gestionale | Guide versionate per moduli attivi, diagnostica e report autorizzati | Citare le pagine usate. Interrogazioni predefinite, nessun SQL generato. |
| Richieste commerciali e preventivi | Testo o trascrizione → quantità, varianti, posizioni, dati mancanti → [bozza ordine](../../handlers/admin/orderdraftconfigurations/configurations.go) | Chiedere chiarimenti su ambiguità. Validare con il configuratore se attivo, chiedere conferma prima di salvare. |
| Grafica e voce | Analisi logo, proposte visive, generazione immagini, trascrizione e sintesi se supportate dallo stesso modello | Allegati privati, convalida tipo e dimensione, autorizzazione alla destinazione. Controlli tecnici file indipendenti dall'AI. |

Per gli agenti futuri, eseguire gli strumenti nel dominio di origine con argomenti tipizzati e permessi ricontrollati a ogni passo. Il modello non ottiene accesso generico a rete, database o file. Le risposte progressive sono anteprime. Ogni azione di scrittura richiede conferma legata ai dati e alla revisione mostrati.

## Ordine di lavoro proposto

1. **Laboratorio**. Implementare una prova Go isolata con SDK e casi ripetibili. [Misurare i candidati locali](collaudo.md) prima di scegliere un modello. Nessun aggiornamento della 8000 richiesto per questa prova.
2. **Pacchetto e centrale**. Registro, build firmata, socket, autorizzazioni, profilo locale, limiti tecnici, contabilizzazione e worker. Verificare installazione, sospensione e rimozione con negozio operativo.
3. **Prima funzione**. Proposta editor nel centrale, poi assegnazione a un negozio di prova. Verificare isolamento tra due domini con lo stesso ID prodotto, anteprima, salvataggio e conflitto di revisione.
4. **Estensioni indipendenti**. Scegliere dopo i risultati tra traduzioni, lotti, ricerca, assistenza e preventivi. Per più nodi provare revoca e trasferimento prima dell'attivazione remota.
5. **Cloud facoltativo**. Verificare condizioni SaaS e automazione per lo specifico contratto, dati autorizzati, area di trattamento, cancellazione e tetti di spesa. Provare prima con risposte simulate, poi con consenso esplicito all'attivazione esterna. Nessun abbonamento scelto in questa fase.

## Archivio delle prove dell’assistente conversazionale

Queste note documentano il prototipo e le verifiche svolte prima del ritiro della chat dalle vetrine pubbliche. Per il funzionamento attuale consultare [Ricerca AI nella vetrina](#ricerca-ai-nella-vetrina).

Il catalogo centrale riservato agli operatori mantiene la possibilità di cercare, selezionare varianti e confrontare preventivi con il modello configurato e i moduli AI e configuratore attivi. La ricerca nella barra superiore funziona anche senza configuratore.

### Prima della scelta

Il cliente può partire dall’occasione, dai destinatari o da un’esigenza. Per esempio, «Consigliami dei gadget da regalare con il mio logo». Remo suggerisce famiglie di prodotto presenti in negozio e può fare una domanda mirata. Il cliente può correggere la quantità, escludere un articolo o chiedere un riepilogo.

La finestra di Remo mantiene il nome e il personaggio scelti dal negozio. Alcuni suggerimenti iniziali dipendono dalle categorie visibili. Su desktop si può espandere la finestra e leggere la chat accanto alle schede. Su smartphone la conversazione e i prodotti scorrono insieme e il campo di scrittura resta accessibile.

1. **Modifica le preferenze** nella barra sopra le proposte. Per un importo o una quantità libera Remo prepara un messaggio modificabile. Controlla la cifra e invia. I limiti al pezzo e complessivo possono coesistere. Per eliminarli entrambi scegli **Rimuovi il budget**.
2. **Confronta tutti** oppure seleziona due schede con **Confronta**. Puoi anche scrivere «Confronta la prima e la terza». La domanda «Perché la seconda?» si riferisce alla seconda scheda del confronto visibile. **Tutte le proposte** ripristina la selezione completa.
3. **Mostrami alternative** richiede altri modelli con gli stessi criteri. **Prime proposte** ripete il controllo iniziale. Se le alternative finiscono, le ultime schede rimangono consultabili. **Prepara preventivo** apre il prodotto con la variante e le preferenze da verificare.

Il modello locale interpreta la richiesta e propone famiglie. Il negozio verifica prodotti e prezzi. Le motivazioni sulle schede usano regole basate sulla famiglia, sulle caratteristiche descritte e sull’occasione. Il confronto usa solo le offerte visibili, mostra l’eventuale parità e calcola il margine sulla proposta meno costosa con i totali esatti. Il browser attende i dati verificati prima di mostrare gli importi. Vedi il [collaudo della terza fase](catalogo-reale.md#terza-fase).

Il negozio verifica fino a tre proposte. Ogni scheda mostra modello, variante, quantità, gestione della giacenza, totale imponibile e IVA inclusa, costo medio e, per il logo, lavorazione, posizione e costo di stampa con impianto. A parità di quantità evidenzia il totale più basso tra quelli mostrati e la differenza dal più alto. Il cliente sceglie una scheda e controlla i dettagli nel configuratore. Le stime non prenotano merce e non confermano consegne.

Senza quantità né budget, il negozio mostra esempi da 100 pezzi adattati a minimi, confezioni e disponibilità. Il preventivo non eredita la quantità di esempio. Se la quantità richiesta è incompatibile con le confezioni, il cliente può confermare un nuovo controllo con il numero di pezzi suggerito.

### Quanti pezzi posso acquistare?

«Con 500 euro quante borracce con il mio logo posso regalare ai clienti?» Con un budget complessivo e senza quantità fissa, Remo calcola quanti pezzi si possono acquistare per ciascun modello e tecnica proposti. Tiene conto di disponibilità, quantità già nel carrello, minimi, confezioni, sconti, scaglioni di stampa e impianto. Ogni stima riguarda una sola variante. È possibile chiedere alternative per vedere altri modelli.

- **Quantità massima** permette di passare da un numero di pezzi preciso al calcolo sul budget. Una quantità esplicita resta fissa finché il cliente non chiede di cambiarla.
- **Budget**. Specificare «in tutto» e, se serve, «al pezzo». Con il solo tetto unitario Remo chiede la quantità o, per calcolare il massimo, la spesa complessiva. Il controllo comprende l’IVA salvo richiesta esplicita di IVA esclusa. Trasporto e lavorazioni aggiuntive si calcolano a parte.
- **Confronta le tecniche di stampa** mostra fino a tre opzioni compatibili. Selezionandone una si aggiornano quantità, variante, importi e margine sul budget. Con quantità diverse il confronto evidenzia quanti pezzi in più si possono ottenere e spiega le caratteristiche utili per l’occasione.
- **Prepara preventivo** trasferisce la scelta alla scheda prodotto. Il configuratore ricalcola i prezzi e Remo avvisa se una modifica supera i limiti impostati. Occorre ancora verificare il preventivo e confermare la fornitura.

Il [collaudo della quarta fase](catalogo-reale.md#quarta-fase) riporta i risultati con i modelli locali e i riscontri sul negozio demo.

### Come funziona il dialogo

Il dialogo richiede sia la base aggiornata sia il worker **1.11.0**. Il browser invia al percorso `POST /assistant/conversation` il messaggio (massimo 500 caratteri), la lingua e fino a otto scambi con il modello. Conserva il primo e i sette più recenti. **Ricomincia** o il ricaricamento azzerano la conversazione. Le risposte alle domande frequenti e le operazioni locali sulla griglia rimangono fuori dalla memoria del modello.

Il negozio aggiunge al messaggio fino a 128 famiglie pubbliche. Il coordinatore usa il modello configurato e ricontrolla l’accesso prima di inviare la risposta. I dialoghi saltano la cache della ricerca. Il worker riprova una volta se la risposta supera i limiti o introduce nuove cifre. Se il secondo testo è inutilizzabile ma la sola famiglia proposta e i filtri sono validi, può sostituirlo con una frase neutra in italiano. Il worker 1.10.0 conserva il dialogo senza proposte verificate. Per versioni precedenti la base restituisce HTTP 501 e il widget può usare la ricerca ordinaria fino a 120 caratteri.

`POST /assistant/recommendations` verifica le famiglie suggerite, rilegge i requisiti dai messaggi del cliente e calcola le proposte nel negozio. Entrambi i percorsi hanno un limite di 12 richieste al minuto ciascuno. I prezzi provengono dal negozio e dal configuratore. La conversazione e i risultati personali non vengono memorizzati nella cache condivisa.

### Dalla scelta al preventivo

1. **Prodotto**. Per una richiesta precisa il widget può usare la ricerca IA anche per marca, colore e taglia. Rimuove i riferimenti generici al logo dalla frase di ricerca e conserva la preferenza di stampa separatamente. Il cliente può scegliere una scheda, scrivere il codice o indicarne la posizione. La ricerca ordinaria, ad esempio per codice, conserva la griglia da sei articoli per pagina.
2. **Fornitura e quantità**. La scelta chiude il modal e apre la scheda prodotto. Per gli articoli con varianti configurabili, Remo e il configuratore classico occupano lo stesso spazio sotto le informazioni prodotto, con un selettore comune. Su desktop Remo mostra la conversazione a sinistra, le scelte al centro e il riepilogo a destra. Se è disponibile un codice stampa, Remo chiede se la fornitura è neutra o personalizzata, salvo preferenza già espressa. In assenza di stampa propone solo la merce neutra. Il riepilogo aggiorna il costo della merce al variare delle quantità e attende la scelta della personalizzazione per mostrare il totale della fornitura stampata. Chiede poi colore e ripartizione. Le quantità possono essere inserite per variante o con messaggi come «50 M e 50 L». Le disponibilità tengono conto del carrello, dei minimi e delle confezioni.
3. **Stampa**. Per la merce neutra si passa al preventivo. Per la merce personalizzata si scelgono una tecnica e una posizione tra le combinazioni offerte dal configuratore per la quantità. Se il cliente ha già indicato una combinazione riconosciuta viene proposta per verifica. L’impianto è già incluso nell’importo dell’offerta di stampa.
4. **Preventivo**. Il configuratore usa il gruppo cliente e il paese predefinito. Il confronto richiede una nuova quotazione alle medesime condizioni di stampa, con quantità proporzionali intere e valide. Il confronto è indicativo per la quantità alternativa. Il pulsante di acquisto indica sempre la quantità principale. La spedizione è esclusa.
5. **Stampe e carrello**. Con una prima combinazione selezionata, usare **Aggiungi personalizzazione** per scegliere una posizione ancora libera o scrivere «Aggiungi serigrafia a un colore sul retro». Per ciascuna posizione il negozio decide se richiedere o consentire il caricamento di un file. Sono supportati PDF, PNG e JPEG, fino a 10 MB per file e 25 MB complessivi. Il configuratore verifica nuovamente il prezzo prima di abilitare l’aggiunta al carrello. Solo il pulsante esplicito invia i dati e gli allegati al negozio. Nessun ordine viene confermato da Remo.

**Assistito da Remo** e **Configuratore classico** condividono fornitura, colore, quantità per variante, tecnica, posizione e formato. Il cambio di modalità ricalcola i prezzi attraverso il negozio. Si può anche partire dal configuratore classico nella scheda prodotto. Le posizioni aggiuntive sono incluse nel totale di Remo e si modificano in entrambe le modalità. Gli allegati delle combinazioni attive sono condivisi in memoria finché la scheda prodotto resta montata e non vengono inviati al modello. **Altri modelli** riapre i risultati di una ricerca. **Riprendi preventivo** recupera le scelte in memoria e permette di ricalcolare i prezzi. Una nuova ricerca azzera queste bozze.

La scheda del browser conserva filtri e scelte in sessionStorage. Alla riapertura dopo un caricamento si rileggono catalogo e varianti. Messaggi e preventivi restano solo in memoria. Il modello configurato interpreta le richieste libere. La guida di Remo, i riferimenti alle schede, le taglie e le preferenze di stampa usano anche regole locali. Per la sola ricerca IA il client riprova una volta in caso di HTTP 503. Nella ricerca iniziale rimuove al secondo tentativo formule introduttive come «Cerco» e «Vorrei», conservando i vincoli della richiesta.

### Prove della conversazione

La [prima prova con oMLX](conversazioni.md) ha misurato 50 conversazioni commerciali per modello. La [prova sul catalogo reale](catalogo-reale.md) verifica le proposte, le varianti e i prezzi con il configuratore. I messaggi di prova sono sintetici.

### Verifica storica sulla demo

Cercare «Cerco 100 magliette bianche Russell», scegliere Adulto e poi CMC-JEZT180. Rispondere «personalizzato», indicare 50 M e 50 L, scegliere serigrafia a un colore lato cuore e confrontare con 200 pezzi. Ripetere senza stampa. Con 101 pezzi verificare il blocco della ripartizione non intera. Le assegnazioni di prova A1–A4 riguardano il solo database demo.

`node --test tests/remo.test.mjs` controlla queste regole anche senza modello. Il test isolato `NETWORK_TEST_OMLX=1 bash scripts/test-shop-network.sh` verifica l’interpretazione, il catalogo e la revoca dell’accesso.
