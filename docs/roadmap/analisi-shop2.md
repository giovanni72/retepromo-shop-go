# F0.2 · Comportamenti osservati e scelte per Go

[Indice](README.md) · [Revisioni e confronto](confronto.md) · [Percorsi Shop 2 per ID](selezione.md)

Lettura statica dei sorgenti locali alle revisioni indicate nel confronto. I nomi di metodi e classi seguenti completano i percorsi del registro. La terza colonna contiene proposte per Go.

| ID | Evidenza in Shop 2 | Conseguenza per Go |
|---|---|---|
| 09 | ProductConfigurator.generateQuotePdf verifica confezioni, quantità e opzioni, ricalcola e prepara i dati con ConfiguratorQuoteService. PdfController usa la vista pdf.quote | Prendere la configurazione validata dal server. Conservare merce, stampa e impianto distinti anche con sconto |
| 10 | CartPage.generateCartPdf rifiuta il carrello vuoto e passa prepareCartDataForPdf al controller per pdf.cart | Rileggere il carrello attuale e controllare variazioni di prezzo. Nessuna selezione tra più carrelli |
| 15 | Le route amministrativa e pubblica richiamano generateOrderPdf in app/Http/Controllers/PdfController.php. La vista pdf.order è separata da pdf.invoice | Verificare il diritto di accesso nei due percorsi. Usare la revisione dell'ordine e tenere fuori la fattura |
| 16 | OrderDocumentService valida il file, registra tipo e numero, gestisce caricamento e raggruppamento | Separare file allegato e PDF generato. Collegare autore, ordine e visibilità alla singola risorsa |
| 11 | Il componente configurator-quote-banner apre la route contact in una nuova scheda e contiene un attributo di analisi | Trasferire il richiamo commerciale. Il collegamento al calcolatore locale resta distinto. Nessuna dipendenza da GA4 |
| 39 | WhatsappChat controlla dispositivo, configurazione e numero e genera l'anteprima del messaggio | Preferire un collegamento esplicito, senza chat interna. Lasciare all'utente la scelta di inviare |
| 40 | ContactPage.submit limita i tentativi e usa ContactFormSubmission con indirizzo aziendale o ripiego applicativo | Risolvere il destinatario nel negozio. In assenza di indirizzo valido bloccare l'invio e avvisare il gestore |
| 08 | PrintingGroupService.canDeleteGroup controlla sia cart_items_count sia total_quantity. Sono previste rinomina e disattivazione | Verificare proprietà e riferimenti prima della cancellazione. Rivalidare le tecniche al riuso |
| 12 | PositionerMockup distingue savePositioningData, savePreview e saveCombinedPreview e gestisce switchColor e cancel | Separare coordinate modificabili e immagine derivata. Conservare la bozza successiva all'ordine come passaggio distinto |
| 05 | AgentManager gestisce stato e anagrafica. Livewire/Admin/CustomerForm.php collega agent_id se il modulo è disponibile | Consentire sostituzione e rimozione dell'associazione. Nessuna modifica automatica ai prezzi |
| 06 | Le route start, loginViaToken e stop di ImpersonationController separano l'avvio autorizzato dal passaggio tra domini e dall'uscita | Delimitare la sessione al negozio corrente e mantenere l'identità dell'operatore nel registro. Evitare passaggi tra negozi |
| 17 | PayPalService separa creazione, captureOrRetrievePayment, verifica dell'identità e della cattura e refundPayment | Riconciliare gli esiti incerti sul tentativo iniziale. Verificare ordine, valuta e centesimi prima di cambiare stato |
| 37 | ReviewRequestService reagisce a consegna e completamento, evita il secondo invito e revoca il pendente su annullamento | Mappare gli stati locali e distinguere invito, risposta e moderazione. Evitare dipendenze dai corrieri esclusi |
| 42 | MenuCustomLinkManager gestisce URL, stato e modifica del collegamento | Aggiungere controlli sulla destinazione e sull'ordine di visualizzazione per lingua |
| 43 | FaqManager filtra per negozio e categoria, ordina le FAQ e ne controlla lo stato | Rendere disponibile alla vetrina e ai dati strutturati la stessa selezione di domande pubblicate |
| 44 | DownloadAreaService.getActiveFiles comprende anche file globali senza associazioni. replaceFile cambia il contenuto | Definire un proprietario esplicito per ogni file e ricontrollare l'accesso al download anche dopo la sostituzione |
| 45 | SchemaBuilder comprende prodotto, disponibilità, valutazioni, breadcrumb e FAQ. LlmsTxtController espone varianti breve ed estesa sotto ai_seo | Iniziare da JSON-LD e llms.txt. Escludere risorse private e includere valutazioni solo se pubblicate. La versione estesa resta fuori dal primo intervento |
| 30 | ProductExportService.getProductsData serializza tramite ProductResource dell'API v1 e formatData produce CSV, JSON o XML | Usare una proiezione interna del catalogo per il destinatario. Generare i file senza endpoint B2B o listini individuali importati |
