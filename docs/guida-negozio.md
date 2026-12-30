# Guida del negozio

Il pannello di ogni negozio gestisce il proprio catalogo, prezzi, clienti e
ordini. Il proprietario del centrale assegna i moduli dal pannello **Negozi**.
Per creare o consegnare un negozio, consulta la [guida SaaS](negozi.md).

## Filtri del pannello

Nel centrale e nei negozi puoi impostare più criteri e poi premere **Applica**
o **Invio** per aggiornare l’elenco. Con JavaScript, **Applica** si attiva
quando i criteri cambiano. Durante la ricerca mostra **Aggiornamento…**.
**Azzera** ripristina i filtri predefiniti. Le intestazioni ordinabili, la
paginazione e il numero di righe per pagina agiscono subito sui risultati
confermati. I filtri sugli elenchi già caricati, come quello dei negozi,
aggiornano la vista mentre scrivi.

## Catalogo e scheda prodotto

- In **Catalogo → Prodotti**, usa le schede **Opzioni** e **Varianti** per
  scegliere gli assi del prodotto e gestire le combinazioni, gli SKU, le
  fotografie, i prezzi e le giacenze. La scheda **Prezzo e disponibilità**
  riunisce classe fiscale, prezzo, quantità minima e multiplo di acquisto.
- Se il configuratore è attivo, assegna il codice di stampa nella stessa
  scheda e seleziona gli incroci tra posizione e tecnica da escludere per
  quel prodotto. I listini e le relative anagrafiche si gestiscono da
  **Personalizzazioni**. Vedi la [guida al configuratore](configuratore.md).
- Nella vetrina i filtri rimangono a lato nel layout desktop e si possono
  aprire o chiudere su mobile. Con JavaScript la ricerca si aggiorna durante
  la digitazione e i filtri si applicano alla selezione. Con il form HTML si
  usa **Filtra**. Le pagine delle categorie mostrano i riquadri delle proprie
  sottocategorie.
- La scheda mostra le foto e i nomi dei colori quando disponibili. Giacenza
  per variante, minimo e multiplo determinano le quantità acquistabili.
  Acquisto diretto, configuratore e carrello controllano le quantità al
  salvataggio. In caso di errore il cliente può correggere il valore immesso.

### Completare i colori con Remo

In **Catalogo → Colori**, scegli la palette generale o un marchio e applica
l’eventuale ricerca. Apri **Remo · Completa colori**. Servono Remo attivo
e i permessi di lettura, modifica e modifica massiva dei prodotti.

- **Colori utilizzati** è la scelta iniziale. Cerca i colori delle varianti
  attive che in vetrina non hanno un campione generale o del marchio.
- **Tutti i mancanti** cerca tutti i valori senza campione generale, inclusi
  quelli ancora inutilizzati o coperti solo da un marchio. Con un marchio
  selezionato, considera le sue varianti anche inattive e rispetta la palette
  generale. In entrambi i casi i campioni disattivati restano invariati.

Per completare l’intero gruppo scegli **Elabora in automatico**. Controlla la
palette, la ricerca e il totale. Con **Avvia e salva gli HEX affidabili** autorizzi
una sola volta la pubblicazione dei campioni per quel gruppo. Per esempio,
1.082 colori passano in 22 lotti senza altre conferme. Remo riusa i campioni
univoci della palette e chiede all’AI locale di valutare le altre tinte.
I codici proposti sono approssimazioni per la vetrina.

Lascia aperta la scheda. **Pausa** si ferma dopo il lotto in corso. **Riprendi**
continua dall’ultimo lotto completato. Se chiudi la pagina, i salvataggi restano
attivi e una nuova ricerca trova i colori ancora mancanti. I colori aggiunti
dopo l’avvio restano fuori dall’elaborazione.

Alla fine **Verifica incerti** mostra solo i casi da controllare, senza spunte
iniziali. Fra questi ci sono le stime da foto, le fantasie, i nomi ambigui e
le proposte discordanti. In automatico Remo salva esclusivamente codici HEX.

Per procedere a mano, Remo mostra fino a 50 colori per lotto. Preseleziona le corrispondenze con la
palette e avvia l’AI locale sui nomi restanti, escluse le fantasie riconosciute.
Il contatore indica quanti nomi ha analizzato nel lotto. Puoi interrompere
l’analisi e riprenderla con **Riprova con AI**. Se il modello non risponde
restano disponibili le stime dal nome o dalla foto della variante.

