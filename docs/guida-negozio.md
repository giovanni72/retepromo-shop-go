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