Verifica i codici proposti, soprattutto se la foto ha luci o sfondi colorati.
**Seleziona proposte** include le stime AI e dal nome. Le stime dalla foto
richiedono una spunta individuale. Con **Modifica** puoi correggere fino a
tre esadecimali. Per una fantasia puoi scegliere un’immagine dalla libreria
o una foto della variante se hai accesso ai media. Remo non genera immagini.

Controlla i colori spuntati con **Rivedi selezione**. **Conferma e applica**
salva i campioni e li attiva in vetrina. Se nel frattempo qualcuno ha già
impostato uno dei colori selezionati, ripeti la ricerca. Dopo la conferma
Remo passa al lotto successivo se disponibile.

### Come far controllare le foto a Remo

Se il negozio ha il modulo Assistente AI, il titolare può aprire **Remo → Impostazioni → Istruzioni di Remo**. Scegli **Abbinamento categorie** oppure **Abbinamento codici stampa**. Scrivi una riga per criterio, usando il nome o il codice esatto del negozio.

Per esempio, «Per le polo con un taschino sul petto visibile in foto usa il codice A03». Sostituisci A03 con un codice del negozio. Con **Verifica istruzioni** controlla che Remo abbia distinto le polo dal particolare da cercare nelle foto. Con **Prova istruzioni** confronta la proposta standard con la tua su un campione di prodotti. Puoi interrompere e riprendere la verifica delle foto.

Salva la regola e apri l’abbinamento da Remo. Leggi la motivazione e controlla le foto dalla scheda prodotto. **Dalla memoria** indica un dettaglio già verificato per quel prodotto. Un taschino nascosto non dimostra che la polo ne sia priva. Se l’immagine è insufficiente, verifica a mano. Solo **Conferma abbinamenti** modifica il catalogo.

Consulta gli [esempi e i limiti delle istruzioni visive](modulo-ai/README.md#istruzioni-visive).

## SEO e indicizzazione

In **Marketing → SEO** scegli Prodotti, Categorie o Marchi e la lingua. Premi **Apri** con lo slug vuoto per impostare il modello generale. Per una singola pagina inserisci solo lo slug, ad esempio `borse`, e premi **Apri**. Il titolo e la descrizione si possono personalizzare separatamente. Per ogni campo viene usato prima il testo della scheda prodotto nella lingua richiesta, poi la personalizzazione per slug e infine il modello della stessa lingua. Solo se il campo resta vuoto viene usata l’eventuale traduzione di riserva. Il registro Operazioni riporta autore, tipo di pagina, lingua e identificativo della destinazione (0 per il modello generale). Per tornare al valore ereditato svuota il campo e salva.

Usa `{nome}` e `{negozio}` in tutte le sezioni, `{prodotto}` e `{marchio}` nei prodotti, `{categoria}` nelle categorie e `{marchio}` nei marchi. Un esempio per il titolo è **{prodotto} personalizzato – {negozio}**. L’anteprima è illustrativa. I cambi di slug successivi all’aggiornamento reindirizzano alla pagina corrente con HTTP 301 finché è pubblica. Il riutilizzo dello slug assegna l’indirizzo alla nuova pagina.

In **Impostazioni negozio → Vetrina** controlla **Consenti l’indicizzazione**. Quando è attiva, `/robots.txt` indica l’indice `/sitemap.xml`, con pagine, categorie, marchi e mappe dei prodotti pubblici con immagini. Le pagine successive del catalogo con il numero predefinito di prodotti hanno un canonical proprio. Filtri, ricerche e dimensioni di pagina personalizzate restano esclusi.

I conteggi analizzano il catalogo di base prima di modelli e traduzioni. **Verifica HTML e sitemap** controlla senza sessione home, catalogo, un prodotto pubblico se presente e l’indice XML. Il conteggio degli attributi alt vuoti o mancanti riguarda solo l’HTML renderizzato del campione. Le immagini decorative possono avere alt vuoto. Il controllo indica cosa riceve un visitatore, senza verificare la presenza delle pagine su Google.

## Prezzi, gruppi e promozioni

In **Impostazioni → Impostazioni negozio → Fiscalità** usa **Prezzi visibili
nel negozio** per scegliere IVA inclusa, IVA esclusa o entrambi gli importi.
Il valore predefinito è IVA inclusa. L’impostazione ha effetto su ciascun
negozio, compresi catalogo, scheda
prodotto, configuratore compatibile e carrello. **Inserimento prezzi** è la
preferenza fiscale usata per registrare i valori di catalogo e dei listini.
Cambiare la visualizzazione preserva gli importi salvati e il totale da pagare.

Da **Clienti → Gruppi clienti** si sceglie il gruppo predefinito e si
impostano fino a 30 fasce per quantità. Le fasce possono applicare uno sconto
fino al 100% oppure un ricarico soggetto ai limiti monetari effettivi della
riga, quantità e IVA comprese. Il gruppo predefinito si applica agli ospiti e
alle nuove registrazioni. Il gruppo base **Clienti default** è protetto
dall’eliminazione.

Il calcolo delle fasce somma le quantità dello stesso prodotto, anche tra
varianti e righe del carrello. Il prezzo **Da** e le soglie proposte in scheda
tengono conto delle combinazioni acquistabili con le giacenze e le confezioni
disponibili. Il carrello segnala la variazione quando cambia il prezzo
applicabile alla quantità corrente. Salvare la quantità accetta gli importi
aggiornati. Il riepilogo espone lo sconto quantità, quando applicato. Il
ricarico è già compreso negli importi mostrati.

Per una promozione apri **Catalogo → Prodotti → Prezzo e disponibilità →
Promozione sulla merce**.

1. Attiva la promozione e scegli uno sconto percentuale, un prezzo speciale
   fisso o, per un prodotto con varianti, prezzi speciali per singola
   variante. In quest’ultimo caso inserisci i prezzi nella scheda **Varianti**.
   Le varianti con prezzo speciale vuoto mantengono il proprio prezzo ordinario.
2. Imposta, se servono, inizio e fine. La data di fine è compresa e le date
   seguono il fuso orario del negozio. La promozione riduce il prezzo della
   merce. Stampa e impianto seguono i rispettivi listini.
3. Decidi se cumulare la promozione con sconti quantità e coupon. A cumulo
   disattivato si applica il prezzo migliore tra promozione e sconto di fascia
   e si esclude dal coupon la merce già scontata dalla promozione. Gli
   eventuali ricarichi di gruppo si calcolano sul prezzo promozionale.
4. Attiva il badge automatico per mostrare in vetrina il ribasso disponibile.
   **Best seller** e **In promozione** nella scheda prodotto sono badge
   editoriali.

## Checkout, pagamento e account

Nei nuovi negozi creati da **Negozi**, l’Italia è già abilitata agli ordini
anche senza catalogo dimostrativo. **Corriere**, **Ritiro in sede** e
**Spedizione gratuita** hanno già l’Italia come destinazione. Questi metodi,
**Bonifico bancario** e **Contrassegno** partono disattivati. L’Italia compare
tra le destinazioni in vetrina quando attivi almeno un metodo di consegna
che la serve.

1. Da **Impostazioni → Impostazioni negozio → Checkout** scegli i **Paesi
   abilitati agli ordini** e imposta **Consenti ordini senza account**. Se
   disattivi quest’ultima opzione, il cliente deve accedere per proseguire.
2. Configura e attiva i metodi nelle pagine **Vendite →
   Spedizioni** e **Vendite → Pagamenti**. Verifica che il paese di acquisto
   abbia sia un metodo di consegna sia un metodo di pagamento disponibile.
   I coupon si configurano da **Vendite → Coupon**.
3. In vetrina il percorso segue **Carrello → I tuoi dati → Consegna e
   pagamento → Ordine inviato**. Il cliente può tornare al carrello, salvare
   indirizzi e dati di fatturazione nel checkout e scegliere i metodi
   disponibili. La ricevuta mostra lo stato e il riepilogo dell’ordine e
   permette di proseguire al pagamento online quando previsto.

Da **Il mio account** il cliente accede a panoramica, ordini, indirizzi,
fatturazione, profilo, email e password. Accesso, registrazione e recupero
password seguono la lingua della vetrina. Con SSR sono disponibili anche i
form HTML di autenticazione e acquisto. Il modulo integrato Stripe Elements
usa JavaScript. La [guida Stripe](../README.md#moduli-nativi-installabili)
descrive anche il pagamento su pagina ospitata.

## Resi, rimborsi e assistenza

In **Impostazioni → Impostazioni negozio → Post-vendita** scegli se
accettare resi e richieste di annullamento online. All’inizio entrambe le
opzioni sono disattivate. Il cliente può già chiedere assistenza. Aggiungi
le motivazioni, l’indirizzo di rientro, le istruzioni e le condizioni per
le spese di restituzione. Il periodo ordinario decorre dalla consegna.
Con zero giorni la richiesta non ha scadenza. Se abiliti i resi,
**Utility → Diagnostica → Verifica acquisti** segnala eventuali istruzioni
o indirizzi mancanti.

1. Apri **Vendite → Resi e rimborsi** per gestire le richieste. Puoi anche
   aprire una pratica da **Vendite → Ordini**. Il cliente usa il dettaglio
   del proprio ordine. L’ospite accede dalla ricevuta nella stessa sessione.
   Ogni messaggio può includere una foto JPEG o PNG fino a 3 MB e 16 megapixel.
2. In **Storico e messaggi** scegli fra risposta al cliente, richiesta di
   informazioni e nota interna. La nota resta visibile al personale.
   Consulta le notifiche in **Impostazioni → Email**. In assenza di
   destinatari specifici il negozio utilizza quelli degli ordini.
3. Controlla le quantità per ciascuna variante. Puoi autorizzare anche
   solo parte della richiesta, rifiutarla con una motivazione oppure
   autorizzare un rimborso diretto. Per annullare un ordine da pagare usa
   l’azione nell’ordine dopo aver valutato la richiesta. L’annullamento
   prima della spedizione con pagamento acquisito richiede il rimborso totale.
   Se il pagamento arriva dopo che hai autorizzato l’annullamento, la
   pratica torna in **Da valutare**. Controlla l’incasso prima di decidere
   di nuovo. Nessun rimborso parte automaticamente.
4. Per ogni pacco registra i pezzi arrivati e quelli rivendibili. Soltanto
   questi ultimi rientrano nella giacenza gestita. Se ricevi due magliette
   e una è danneggiata, inserisci 2 ricevute e 1 rivendibile. Puoi
   rimborsare entrambe. In caso di rientro incompleto la pratica resta aperta.
5. Controlla il calcolo sui prezzi storici con IVA e sconti. Indica
   l’eventuale quota di spedizione e motiva le variazioni. Per un rimborso
   online seleziona il pagamento originale, rivedi e conferma l’importo.
   Per un bonifico o un’altra operazione già effettuata usa **Registra
   rimborso effettuato** con data, metodo e riferimento univoco. La
   registrazione manuale non trasferisce denaro.
6. Se la pratica richiede verifica, consulta il conto originale. Usa
   l’identificativo del rimborso fornito dal gestore per verificare
   l’esito senza ripetere l’addebito a carico del negozio. Le somme in
   attesa restano impegnate. Il totale originario dell’ordine rimane visibile.
   Puoi allegare la nota di credito ai documenti dell’ordine.

In **Ruoli** assegna i permessi di lettura e gestione delle pratiche,
autorizzazione, rientro, configurazione e rimborso in base alle mansioni.
Chi gestisce le pratiche può chiudere le richieste di assistenza. Per
chiudere manualmente gli altri tipi di pratica serve anche il permesso
di autorizzare i resi. La verifica dei pagamenti online richiede il
permesso di gestione dei pagamenti online. Il post-vendita funziona anche senza configuratore.

## Documenti PDF e allegati

| Dove | Azione | Contenuto |
|---|---|---|
| Scheda prodotto | Seleziona variante e quantità, poi **Preventivo PDF** | Prezzo e IVA per la selezione corrente. Il carrello resta invariato. |
| [Configuratore](configuratore.md#uso-nel-negozio) | Scegli la fornitura e scarica **Preventivo PDF** | Varianti, quantità ed eventuali lavorazioni di stampa. |
| Carrello | Salva le quantità, poi scegli **Scarica carrello PDF** | Totale con eventuale coupon già applicato. Spedizione e costi di pagamento sono esclusi. |
| Area cliente → Ordini | Apri l’ordine e scegli **Scarica ordine PDF** | Revisione corrente con spedizione e pagamento. Per gli ospiti il download è disponibile dalla ricevuta nella sessione di acquisto. |
| Vendite → Ordini | Scegli **Scarica ordine PDF** oppure apri una voce dello **Storico commerciale** e scegli **Scarica revisione PDF** | Il pannello permette di consultare anche gli importi delle revisioni archiviate. |

Se hai modificato una quantità nel carrello, il download resta disabilitato
fino al salvataggio. Se nel frattempo prezzi o quantità sono cambiati in
un’altra scheda, ricarica la pagina e ricontrolla il totale prima di scaricare.
Il riepilogo dell’ordine è distinto dalla fattura, che va allegata separatamente.

### Condividere un documento con il cliente

1. In **Vendite → Ordini**, apri l’ordine e trova **Documenti commerciali**.
2. Scegli **Fattura**, **Documento di trasporto** o **Altro documento**.
   Seleziona un PDF di massimo 10 MB.
3. Il file è inizialmente riservato al personale. Per condividerlo, seleziona
   **Mostra al cliente per la revisione corrente** prima di premere **Allega documento**.
4. Verifica nell’elenco il nome del file, la revisione, la visibilità e l’operatore.
   Per cancellare il file, scegli **Rimuovi** e conferma con **Elimina**.

Quando cambia la revisione commerciale, gli allegati precedenti rimangono
nel pannello. Il cliente perde l’accesso attraverso il negozio. Se un file
vale anche per la nuova revisione, controllalo e allegalo di nuovo.
La rimozione non revoca eventuali copie già scaricate.

Per consultare i documenti nel pannello serve il permesso di lettura degli
ordini. Per caricarli o eliminarli serve quello di scrittura.

## Ordini, dashboard e strumenti

- In **Vendite → Ordini**, la scheda ordine mostra avanzamento, riepilogo e
  azioni di pagamento ed evasione secondo lo stato e i permessi. La bozza
  mostra il riepilogo commerciale e raggruppa gli articoli della stessa
  configurazione. Il carrello e la ricevuta mantengono il dettaglio delle
  righe e delle lavorazioni.
- La **Dashboard** mostra l’andamento delle vendite a colonne, con periodo,
  stato e valuta, gli ordini recenti e le scorciatoie per gli ordini da
  incassare e da evadere.
- In **Utility → Componenti** il pannello raccoglie gli esempi dei componenti
  condivisi, dai campi e dagli switch alle tabelle, ai selettori e alla
  libreria media. **Utility → Registro operazioni** consente di consultare
  gli eventi di amministrazione, accesso e recupero amministrativo e gli
  esiti registrati delle operazioni commerciali e delle importazioni.

### Verificare gli acquisti prima di aprire

In **Utility → Diagnostica → Verifica acquisti**, seleziona **Esegui verifica
completa**. Il negozio conserva solo l’ultimo rapporto. La dashboard ne
mostra l’esito e la data. Dopo gli otto passaggi di **Primi passi** puoi
aprire la stessa verifica anche dal collegamento finale.

- **Operativo** indica che i controlli eseguiti sono superati.
- **Con limitazioni** segnala problemi che possono interessare alcuni ordini
  o le comunicazioni. Apri le sezioni evidenziate per vedere le impostazioni
  da controllare. Le opzioni facoltative disattivate sono indicate a parte.
- **Blocco vendita** indica un impedimento generale, per esempio la vetrina
  in manutenzione o l’assenza di articoli acquistabili.
- **Da aggiornare** compare prima della prima prova, dopo modifiche al
  catalogo o alle impostazioni, al cambio di giorno del negozio o se il
  campionamento raggiunge un limite. Seleziona **Ripeti controlli** dopo
  aver corretto i problemi.

I **Carrelli campione** usano prodotti del negozio, varianti disponibili,
quantità minime, multipli e promozioni in corso. Ogni riga verifica una
consegna e mostra i pagamenti compatibili. Il totale usa il primo pagamento
disponibile. Le **Prove delle soglie** usano invece importi simulati intorno
ai limiti configurati. Un bonifico con un minimo di 50 € può accettare 47 €
di merce e 3 € di consegna, ma rifiutare la stessa merce con ritiro gratuito.
Il controllo copre la configurazione di tutti i Paesi abilitati. Per contenere
i tempi, le simulazioni automatiche arrivano a 40 Paesi, 120 combinazioni di
carrello e consegna e 180 prove tecniche.

In **Simula un carrello** cerca un articolo per nome, codice o SKU e aggiungi
fino a dieci righe diverse. Scegli il Paese, il profilo e il tipo di cliente.
Per un cliente registrato puoi selezionare il gruppo prezzi. Se serve, prova
un coupon. Lascia la consegna automatica per cercare un abbinamento valido
oppure seleziona un metodo preciso per verificare quel caso. Controlla merce,
IVA, spese e totale. La simulazione non salva il carrello e non cambia l’esito
sulla dashboard.

Per aprire la verifica serve l’accesso alla diagnostica. Per consultare i
carrelli e simulare acquisti serve anche la lettura di prodotti, spedizioni
e metodi di pagamento. Gruppi, coupon, campi cliente e collegamenti alle
impostazioni rispettano i relativi permessi.

Le prove non creano clienti o ordini, non impegnano le scorte, non consumano
coupon e non inviano email o richieste di pagamento. Verificano le regole del
negozio. Per controllare la ricezione di un messaggio, invia una prova dal
trasporto SMTP nelle impostazioni email e controlla la casella destinataria.
La scheda **Infrastruttura** mantiene le verifiche di database, schema e
archivio immagini.
