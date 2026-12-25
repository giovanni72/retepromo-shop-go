# Parità funzionale con Talocart

Il riferimento è il checkout locale di Talocart. La verifica riguarda i flussi
utente, le regole applicate dal server e la conservazione dei dati. I riferimenti
si intendono relativi alla radice di Talocart.

Per configurare la versione corrente di RetePromo Shop Go, consulta la
[guida del negozio](guida-negozio.md) e la [guida al configuratore](configuratore.md).
I risultati di collaudo riportano le prove svolte sulle rispettive build.

## Verifiche di parità

La demo Docker Compose avvia PostgreSQL, migrazioni esplicite, il negozio,
rendering server, worker, scheduler e Nginx sulla sola interfaccia di loopback.
L’archivio precompilato include le tre immagini e i checksum per l’avvio
offline in un progetto Compose separato. Entrambi i flussi sono stati provati
su Linux ARM64. In Chrome sono stati verificati il setup con codice monouso
senza JavaScript, l’accesso admin, otto prodotti dimostrativi in italiano e
inglese, un’immagine di variante e un ordine ospite. Dopo l’arresto e il nuovo
avvio sono rimasti disponibili la chiave del negozio, la sessione admin,
l’immagine e la ricevuta dell’ordine. Anche `doctor` ha dato esito positivo.
Riferimento in `base/docs/guides/docker-demo.md`.

### Collaudo dei flussi di acquisto e recupero

- In Chrome senza JavaScript, recupero password cliente in inglese e
  recupero amministratore in italiano sono stati verificati con lo stesso
  indirizzo email su due account distinti. I due messaggi sono rimasti nella
  coda PostgreSQL durante il riavvio del web e sono stati consegnati dal
  worker condiviso. Ogni link ha cambiato la password del proprio account
  ed è diventato inutilizzabile dopo l’uso. I token sono oscurati nei log HTTP.
- Un relay SMTP locale ha rifiutato temporaneamente l’invio di una conferma
  di registrazione. Il tentativo transitorio è stato registrato e il nuovo
  invio ha mantenuto lo stesso `Message-ID`. La richiesta di un altro link ha
  invalidato quello precedente. Il cliente ha completato l’attivazione in
  inglese. Anche la verifica email dopo l’accesso è passata.
- Gli errori di registrazione, accesso e recupero password seguono la lingua
  della vetrina. La prova in browser ha verificato il messaggio inglese per
  una conferma password errata nel form HTML di registrazione.
- Chrome ha completato 16 acquisti di prova nei temi Standard ed Essenziale,
  in italiano e inglese, con viewport desktop e mobile e con JavaScript
  attivo o disattivato. Per ogni acquisto sono stati verificati l’immagine
  della variante, il coupon, l’imponibile, l’IVA e il cambio lingua sulla
  ricevuta. I 16 ordini hanno prodotto 16 riscatti del coupon e 32 pezzi
  sono stati scalati dalla variante acquistata.
- In una sandbox Stripe temporanea, Chrome ha completato il pagamento
  ospitato e il pagamento con Elements per due ordini in inglese. Stripe ha
  restituito lingua, valuta e totale dell’ordine. I webhook firmati sono stati
  inoltrati dalla CLI e la riconciliazione ha aggiornato la ricevuta. Il
  rimborso integrale di entrambi gli ordini è stato verificato su Stripe e nel
  negozio. In entrambi i casi sono stati restituiti i due pezzi a magazzino.
  Un terzo ordine con Elements ha verificato il rifiuto della carta, seguito
  da un pagamento con autenticazione 3D Secure. L’ordine è rimasto in attesa
  fino alla conferma e ha completato lo stesso ciclo di incasso e rimborso.
- Su un server locale con PostgreSQL 17, cinque gruppi di cinque clienti
  hanno confermato in parallelo con giacenza sufficiente. Le 25 conferme
  hanno prodotto 25 ordini, 25 movimenti di scarico e 25 riscatti del coupon.
  Il 95º percentile della sola richiesta di conferma è stato di 72 ms nel
  collaudo, su loopback. Con un solo pezzo disponibile e senza coupon, una
  conferma su cinque ha creato l’ordine. Le altre quattro hanno ricevuto un
  errore di disponibilità e conservato il carrello. Cinque reinvii paralleli
  della conferma riuscita hanno restituito la stessa ricevuta, senza ulteriori
  ordini o movimenti. Con cinque prodotti distinti disponibili e un solo
  riscatto residuo del coupon, una sola conferma ha creato un ordine e
  decrementato la giacenza del prodotto acquistato.
- Dal backoffice sono stati verificati incasso, preparazione, spedizione,
  consegna visibile al cliente e annullamento di un altro ordine con
  restituzione dei due pezzi a magazzino. Il collaudo ha usato il pannello
  desktop con JavaScript e il form nativo mobile.
- La migrazione delle note sulle aliquote è stata provata su PostgreSQL 17
  con aliquote preesistenti attive e inattive. Identificativi, nomi, percentuali
  e stati sono rimasti intatti. In Chrome il modulo mobile senza JavaScript
  ha conservato la nota dopo un errore e l’ha salvata. Lo stesso collaudo ha
  verificato il simulatore, l’aliquota base nella scheda e nel carrello e il
  ricalcolo dell’IVA di zona del paese di consegna, registrata nell’ordine.
  Il cambio di aliquota nella scheda prodotto è passato anche su desktop
  con JavaScript.
- Su Linux con PostgreSQL 17, `shop-recovery` ha rifiutato il backup con una
  connessione ancora aperta e ha ripristinato il backup verificato in un
  database e in uno storage nuovi. I checksum dei dati commerciali, delle
  migrazioni e delle immagini originali coincidevano. `doctor` ha dato esito
  positivo e la vetrina ripristinata ha servito scheda e immagine in entrambe
  le lingue.
- Il pacchetto Linux ARM64 del negozio, il feed di prova e il pacchetto del
  supervisore sono stati verificati con due chiavi di prova distinte.
  Su Linux ARM64 con PostgreSQL 17 e systemd utente, l’anteprima ha lasciato
  intatti database e directory. L’installatore ha rifiutato un database
  contenente una tabella di prova e ha preservato il suo contenuto. Su un
  database vuoto ha completato la prima installazione, applicato le
  migrazioni e avviato tutte le unità previste. L’endpoint di disponibilità
  ha risposto correttamente e il socket del supervisore era presente.
- Su Linux ARM64 con PostgreSQL 17, systemd utente e Nginx, il supervisore
  ha scaricato via HTTPS il secondo pacchetto firmato, verificato il backup,
  applicato la migrazione delle coordinate bancarie e avviato la nuova release.
  Il prodotto, l’ordine, la giacenza e l’immagine di prova hanno mantenuto le
  stesse impronte. Scheda e immagine erano accessibili via HTTPS.
- È stato interrotto un secondo aggiornamento dopo il cambio di `current`,
  prima dell’avvio del web. Al riavvio il supervisore ha registrato lo stato di
  recupero e respinto nuove richieste. Nginx ha servito la pagina 503 con
  `Retry-After` mentre coda e scheduler erano fermi. Con `--reconcile` la
  nuova release è tornata disponibile via HTTPS, tutte le unità sono ripartite
  e il backup e le impronte dei dati sono stati verificati di nuovo.
  Riferimento in `base/docs/operational-readiness-checklist.md`.
- La suite Go completa è passata con PostgreSQL 17 e le fixture MariaDB e
  FTPS del modulo Koala. Sono passati anche `go vet ./...` e il typecheck
  TypeScript.

| Area | Stato in RetePromo Shop Go | Riferimento Talocart |
| --- | --- | --- |
| Account | Registrazione con accesso immediato, conferma monouso prima del login o verifica dopo l’accesso. Accesso ospite configurabile indipendentemente, con ritorno al checkout dopo l’accesso e la conferma email. Accesso, registrazione, verifica e recupero password conservano la lingua nell’URL, anche nei link inviati per email. Profilo, indirizzi, dati fiscali, campi configurabili e scheda amministrativa con storico ordini paginato, revoca delle sessioni e recupero assistito. | `base/docs/guides/customers.md`, `base/crates/platform/src/identity/customer_registration.rs`, `base/crates/platform/src/identity/customer_admin.rs` |
| Catalogo | Prodotti semplici e variabili, varianti, attributi raggruppati, marchi, categorie, ricerca, filtri e scheda con galleria, descrizioni ricche e correlati. Import JSON con anteprima e import MySQL da Koala per marchio, entrambi con prodotti in bozza. I lotti Koala includono anche albero delle categorie e riconciliazione dei marchi. FTPS trasferisce immagini dei prodotti e loghi mancanti. I lotti hanno ricevute per ID esterno, diagnostica per voce, sospensione e ripresa. | `base/docs/guides/catalog.md`, `base/crates/commerce/src/products/imports.rs`, `modules/koala-import/docs/usage.md` |
| Media | Libreria condivisa per immagini di prodotti, varianti, banner, pagine informative e marchio del negozio. Ogni amministratore ha una libreria personale dal profilo, con cartelle, caricamento, copie, anteprime, download, ripristino e svuotamento del proprio cestino. La foto profilo può essere copiata dalla libreria personale o, con il permesso di lettura, dalla libreria condivisa. Profili responsivi da 128, 512, 1024 e 2048 px. Le copie preservano le proporzioni e la trasparenza. Il server ricontrolla la pubblicazione anche sulle richieste condizionali. | `base/docs/guides/media.md`, `base/crates/platform/src/media/library.rs` |
| Fiscalità | Aliquote, classi, regole per paese, zone fiscali e copertura delle destinazioni in amministrazione. Imponibile e IVA per articoli e costi accessori, con snapshot per ordine. La vetrina può mostrare prezzi IVA inclusa, esclusa o entrambi, con una preferenza per negozio distinta dalla modalità di inserimento. Valuta del negozio configurabile tra le 13 valute a due decimali di Talocart e mantenuta nei riepiloghi e nelle email degli ordini. | `base/docs/guides/commerce.md`, `base/crates/commerce/src/taxes`, `base/crates/platform/src/geography.rs` |
| Acquisto | Carrello, accesso ospite configurabile, paesi abilitati, metodi di consegna e pagamento offline, soglie, preventivo, conferma idempotente, giacenza e riepilogo stampabile. I percorsi di acquisto sono disponibili in IT/EN con un carrello condiviso. I metodi di spedizione e pagamento hanno nome e istruzioni in inglese opzionali. L’ordine inglese conserva la lingua per le notifiche e il ritorno dal pagamento. Bonifico con beneficiario, IBAN e BIC/SWIFT. Checkout ospitato Stripe nelle 13 valute del negozio, tentativi persistiti, webhook firmati, riconciliazione, chiusura della sessione e rimborso integrale. Il riepilogo legge automaticamente lo stato del pagamento o del rimborso durante l’attesa. Il collaudo con sandbox Stripe ha verificato il pagamento ospitato, Elements e il rimborso integrale. | `base/docs/guides/commerce.md`, `base/crates/web/src/orders.rs`, `base/crates/commerce/src/payments.rs` |
| Promozioni | Coupon fissi e percentuali, scadenze, limiti e riscatto registrato all’ordine. Promozioni sulla merce per prodotto o variante, fasce di sconto e ricarico per gruppo e regole di cumulo. La pagina Promozioni mostra i banner attivi contrassegnati dal pannello, con i collegamenti impostati dal negozio. | `base/crates/commerce/src/coupons.rs`, `base/crates/commerce/src/group_discounts.rs`, `base/crates/platform/src/banners.rs` |
| Gestione ordini | Archivio cliente e admin, pagamento manuale, preparazione, spedizione e consegna, tracciamento correggibile con corriere, codice e link, note interne e cronologia operativa paginata. Annullamento e ripristino giacenza. Editor con bozze, creazione manuale, revisione degli ordini offline da pagare e da evadere, storico prima/dopo e riepiloghi per revisione. Stati visibili configurabili in IT/EN con colori, ordine, storico e impostazione iniziale per pagamento. Annullamenti e rimborsi online sono verificati con il provider e registrati nello storico. | `base/docs/guides/commerce.md`, `base/crates/commerce/src/orders`, `base/crates/commerce/src/order_statuses.rs` |
| Email transazionali | Notifiche per evento e destinatari interni configurabili. Riepilogo iniziale e aggiornato, conferma pagamento, spedizione, consegna, aggiornamento tracciamento, annullamento e rimborso. Coda persistente, anteprime sintetiche IT/EN, registro dei tentativi e riaccodamento. SMTP configurabile dal pannello con password cifrata, mittente, indirizzo di risposta, verifica connessione e invio di prova. Permessi dedicati di lettura e modifica. | `base/crates/commerce/src/notifications.rs`, `base/crates/web/src/mail.rs`, `base/docs/guides/commerce.md` |
| Contenuti e vetrina | Pagine informative con bozze, menu configurabili, contenuti IT/EN e reindirizzamento dei vecchi slug. Banner ordinabili dalla libreria, logo, icona e recapiti del negozio. Home con introduzione e SEO IT/EN, attivazione dei banner e selezione automatica dei primi otto prodotti pubblici. Temi Standard ed Essenziale, palette, tipografia e spaziatura configurabili. Lingue attive e lingua principale configurabili, con navigazione e acquisto sugli URL della lingua scelta. Indicizzazione su consenso esplicito, robots e sitemap per gli URL canonici pubblici. | `base/docs/guides/storefront.md`, `base/crates/web/src/storefront.rs`, `base/crates/web/src/store_language.rs` |
| Amministrazione e operazioni | Separazione area admin e negozio, email di account e manutenzione prima delle sessioni cliente. Dashboard con indicatori ordini, clienti, catalogo e contenuti, liste operative, ordini recenti e andamento vendite per periodo, stato e valuta. Fuso e formato data configurabili. Ruoli granulari, gestione degli amministratori, deleghe limitate e revoca delle sessioni dopo variazioni dei permessi. Endpoint di salute, `doctor`, Diagnostica e backup coordinato. Pacchetti e feed firmati. Il proprietario può richiedere dal pannello l’installazione della release verificata. Il supervisore systemd dell’utente coordina arresto, backup, migrazioni, cambio di `current` e ripartenza. Il launcher verifica il pacchetto del supervisore con una chiave distinta e conserva la versione precedente. La prima installazione unificata verifica entrambi gli artefatti, migra un PostgreSQL vuoto e registra i servizi systemd di negozio e supervisore. Un servizio di controllo blocca l’avvio se la procedura si interrompe prima della conferma. La configurazione iniziale dal browser usa un codice monouso e imposta proprietario, nome e lingue della vetrina. Con un catalogo vuoto può caricare il campione Talocart con immagini e varianti. Nginx blocca il traffico pubblico durante l’aggiornamento e serve una pagina autonoma 503. Il supervisore verifica la release raggiunta via HTTPS prima di riaprire, anche con la manutenzione manuale della vetrina attiva. Il supervisore gestisce anche l’arresto e il riavvio delle unità dei moduli configurate. | `base/docs/release-operations.md`, `base/docs/guides/application-updates.md`, `base/crates/web/src/access.rs`, `base/seeders/catalog-demo`, `base/crates/commerce/src/overview`, `base/crates/platform/src/identity/roles.rs`, `base/crates/platform/src/identity/administrators.rs` |
| Estensioni | Stripe e il connettore MySQL e FTPS di Koala sono pacchetti nativi installabili da CLI. La build base li carica tramite socket Unix privati. Il supervisore coordina i servizi dei moduli durante gli aggiornamenti. Il catalogo e i lotti Koala restano gestiti dal negozio. La pagina Moduli mostra base, versioni installate e stato dei servizi. Il proprietario può abilitare, disabilitare, riavviare o rimuovere i moduli gestiti dal supervisore. Il pannello verifica e mostra l’anteprima dei pacchetti firmati da un editore autorizzato. Il proprietario può autorizzare e revocare i firmatari dal pannello quando il supervisore abilita questa gestione. L’approvazione è legata alla sessione e il supervisore gestisce installazione, aggiornamento e ripristino della versione precedente in caso di avvio fallito. L’ultima operazione fallita e riconciliata può essere riprovata dal pannello con lo stesso pacchetto già approvato. Il proprietario può rendere un modulo necessario o accessorio per la disponibilità del negozio senza riavvio. Gli aggiornamenti dell’applicazione verificano tutti i moduli abilitati. | `modules/stripe`, `modules/koala-import`, `base/docs/module-contract.md` |

Il metodo Carta con Stripe parte inattivo. Nel profilo base le credenziali
`STRIPE_ACCOUNT_ID`, `STRIPE_SECRET_KEY` e `STRIPE_WEBHOOK_SECRET` vengono
fornite al modulo Stripe. Per la verifica con un account di test usa la
[procedura di installazione del modulo](../README.md#moduli-nativi-installabili). L’endpoint
`/api/payments/stripe/webhook` registra gli eventi Checkout e i cambi di stato
dei rimborsi. Lo scheduler esegue la riconciliazione dei tentativi e delle richieste
locali di rimborso ogni minuto. Anche senza webhook, verifica ogni 24 ore lo storico
dei rimborsi dei pagamenti incassati già registrati. Dal dettaglio dell’ordine si
può anticipare la verifica. La verifica legge gli esiti dal conto originale e
riconosce i rimborsi già eseguiti. Prima di registrare l’incasso, il modulo
verifica che il PaymentIntent e l’addebito confermino importo e valuta della
sessione nello stesso ambiente Stripe. I rimborsi parziali o ambigui bloccano la
spedizione e richiedono una verifica. Una sessione aperta va chiusa dal provider
prima di restituire la giacenza. Un rimborso integrale ripristina la giacenza
solo per ordini da spedire.
Il metodo si abilita in **Pagamenti**. L’ambiente live richiede
`APP_URL` con HTTPS e credenziali coerenti con il conto.

Con una chiave pubblicabile configurata, il modulo Stripe offre anche Elements
sulla pagina di pagamento del negozio, per clienti autenticati e ospiti.
La modalità è fissata alla conferma dell’ordine. La credenziale temporanea
di Elements è restituita solo al cliente autorizzato per la sessione aperta.
Riepiloghi e registri dei pagamenti continuano a usare l’esito verificato
tramite webhook e riconciliazione.

Il modulo Stripe aggiornato usa la lingua dell’ordine, italiano o inglese,
anche nella pagina di pagamento ospitata. La lingua viene salvata con il
tentativo quando il modulo dichiara di supportarla. I tentativi precedenti
continuano a usare i parametri originari. PostgreSQL 17 ha conservato un
tentativo in corso durante la migrazione. I test hanno verificato il nuovo
invio con gli stessi parametri dopo una risposta persa, anche da un URL in
un’altra lingua. L’aggiornamento del pacchetto nativo ha conservato la
configurazione e reso disponibile la lingua sul socket privato.

Il dettaglio amministrativo mostra il tentativo e gli identificativi della
sessione, della transazione e del rimborso quando disponibili. **Recupera una
sessione dal provider** collega una sessione già aperta ma rimasta senza esito
nel negozio. Il server verifica conto, riferimento del tentativo, importo e
valuta con il provider originale e ricontrolla ordine e permessi sotto lock.
È disponibile anche con i form HTML quando SSR è attivo. Il registro operazioni
attribuisce il recupero all’amministratore.

Il riferimento ordine `ORD-anno-progressivo` usa il fuso del negozio al
momento della conferma. La migrazione assegna un riferimento anche agli
ordini già presenti, in ordine di data e ID a parità di data. I riferimenti
compaiono nello storico, nelle ricevute e nelle causali dei bonifici. I
nuovi link al dettaglio e al ritorno dal pagamento usano il riferimento.
I link numerici esistenti continuano a funzionare con gli stessi controlli
di accesso. In amministrazione si trova l’ordine usando il riferimento o l’ID.

Con SSR attivo, configurazione iniziale, accesso, recupero via email e
disconnessione amministrativa funzionano anche senza JavaScript. Le schermate
pubbliche dell’admin permettono di scegliere italiano o inglese. La scelta è
conservata nel browser e usata dal primo proprietario creato durante la
configurazione. Il menu mobile del pannello resta navigabile con i controlli
HTML. Dopo un errore il modulo ripropone i dati di contatto e le preferenze,
mentre password e codice di configurazione vanno inseriti di nuovo.

Il recupero assistito dell’amministratore funziona anche senza SMTP.
`admin:reset-token --email … --output …` scrive un codice in un nuovo file
privato. `/admin/reset` accetta il codice monouso per 30 minuti. Il database
conserva l’impronta del codice e verifica la versione dell’account prima
di cambiare la password e revocare sessioni e link email precedenti.

Il recupero assistito dei clienti funziona dalla scheda cliente e tramite
`customer:reset-token --email … --output …`. Il comando crea un nuovo file
privato. La scheda chiede la verifica dell’identità e revoca le sessioni
quando genera il codice. Il cliente lo inserisce entro 30 minuti in
`/account/reset` nella lingua della vetrina. Il codice non compare
nell’indirizzo della pagina, vale per un solo utilizzo e viene invalidato
quando cambiano le credenziali. Il recupero via email rimane disponibile.
Riferimento in `base/docs/guides/customers.md`.

Nell’archivio ordini si possono combinare riferimento, cliente, data locale,
stato commerciale e visibile, pagamento, evasione, coda operativa e importo.
La ricerca usa nome ed email salvati nell’ordine. Le colonne sono ordinabili
in entrambi i versi e i riferimenti annuali seguono il progressivo numerico.
La paginazione mantiene i filtri e la dimensione della pagina è ricordata nel
browser. Ricerca, ordinamento e paginazione funzionano anche senza JavaScript
quando SSR è attivo.

Nella scheda cliente, **Ordini** mostra tutto lo storico dell’account in pagine
da 20, con stato, importo e collegamento al dettaglio. La sezione richiede il
permesso di lettura degli ordini. I link di pagina riaprono la sezione anche
dopo un ricaricamento o con JavaScript disattivato e SSR attivo.

Gli stati ordine hanno schede dedicate con anteprima, nomi tradotti,
posizione e collegamenti ai metodi che li usano come stato iniziale. I form
funzionano con SSR anche senza JavaScript. Le schede degli stati e dei
pagamenti condividono la revisione della configurazione. Il pannello protegge
gli stati di sistema e quelli presenti negli ordini, nello storico o nei
metodi di pagamento. Riferimento in `base/crates/web/src/order_statuses.rs`
e `base/crates/commerce/src/order_statuses.rs`.

L’editor delle bozze usa form HTML con SSR. Ricerca e selezione di prodotti,
varianti e account mantengono le modifiche in corso. Il preventivo mostra i
dati salvati in una schermata separata prima della conferma o della revisione.
Per un ordine manuale si sceglie italiano o inglese per le email al cliente.
La nuova bozza parte dalla lingua dell’operatore. Una bozza di revisione
ripropone la lingua dell’ordine e consente di cambiarla. Il preventivo mostra
la scelta. La conferma la salva nello snapshot e i riepiloghi usano la stessa
lingua anche per il collegamento al dettaglio, quando è attiva in vetrina.
Le vecchie bozze senza scelta continuano a usare la lingua dell’ordine o la
lingua predefinita delle email. Riferimento in
`base/crates/commerce/src/orders/editor.rs`.

Ogni revisione conserva le righe dell’ordine con identificativi immutabili.
I movimenti di giacenza aprono la riga della versione a cui si riferiscono
quando il collegamento è univoco. Le righe degli ordini esistenti vengono
ricostruite dai riepiloghi originali e dallo storico delle revisioni.
Una revisione sostituisce i riepiloghi cliente e gli avvisi interni di
creazione ancora in coda. Se un invio precedente è in corso, il riepilogo
aggiornato attende che il tentativo finisca o scada.

Nel dettaglio ordine il backoffice registra un solo incasso manuale per
bonifico o contrassegno. L’operatore conferma il riferimento e l’importo
dell’ordine. La registrazione conserva importo, valuta, metodo, riferimento,
operatore e data. Ripetere la richiesta con lo stesso riferimento lascia
intatto l’incasso. I pagamenti registrati prima di questa funzione restano
nella cronologia esistente.

Con SSR attivo, i form HTML del dettaglio amministrativo permettono di
registrare l’incasso, aggiornare stato ed evasione, correggere il tracciamento,
aggiungere note e richiedere il riepilogo. Usano le stesse operazioni del
pannello con JavaScript, comprese le azioni sui pagamenti online. Un modulo
basato su una revisione superata mostra i dati inviati e richiede di riaprire
l’ordine prima di proseguire.

L’evasione segue la sequenza **Preparazione**, **Spedizione**, **Consegna**.
Per registrare la spedizione serve il corriere. Se si aggiunge un link HTTPS
serve anche il codice di tracciamento. Le correzioni sono disponibili dopo la
spedizione e conservano i valori precedenti nello storico. Lo stesso invio
può essere ripetuto senza duplicare eventi o notifiche. Una correzione basata
su uno stato o un tracciamento superato richiede di ricaricare l’ordine.

Ogni modulo nativo di pagamento può registrare un proprio metodo online.
I metodi iniziano disattivati e hanno impostazioni indipendenti. Preventivi,
tentativi, rimborsi e webhook conservano il provider e l’identità del conto.
Un identificativo evento si può ripetere su provider diversi. Il supervisore
richiede di risolvere pagamenti e rimborsi in corso prima di rimuovere o
disabilitare il modulo.

Nel riepilogo cliente e ospite il controllo automatico legge lo stato
registrato per un massimo di due minuti. Webhook e riconciliazione restano
responsabili delle transizioni. **Stampa riepilogo** include gli importi salvati
sull’ordine e usa una pagina senza navigazione e comandi di pagamento.

`GET /health/live` verifica la risposta del processo. `GET /health/ready`
controlla la connessione, le migrazioni e le tabelle essenziali, con HTTP 503
quando trova un problema. Entrambi rispondono anche durante la manutenzione.
Le risposte pubbliche contengono solo l’esito.

Durante la manutenzione la pagina 503 verifica `/maintenance/status` ogni
15 secondi con i cookie della stessa origine. Alla riapertura ricarica
l’indirizzo visitato, compresi i parametri della ricerca.

Con le sessioni su database, un amministratore autenticato può consultare
la vetrina in manutenzione manuale dallo stesso browser. Se il pannello era
già aperto prima dell’aggiornamento, basta ricaricarlo una volta. Il cookie
di anteprima è separato dalla sessione del pannello e consente solo richieste
`GET` e `HEAD`. La consultazione non prolunga la sessione amministrativa.
Alla scadenza, alla revoca o dopo il logout torna la pagina di manutenzione.
Restano validi i blocchi di Nginx e quelli imposti dal centrale SaaS.
Riferimento in `base/crates/web/src/maintenance.rs`.

Con SSR attivo, la scheda prodotto supporta creazione e modifica senza
JavaScript. Le sezioni restano visibili nel form HTML. La ricerca di immagini
e correlati, la composizione della galleria e la modifica delle specifiche
conservano i dati inseriti. Il prodotto viene scritto solo al salvataggio.
Il server verifica la revisione del prodotto e le impostazioni fiscali prima
di applicare le modifiche.

I salvataggi del catalogo, comprese le modifiche in blocco, ricontrollano
sessione e permessi nella transazione di scrittura. Il permesso di lettura
della libreria condivisa consente di assegnare nuovi file a prodotti,
varianti e marchi. Le immagini già assegnate restano modificabili insieme
alla scheda secondo i permessi di catalogo.

Le singole varianti hanno un indirizzo per la creazione e uno per la
modifica. Con SSR attivo i form HTML gestiscono combinazione, prezzo,
giacenza, stato e immagine. Cercare o scegliere una foto conserva i valori
inseriti fino al salvataggio. La lista filtra SKU e combinazione, anche sui
nomi tradotti, conserva le selezioni tra le pagine e ricorda la dimensione
della pagina. Il server verifica le revisioni e la modalità IVA prima di
applicare un prezzo o una giacenza.

La scheda amministrativa dei prodotti configurati mostra il prezzo o
l’intervallo di prezzo e la giacenza totale delle varianti attive. La singola
combinazione determina la disponibilità in vetrina. Il prezzo storico del
padre suggerisce l’importo di una nuova variante. Se si rimuove l’ultima
opzione, il prodotto torna in bozza con il prezzo e la giacenza del padre
conservati per la revisione. Il collegamento alla vetrina usa la stessa
verifica di visibilità della scheda pubblica. Riferimento in
`base/crates/commerce/src/products/reads.rs` e `base/crates/commerce/src/variants/commands.rs`.

Le opzioni riutilizzabili e i loro valori sono modificabili in italiano e
inglese. L’editor cerca nei due nomi e pagina i valori a gruppi di 50. Il
catalogo protegge le opzioni assegnate ai prodotti e i valori usati nelle
varianti. La priorità modifica l’ordine dei selettori e dei valori nella
vetrina senza cambiare la combinazione salvata o i link alle varianti.
Riferimento in `base/crates/web/src/variants/options.rs` e
`base/crates/commerce/src/variants/reads.rs`.

Categorie e marchi hanno liste amministrative dedicate con filtro per nome,
slug e stato. Le categorie seguono la gerarchia e mostrano gli antenati
anche se il filtro li esclude. Il conteggio e la paginazione si basano sui
risultati del filtro. Le schede aprono i contenuti in sola lettura o in modifica
secondo i permessi e funzionano senza JavaScript con SSR attivo. La selezione
del logo dalla libreria conserva i campi del marchio fino al salvataggio.
Riferimento in `base/crates/web/src/catalog.rs` e
`base/crates/commerce/src/catalog/category_tree.rs`.

Gruppi e attributi hanno liste paginate e schede dedicate con traduzione
inglese e posizione. Ogni specifica assegnata a un prodotto ha una scheda
per aggiornare il valore e la posizione o rimuovere l’assegnazione. Con SSR
attivo i form funzionano anche senza JavaScript. Le posizioni già registrate
sono conservate. La vetrina ordina prima per gruppo e poi per posizione
della specifica, usando l’ordinamento dell’attributo a parità di posizione.
I gruppi e gli attributi in uso sono protetti dall’eliminazione. Modifiche
da una scheda con revisione superata richiedono di riaprirla.
Riferimento in `base/crates/web/src/attributes.rs` e
`base/crates/commerce/src/attributes.rs`.

I gruppi cliente hanno una lista paginata e schede dedicate con nomi tradotti,
protezione contro modifiche obsolete ed eliminazione vincolata alle
assegnazioni. Il gruppo predefinito vale per le nuove registrazioni e viene
proposto nella creazione amministrativa. Gli ospiti usano sempre i prezzi
del gruppo predefinito. Il gruppo base **Clienti default** resta protetto
dall’eliminazione anche quando si sceglie un altro gruppo predefinito.
Ogni gruppo può applicare sconti fino al 100% oppure ricarichi senza tetto commerciale in un
massimo di 30 fasce. Disattivando le variazioni si conservano le fasce.
Il ricarico si calcola sul prezzo promozionale quando presente. Il controllo monetario considera quantità e IVA della riga.
Riferimento in `base/crates/web/src/customer_groups.rs` e
`base/crates/platform/src/identity/customer_groups.rs`.

L’elenco clienti filtra per nome, email, gruppo, tipo e stato. Le colonne
si ordinano in entrambi i versi e i gruppi usano il nome nella lingua
dell’amministratore. I link conservano filtri, ordinamento e paginazione.
Il browser ricorda il numero di risultati per pagina. Con SSR attivo il
flusso funziona anche senza JavaScript. Riferimento in
`base/crates/web/src/customer_groups.rs` e
`base/crates/platform/src/identity/customer_groups/member_list.rs`.

La ricerca del catalogo è disponibile dall’intestazione e dalla lista
prodotti. Include nome, modello, descrizione e SKU delle varianti attive.
Il modulo GET apre una pagina dei risultati condivisibile con il termine
nell’indirizzo. I collegamenti conservano lingua, filtri e paginazione. La
ricerca con testo funziona anche senza JavaScript e imposta `noindex, nofollow`.
Riferimento in `base/crates/web/src/products/search.rs`.
Con JavaScript i filtri si aggiornano alla selezione e la ricerca durante la
digitazione. Nel layout desktop i filtri rimangono a lato, mentre i riquadri
delle sottocategorie compaiono sulle pagine delle categorie.
Il filtro per categoria include i prodotti delle sottocategorie attive anche
quando un livello intermedio è inattivo. I marchi proposti nella categoria
derivano dai prodotti pubblici del ramo. Le pagine da 21, 42, 63, 84 o 96 prodotti
mantengono i filtri e la preferenza viene ricordata nel browser. Un numero
di pagina oltre i risultati apre l’ultima pagina disponibile.

Le categorie e i marchi attivi hanno pagine dedicate in italiano e inglese
con descrizioni, filtri e collegamenti di paginazione limitati alla selezione.
La directory dei marchi include anche quelli attivi senza prodotti e mostra
i loghi della libreria dove presenti. Il catalogo mantiene i vecchi link con
i filtri nella query. Riferimento in
`base/crates/web/src/products/storefront.rs` e `base/crates/web/src/brands.rs`.

Nella lista prodotti del pannello si possono filtrare modello, prezzo,
giacenza registrata e giorno dell’ultima modifica. Per i prodotti configurati
il prezzo di confronto è il minimo delle varianti attive e la giacenza è la
loro somma. Il giorno segue il fuso del negozio e include le modifiche
registrate alle traduzioni. I prodotti anteriori al registro conservano il
proprio dato di ultima modifica. Le intestazioni ordinabili mantengono i
filtri. La lista e le azioni cumulative gestiscono fino a 500 prodotti.
La dimensione della pagina è ricordata nel browser e ogni amministratore
salva sul proprio account le colonne da mostrare.

Le azioni multiple hanno un riepilogo della selezione accessibile dalla
lista. Richiedono conferma anche per pubblicare, passare in bozza o assegnare
una o più categorie. Le categorie sono equivalenti e l’aggiunta massiva
conserva le associazioni esistenti. Si può cambiare anche lo stato. L’eliminazione è un’operazione separata.
Il riepilogo mantiene filtri, ordinamento e numero di pagina. Se uno dei
prodotti è cambiato, il server rifiuta l’intera operazione.
Riferimento in `base/crates/web/src/products/admin/bulk.rs`.

`laravel doctor` e il pannello **Diagnostica**, accessibile con `operations.read`,
mostrano i dettagli dello schema, controllano fino a cinque originali attivi
della libreria media e verificano la configurazione di vendita per i paesi abilitati.
Il pannello aggiorna il rapporto su richiesta e mostra l’ora del controllo
con il formato e il fuso orario del negozio.
Il checkout applica soglie, costi e limiti dei provider sul singolo carrello.
Il comando restituisce 1 in caso di errore e 0 quando restano solo avvisi.
Le migrazioni si eseguono esplicitamente con `laravel migrate`.

Il **Registro operazioni** riprende il giornale di Talocart per ordini,
catalogo, contenuti, impostazioni e accessi. PostgreSQL registra gli eventi
nella stessa transazione delle modifiche, conservando data, azione, risorsa,
identificativo e autore. La consultazione è paginata e richiede
`operations.read`. Lo storico parte dalla migrazione. Riferimento in
`base/crates/platform/src/operations.rs`.

Il **Registro errori** è riservato al proprietario e mostra gli eventi
`ERROR` del processo HTTP con filtri per data e dettagli espandibili. Il
server usa file JSON giornalieri privati con rotazione UTC, scrittura in coda
e lettura paginata. La directory `error-journal` affianca per default
l’archivio immagini. `ERROR_JOURNAL_ROOT` imposta un percorso dedicato e
`ERROR_JOURNAL_MAX_FILES` la conservazione dei file giornalieri, pari a 30
per default. Riferimento in `base/crates/platform/src/error_logs.rs`.

I **Coupon** hanno una lista paginata e schede dedicate per creazione e
modifica, con filtri per codice e stato. Con SSR attivo i form funzionano
anche senza JavaScript. Le schede mostrano gli utilizzi registrati e
proteggono importi e revisioni. Il carrello memorizza l’identificativo del
coupon, quindi il cambio del codice conserva l’associazione e aggiorna la
promozione sulla pagina carrello. Il checkout richiede un nuovo preventivo
quando cambiano le condizioni. La migrazione associa i codici esistenti ai
rispettivi identificativi. Ogni carrello può provare cinque codici errati
o indisponibili al minuto, con recupero di un tentativo ogni 12 secondi.
Il messaggio sul campo indica quanto attendere. I codici validi e le revisioni
superate non consumano tentativi. La rimozione resta sempre disponibile.

**Impostazioni negozio** riunisce identità, marchio, data e ora, aspetto,
contenuti e lingue, preferenze IVA, paesi di acquisto e accesso ospite.
**Checkout** contiene i paesi abilitati e **Consenti ordini senza account**.
Le pagine **Spedizioni** e **Pagamenti** in **Vendite** gestiscono i rispettivi
metodi. Il salvataggio unico delle impostazioni del negozio
controlla permessi e revisioni delle sezioni inviate. Applicazione delle
modifiche e registro operazioni condividono la stessa transazione. Un errore
conserva il modulo e annulla tutte le scritture. Con SSR attivo si possono
modificare le impostazioni e cercare immagini per il marchio anche senza
JavaScript. Le schermate specialistiche rimangono accessibili ai rispettivi
ruoli. L’indirizzo pubblico visualizzato deriva da `APP_URL`.

La scheda **Moduli** delle impostazioni permette al proprietario di scegliere
se consentire l’installazione dal pannello o riservarla al terminale. La
modifica richiede la password, rispetta la revisione e viene salvata nella
stessa transazione delle altre impostazioni. La modalità terminale blocca
anteprima, conferma e nuovo tentativo dei pacchetti dal pannello. I permessi
per gestire i moduli già installati seguono le regole del supervisore.

In **Fiscalità**, una regola per paese ha precedenza su una regola di zona
attiva. Per le classi senza regole applicabili vale l’aliquota base. Ogni paese
può appartenere a una sola zona. La scheda **Copertura fiscale** mostra
per destinazione le classi che usano ciascuna delle tre fonti.

Aliquote, classi fiscali e zone hanno liste con filtri per nome e stato e
schede dedicate. Con SSR attivo i form funzionano anche senza JavaScript.
Le aliquote possono avere una nota facoltativa fino a 500 caratteri.
La scheda di una zona raggruppa paesi e aliquote per classe. Le schermate
conservano i dati inseriti dopo un errore e richiedono di riaprire una
scheda superata. La copertura fiscale si filtra per paese o codice e
collega ogni zona alla sua scheda.

**Preferenze IVA** e **Simulatore IVA** hanno pagine dedicate. Le preferenze
impostano anche le classi predefinite per i metodi di spedizione e pagamento.
Senza un paese fiscale predefinito, la scheda prodotto e il carrello usano
l’aliquota base finché non viene scelta una destinazione. Il checkout ricalcola
l’IVA sul paese di consegna.
Il simulatore mostra imponibile, imposta e totale in base al paese, sia per
i prodotti sia per i costi accessori. Per i prodotti può usare direttamente
l’aliquota base della classe. Con SSR attivo entrambi usano form HTML.

Impostazioni fiscali, aliquote, classi, regole, zone, destinazioni e accesso
ospite al checkout condividono una revisione. Ogni salvataggio confronta
`fiscal_revision` con il valore letto sotto lock da PostgreSQL. Se un’altra
sessione ha già cambiato la configurazione, il pannello conserva i dati
digitati e chiede di ricaricare. Il modello segue Talocart in
`base/crates/commerce/src/taxes.rs` e `base/crates/commerce/src/countries.rs`.

La valuta si sceglie in **Fiscalità** prima di creare prodotti, ordini o
configurazioni con importi fissi. Gli importi del catalogo sono espressi
direttamente nella valuta scelta. Stripe applica le soglie di Talocart alle
13 valute del negozio. Preventivo, tentativo, incasso e rimborso usano la
valuta dell’ordine. Il registro e il client del negozio leggono anche le
installazioni precedenti che dichiarano solo EUR. Il passaggio alla nuova
configurazione segue la procedura di aggiornamento del modulo.

I form di **Spedizioni** e **Pagamenti** usano revisioni distinte per le due
famiglie. Le modifiche di un metodo o dei suoi paesi serviti avanzano la
revisione corrispondente. Spostare un metodo fra le due famiglie richiede
entrambe le revisioni correnti. Il preventivo del cliente e quello della bozza
amministrativa legano la conferma alle revisioni di fiscalità, spedizioni e
pagamenti. I preventivi aperti prima di questa modifica richiedono un
ricalcolo. Riferimento in `base/crates/commerce/src/shipping.rs`,
`base/crates/commerce/src/payments.rs` e
`base/crates/commerce/src/checkout_methods.rs`.

**Spedizione gratuita** è un tipo di consegna configurabile per paese, con
tempi e istruzioni in italiano e inglese. Costa zero a qualsiasi importo
d’ordine, senza classe IVA sulla consegna, e richiede un indirizzo completo.
Il corriere può continuare a offrire la spedizione gratuita a partire da una
soglia. Modificare i paesi serviti aggiorna la revisione delle spedizioni e
richiede un nuovo preventivo. Il costo resta zero anche nelle bozze ordine
amministrative.

Il pannello offre schermate dedicate per **Spedizioni**, **Pagamenti** e
**Paesi abilitati**. Le liste aprono le singole schede e permettono di creare
i metodi per tipo. Con SSR attivo i form funzionano anche senza JavaScript.
Un errore conserva i dati inseriti. In caso di revisione superata il
pannello chiede di riaprire la scheda prima di salvare. I paesi abilitati
si possono anche deselezionare tutti. La modifica dei paesi è indipendente
dall’accesso ospite, gestito nel pannello riepilogativo.

Il bonifico richiede un beneficiario e un IBAN valido per essere attivato.
Il BIC/SWIFT è facoltativo e viene verificato quando è presente. Le schede
disattivate possono conservare una configurazione incompleta. **Pagamenti**
segnala i bonifici rimasti attivi da prima della migrazione con coordinate
da verificare. Il checkout, le bozze ordine e la verifica della copertura
escludono questi metodi finché non vengono corretti. Gli ordini esistenti
conservano le coordinate registrate nel riepilogo d’acquisto. Riferimento
in `base/crates/commerce/src/payments.rs`.

Il grafico a colonne della dashboard raggruppa gli ordini per data di creazione nel
fuso di **Data e ora** e applica il filtro allo stato attuale dell’ordine. Le viste
disponibili sono 7, 30, 90 giorni e 12 mesi. Gli importi lordi del periodo
sono separati per valuta. I collegamenti **Da incassare** e **Da evadere**
aprono le rispettive liste operative.
Il fuso del negozio determina anche la mezzanotte di scadenza dei coupon.

Il checkout account propone i contatti del profilo, la fatturazione salvata
e l’indirizzo predefinito della rubrica. **Usa indirizzo** copia i dati di
consegna e il telefono, conservando nome, email, note e fatturazione digitati.
Il salvataggio valida e aggiorna la bozza del carrello. La conferma ricontrolla
la bozza, registra i dati nell’ordine e lascia intatta la rubrica. Durante
l’unione dei carrelli la bozza ospite passa all’account solo se il carrello
di destinazione è privo di bozza. La migrazione conserva le bozze ospite già
presenti. Riferimento in `base/crates/web/src/checkout_details.rs` e
`base/crates/commerce/src/cart/customer.rs`.

Con articoli nel carrello, **Usa nel checkout** dalla rubrica salva
l’indirizzo nella bozza e apre il checkout. Conserva contatti, note e
fatturazione, aggiornando il telefono dall’indirizzo scelto. Il server
controlla la proprietà, la destinazione e la revisione del carrello.
Il selettore del checkout riconosce l’indirizzo quando i dati coincidono.
Le ricevute e le schede ordine mantengono il riferimento quando il cliente
cambia lingua.

Nel checkout e nelle bozze amministrative si può usare l’indirizzo
di consegna per la fatturazione. Il server copia solo i campi postali
visibili e verifica i dati di fatturazione separatamente. Se le regole
richiedono un dato postale assente nella consegna, il modulo propone
un indirizzo di fatturazione separato con i campi già disponibili.
L’ordine conserva entrambi gli indirizzi usati per il preventivo.

Con il rendering Inertia lato server attivo (`INERTIA_SSR=true` e
`npm run ssr`), la scheda prodotto e il carrello funzionano anche senza
JavaScript. Con il pacchetto del configuratore che supporta HTML si possono
anche calcolare preventivi neutri e con stampa, caricare gli allegati e
aggiungere configurazioni al carrello. Nel flusso ordinario si possono
selezionare le opzioni e la destinazione IVA,
ricalcolare il prezzo unitario con lo sconto quantità, aggiungere
articoli, cambiare le quantità, rimuovere righe, gestire il coupon e
completare un’unione con il carrello ospite. Nel checkout **Usa indirizzo**
e **Aggiorna campi** mostrano il modulo compilato. **Salva dati**
convalida e salva la bozza. Si possono aggiornare consegna e pagamento,
confermare l’ordine e, dalla ricevuta, aprire il pagamento ospitato o
aggiornarne lo stato. I moduli inviano il token CSRF della sessione.

Dopo il salvataggio dei dati il checkout propone il primo metodo di consegna
disponibile e seleziona il pagamento quando esiste una sola opzione. Le scelte
si salvano nella bozza man mano che cambiano e il preventivo le verifica
nuovamente al rientro. Se cambia la consegna, il checkout ripropone i pagamenti
compatibili. Le soglie della consegna usano il lordo degli articoli scontati.
Le soglie e le percentuali del pagamento usano il lordo di articoli e consegna
prima della commissione. Il ricalcolo si applica anche alle bozze amministrative.
Riferimento in `base/crates/commerce/src/checkout_methods.rs`.

I pannelli **Ruoli** e **Amministratori** consentono di assegnare la lettura
e la modifica per area. La modifica include la lettura. Il ruolo Proprietario
è protetto e almeno un proprietario deve rimanere attivo. Gli amministratori
esistenti ricevono questo ruolo durante la migrazione. Un delegato può gestire
ruoli e account entro i propri permessi.

Ogni amministratore attivo può aprire **Account** dall’intestazione del pannello
e modificare nome, indirizzo email, password, lingua e foto del profilo.
Cambiare email o password richiede la password attuale, revoca le sessioni
precedenti e invalida i link di recupero. La foto è privata e viene salvata come
PNG quadrato da 256 pixel. La scelta IT/EN vale per Account, navigazione,
accesso e recupero password. Le altre schermate amministrative conservano i
testi attuali. Riferimento Talocart in `base/crates/web/src/account.rs` e
`base/crates/platform/src/identity/account.rs`.

La scheda cliente amministrativa mostra anche i dati nascosti nell’area cliente.
Il recupero assistito genera un link privato monouso valido 30 minuti e revoca
le sessioni precedenti. L’operatore copia il link dopo aver verificato l’identità
del cliente. Le modifiche all’anagrafica si applicano ai dati correnti e gli
ordini conservano la propria copia storica.

In **Campi cliente → Registrazione clienti** la modalità vale per le nuove
iscrizioni. La migrazione conserva come predefinita la verifica dopo l’accesso.
La conferma prima del login richiede un trasporto SMTP attivo e l’indirizzo
pubblico del negozio in HTTPS. HTTP è ammesso per localhost e loopback. Account
in attesa, digest del link e invio cifrato vengono salvati insieme. Il link
scade dopo 24 ore, la pagina chiede di confermare l’attivazione e il cliente
accede poi con email e password. Un nuovo invio sostituisce il link precedente.

Con il rendering Inertia lato server attivo, registrazione, accesso, uscita,
attivazione, verifica email e recupero password usano moduli HTML anche
senza JavaScript. **Aggiorna campi** applica i requisiti del tipo cliente
selezionato, conserva i dati già digitati e lascia vuote le password.
In **Il mio account → Cambia password** il cliente conferma la password
attuale. Il cambio revoca tutte le sessioni cliente e rende inutilizzabili
i link di recupero emessi prima della modifica. Dopo il nuovo accesso il
carrello dell’account resta disponibile.

**Cambia email** richiede la password attuale e verifica l’unicità nel
registro clienti. Il nuovo indirizzo si usa al prossimo accesso e deve
essere confermato prima di riaprire l’area account. La pagina di verifica
consente di correggerlo o richiedere un altro invio. La modifica revoca le
sessioni cliente e i link di recupero o verifica precedenti. Il carrello e
gli ordini restano collegati allo stesso account.

Anche i moduli dell’account per profilo, rubrica indirizzi e fatturazione
funzionano senza JavaScript con il rendering lato server attivo.
**Aggiorna campi** del profilo applica i requisiti del tipo cliente senza
salvare. Gli errori conservano i dati inseriti e la revisione del modulo.
La rubrica chiede una conferma prima della rimozione e il checkout usa
l’indirizzo predefinito corrente quando non esiste ancora una bozza.

In **Email** si sceglie la lingua dei nuovi avvisi, si abilitano gli eventi e si
indicano i destinatari per il personale. La coda conserva la lingua e i
destinatari scelti al momento dell’evento. Un pagamento online genera un solo
riepilogo con conferma dell’incasso. Bonifici e contrassegni registrati dal
backoffice sostituiscono il riepilogo non ancora accettato. Quando l’avviso di
incasso è attivo, la conferma include articoli, valuta, totale e importo
pagato. L’operatore può inviare il riepilogo aggiornato una sola volta per
revisione dopo l’incasso. Il cliente vede data e ora dell’incasso e le
istruzioni di pagamento sono disponibili finché il pagamento è dovuto.
Gli avvisi al personale, gli annullamenti, i rimborsi e gli aggiornamenti di
evasione includono articoli, quantità, metodi e importi salvati nell’ordine.
Gli avvisi al personale collegano il dettaglio nel backoffice. Un rimborso
avvenuto dopo la spedizione indica che la merce è già partita.
Il registro indica l’accettazione da parte
del trasporto, i rifiuti definitivi, gli errori temporanei e le scadenze di attesa.
Un invio interrotto rimane registrato con esito sconosciuto. I rifiuti definitivi
e i messaggi non validi richiedono un riaccodamento manuale. Gli errori temporanei
ammettono nuovi tentativi automatici. Il riaccodamento avvia un nuovo ciclo e
mantiene lo storico e l’identificativo del messaggio. Con un trasporto SMTP
l’accettazione indica la presa in carico da parte del server.

Un nuovo evento di spedizione, tracciamento o consegna sostituisce gli avvisi
di evasione ancora in coda, anche quando il nuovo avviso è disabilitato.
Annullamenti e rimborsi rendono superati i riepiloghi e gli avvisi di incasso
pertinenti ancora da inviare. Se l’invio precedente è già in corso, il nuovo
avviso attende l’esito o la scadenza del tentativo. Il registro conserva gli
invii accettati e i tentativi interrotti.

**Email → Trasporto SMTP** mostra la configurazione preesistente fino al primo
salvataggio. Da quel momento il server e i worker usano le impostazioni del
database per i mailer `smtp` e `log`. Il backup delle impostazioni cifrate
richiede anche la copia privata della chiave `APP_KEY`. Dopo una rotazione la
chiave precedente resta disponibile in `APP_PREVIOUS_KEYS` fino a un nuovo
salvataggio delle credenziali. Il trasporto senza TLS è riservato ai relay di
loopback senza credenziali. La sospensione ferma la lavorazione delle email
commerciali e di prova. La verifica della connessione e la prova sintetica sono
disponibili con un trasporto SMTP attivo.

`npm run dev` avvia anche lo scheduler. In un ambiente installato eseguire
`laravel schedule:work` oppure `laravel schedule:run` ogni minuto per elaborare
gli invii commerciali e di prova. Il worker `laravel queue:work` elabora le
email di account.

In **Prodotti → Importazione**, una sorgente e il campo `source_id` per ogni
articolo attivano l’elaborazione in background. Per un reinvio, usare gli stessi
identificativi della sorgente. Gli articoli con ricevuta vengono saltati. Una
collisione con un codice modello, un indirizzo prodotto o uno SKU locale
appare nel registro del lotto. Il salvataggio di ciascun articolo comprende
varianti, traduzione, immagini di catalogo e ricevuta nella stessa transazione.
Si può sospendere il lotto e riprenderlo dagli articoli in attesa. Lo scheduler
ricontrolla i permessi dell’operatore, la valuta e la modalità prezzi. Se viene
revocato l’accesso alla libreria, un lotto JSON si ferma prima di assegnare
una nuova immagine condivisa.

In **Impostazioni → Sorgente Koala** configurare host, database, utente MySQL con
permesso `SELECT`, ID della lingua e valuta. La connessione usa TLS con verifica
del server per impostazione iniziale. La password viene cifrata con la chiave
dell’applicazione. Il connettore legge `ko_language`, `ko_manufacturer`,
`ko_product`, `ko_product_description` e `ko_product_configurable` in transazioni
di sola lettura.

In **Prodotti → Importazione → Importa da Koala** leggere i marchi, scegliere il
marchio sorgente, quello locale, l’eventuale categoria e la classe IVA. La valuta
Koala deve coincidere con quella del negozio. Selezionare se i prezzi sorgente
includono l’IVA. I prezzi vengono convertiti all’occorrenza con l’aliquota base
della classe selezionata e arrotondati una sola volta.

Lo scheduler legge le pagine del marchio e salva il cursore man mano che accoda
gli articoli. Lo storico mostra i problemi di lettura e permette di riprendere
il lotto. Il reinvio dello stesso marchio salta gli articoli già ricevuti.
I prodotti configurabili conservano le varianti anche quando ne hanno una sola.

Per trasferire le immagini, configurare la **Sorgente immagini FTP** nella
stessa schermata delle impostazioni Koala. La sorgente usa FTPS esplicito per
impostazione iniziale e verifica il certificato del server. Sono disponibili
anche FTPS implicito e FTP semplice su scelta esplicita. Il server applicativo
deve avere `curl` con supporto FTP e FTPS. Le credenziali FTP sono cifrate con
una chiave separata da quella delle credenziali MySQL.

L’operatore con permesso di modifica della libreria immagini può selezionare
**Importa immagine principale, galleria e foto delle varianti** quando avvia un
lotto. Il trasferimento riguarda i file referenziati nei record Koala. Originali
e miniature sono disponibili in **Media → Koala → marchio locale**. Le immagini
già registrate dallo stesso percorso e disponibili in libreria vengono
riutilizzate. Lo storico indica i percorsi delle immagini assenti. Una foto
variante assente usa il comportamento della vetrina con l’immagine principale.
Un errore di connessione sospende il lotto fino alla ripresa manuale.

La coda `koala` usa Unique Jobs per negozio, lotto e slot. Il pannello e
lo scheduler condividono la cache del negozio con i worker. Usare una cache
condivisa tra processi, ad esempio `CACHE_STORE=database`. Ogni lotto ha uno
slot per i dati e due per le immagini. Se un messaggio va perso, il blocco
scade dopo 105 secondi per i dati o 12 minuti per le immagini. Lo scheduler
ricontrolla ogni minuto i lotti attivi fermi da più di 30 secondi. I lotti
in pausa richiedono la ripresa dal pannello.

Se la scrittura finale di una pagina, di una categoria, di un marchio o di
un’immagine fallisce, il callback di fine esecuzione libera la prenotazione
nel database solo se il token appartiene ancora allo stesso tentativo.
Il worker può così riprovare al termine del normale intervallo di attesa.
In caso di arresto forzato del processo o database irraggiungibile restano
le scadenze delle prenotazioni, 90 secondi per i dati e 12 minuti per le immagini.

In **Categorie e marchi → Importa da Koala** si possono accodare i due lotti
indipendenti. Le categorie sono lette da `ko_category` e
`ko_category_description` e scritte in un’unica transazione, con gerarchia, ordine,
stato e testi italiano e inglese disponibili. Un conflitto interrompe l’intero
salvataggio e viene registrato nello storico. I successivi import conservano le
modifiche locali alle categorie già ricevute.

Nel tab **Prodotti**, **Leggi marchi da Koala** ordina i nomi alfabeticamente
secondo la lingua italiana. Se l'operatore può modificare i marchi, per ogni pagina
il negozio importa i colori usati dalle varianti sia dal marchio sorgente
sia da **Generico**. Il campione specifico del marchio ha precedenza. I colori modificati manualmente
restano invariati. Serve un modulo con supporto per `/brand-colors` e accesso
a `ko_manufacturer_color`. Senza questi dati restano disponibili i nomi
dei colori delle varianti. Per la palette generale completa usare l'import dei marchi.

I marchi vengono riconosciuti per ricevuta o per nome italiano o inglese
univoco. I marchi mancanti vengono creati e il lotto registra le corrispondenze
ambigue. Lo stesso lotto legge `ko_manufacturer_color`: ogni colore con
almeno un esadecimale valido diventa un valore dell’opzione **Colore** con il
proprio aspetto per quel marchio, mentre i colori del produttore **Generico**
diventano i colori generali usati quando il marchio non ne ha uno proprio. I
nomi di file al posto degli esadecimali vengono ignorati. Con FTPS e il permesso di modifica della libreria immagini, l’opzione
**Completa i loghi mancanti** salva i file nella libreria e li collega ai marchi.
I loghi esistenti vengono conservati. Il logo di un marchio attivo è disponibile
nella scheda prodotto e nel catalogo filtrato per marchio.

Per eseguire tutte le prove Koala dalla radice del progetto usare
`bash scripts/test-koala-module.sh`. Servono Docker, Go, Python 3 con venv,
OpenSSL e curl con FTPS. Lo script installa le dipendenze Python in un
ambiente temporaneo, avvia MariaDB e PostgreSQL isolati, prepara il modulo
e un server FTPS su loopback. Il test di reimportazione controlla il passaggio
da un job dati a due job immagini e il riuso dei file. Al termine lo script
arresta i servizi di prova e rimuove la directory temporanea.

La prova `TestKoalaMySQLImportCrossesPagesAndReusesReceipts` usa un database
MariaDB locale isolato, chiamato `koala_fixture`, caricato con
[`tests/fixtures/koala-catalog.sql`](../tests/fixtures/koala-catalog.sql). Creare
un utente `koala_reader` con il solo permesso `SELECT` sul database. Passare
tramite `KOALA_TEST_FILE` il percorso di un JSON privato con `host` (127.0.0.1),
`port`, `database`, `username` e `password`. Avviare il modulo Koala in un
registro privato di test e passarne il percorso in `KOALA_MODULE_TEST_ROOT`.
Eseguire quindi il test in `./tests/feature`.

Per `TestKoalaFTPSImportsImagesAndResumesAfterTransferFailure`, creare in una
cartella privata un certificato `cert.pem` per il loopback `127.0.0.1` e la
chiave `key.pem`. Avviare `python tests/fixtures/koala-ftps.py <cartella>` con
`pyftpdlib`, `pyopenssl` e `pillow`. Il server di prova scrive `ftp.json` nella
cartella. Passarne il percorso con `KOALA_FTP_TEST_FILE`, indicare il certificato
con `CURL_CA_BUNDLE` nell’ambiente del servizio del modulo e usare lo stesso
`KOALA_TEST_FILE` del test MySQL.
La stessa configurazione verifica anche l’atomicità delle categorie e
l’importazione dei marchi e dei loghi.

In **Impostazioni → Vetrina** si configurano tema, palette, tipografia,
spaziatura, titolo, introduzione, metadati della home e lingue attive.
La lingua principale usa `/`. La seconda lingua usa `/en` oppure `/it`.
Gli indirizzi già pubblicati portano all’indirizzo canonico corrente.
I link di verifica email continuano a usare l’indirizzo firmato fino alla
scadenza. La scelta iniziale mantiene l’italiano come lingua principale.
Le schede in home seguono l’ordine alfabetico del catalogo, fino a otto,
con gli stessi prezzi IVA inclusa e le stesse regole di pubblicazione.

In **Banner home** un banner pubblicato con un collegamento può essere
incluso nella pagina **Promozioni**. Il controllo **Mostra i banner in home**
agisce sulla home. La pubblicazione delle promozioni si gestisce da **Banner home**.

I banner hanno schede dedicate con destinazione e testo alternativo in
italiano e inglese. La vetrina usa il collegamento italiano quando quello
inglese è vuoto. La scheda conserva i dati già inseriti mentre si cercano
immagini per nome o cartella. La selezione funziona con SSR anche senza
JavaScript e richiede il permesso di lettura della libreria. La migrazione
mantiene le destinazioni dei banner esistenti. Riferimento in
`base/crates/web/src/banners.rs` e `base/crates/platform/src/banners.rs`.

I caricamenti nella libreria e gli import Koala generano le copie responsive.
Per elaborare le immagini già registrate eseguire `laravel media:build-responsive`.
Il comando si può ripetere e `--file=ID` rigenera le copie di una singola immagine.

La libreria e il selettore prodotto filtrano per nome, formato e utilizzo.
Controlli, messaggi di validazione e usi delle immagini seguono la lingua
italiana o inglese del pannello.
Si può cercare in una cartella o in tutta la libreria e ordinare
per nome, inserimento, peso o dimensioni. Spostare una cartella conserva
le sottocartelle, le immagini e le assegnazioni esistenti. Copiare un’immagine
crea un nuovo file dalla sorgente e rigenera le copie responsive. Quando il
nome è già presente nella cartella di destinazione viene aggiunto un suffisso.

La libreria conserva anche documenti con download riservato agli amministratori
autorizzati. Le anteprime, i selettori immagini e le assegnazioni di catalogo
accettano soltanto immagini. Con `laravel media:acquire` si possono copiare
immagini e documenti dalla sottocartella `library` dello storage locale
replicandone la struttura. L’anteprima `--dry-run` conta i candidati senza
scrivere. La ricevuta del percorso e del contenuto evita di ricreare file
già acquisiti, anche dopo l’eliminazione definitiva in libreria.

Il cestino si può svuotare in tutte le cartelle con un’unica conferma. La
procedura considera i file già cestinati all’avvio e ricontrolla le
assegnazioni prima di eliminare i file. **Manutenzione immagini** ripara le
copie mancanti o danneggiate, rigenera tutte le copie oppure svuota e ricrea
la cache delle immagini attive. Il pannello mostra stato, conteggi ed eventuali
errori. Le operazioni usano lo scheduler, con `laravel schedule:work` oppure
`laravel schedule:run` ogni minuto.

Caricamento, copie, modifiche a file e cartelle, cestino e richieste di
manutenzione ricontrollano i permessi dentro la transazione. La libreria
personale richiede un account amministrativo attivo e l’accesso alla propria
libreria. Con le sessioni PostgreSQL sul database dell’applicazione, la
transazione verifica e blocca anche la sessione corrente. Se una revoca è
già avvenuta mentre la richiesta aspettava di scrivere, l’operazione viene
rifiutata. Riferimento in `base/crates/platform/src/media/library.rs`.

Con SSR attivo, la libreria condivisa e quella personale espongono form HTML
per cercare, caricare, rinominare, spostare e copiare i file, gestire le cartelle,
spostare nel cestino, ripristinare ed eliminare definitivamente. Anche l’avvio
e il controllo della manutenzione sono disponibili senza JavaScript. Il
collaudo Chrome mobile ha verificato entrambe le librerie, il download con
confronto dei byte e la conclusione della manutenzione nello scheduler. Nel
browser con JavaScript è stato verificato anche il caricamento interattivo.

Il comando `laravel media:prune --dry-run` mostra i residui tecnici dello
storage con almeno 24 ore e lo spazio occupato. Lo scheduler esegue la pulizia
ogni ora con lo stesso controllo delle registrazioni. La scrittura e la
pulizia usano un lock PostgreSQL per chiave. Gli originali registrati, compresi
quelli nel cestino, e i file nella cartella `library` restano disponibili.

Il footer dei due temi offre collegamenti ad account e carrello e mostra la
stessa versione di `build-info`. Le build di sviluppo si distinguono tramite
l’impronta del binario. Il logo del negozio e i marchi usano copie responsive
commisurate allo spazio disponibile e alle dimensioni originali.

Nella scheda prodotto i link delle foto conservano la variante e la quantità
selezionate. Indietro e Avanti ripristinano la selezione. I link esistenti
continuano a funzionare quando la stessa foto viene riordinata o promossa.
Nell’editor, **Usa come principale** scambia la foto della galleria con la
precedente immagine principale. **Salva prodotto** applica lo scambio.

Il prezzo unitario in scheda prodotto applica le fasce quantità del gruppo
cliente o, per gli ospiti, del gruppo predefinito. La soglia considera anche
i pezzi dello stesso prodotto già nel carrello, comprese le altre varianti.
Il prezzo **Da** e le quantità proposte considerano giacenza, minimo e
confezioni acquistabili. Il paese selezionato determina l’aliquota e la
preferenza del negozio determina se mostrare prezzo netto, lordo o entrambi.
Il coupon si calcola sul carrello secondo le regole di cumulo.

Dall’intestazione della vetrina il carrello rapido mostra quantità, miniature
delle varianti, subtotale e IVA. La rimozione usa la revisione del carrello.
I collegamenti riportano alla combinazione aggiunta e mantengono il paese.
Quando si chiude il pannello nel checkout, il preventivo si aggiorna e i dati
ancora in modifica restano nel modulo.

Il carrello segnala le variazioni di prezzo di catalogo, promozione, fasce
applicabili, aliquota, modalità di inserimento IVA e valuta rispetto
all’ultima aggiunta o modifica della riga. Carrello, pannello rapido e
checkout mostrano gli importi correnti. Il carrello espone lo sconto di gruppo
quando applicato e incorpora i ricarichi nelle righe. Salvare la quantità
aggiorna il riferimento della riga. La conferma richiede un nuovo preventivo
se gli importi sono cambiati dopo la revisione.

Il carrello ospite dura 30 giorni dalla creazione e usa un cookie cifrato
distinto dalla sessione del negozio. Alla scadenza, un’aggiunta apre un nuovo
carrello. Il servizio pianificato elimina a lotti i carrelli ospiti scaduti
insieme alle righe e alle bozze. Gli ordini e le ricevute già registrati
restano disponibili secondo le regole di accesso esistenti. La migrazione
concede 30 giorni ai carrelli ospite già presenti.

Se l’unione supera 100 righe o 999.999 pezzi per riga, il carrello mostra le
righe ospite accanto a quelle dell’account. Si possono correggere quantità
e rimuovere righe da entrambi, oppure riprovare l’unione. Il server conserva
entrambi i carrelli fino a quando l’unione riesce e richiede di completarla
prima di confermare un nuovo ordine dal browser interessato.

Il preventivo, il salvataggio dei metodi di checkout, la conferma, la
pubblicazione delle bozze e le operazioni manuali sugli ordini ripetono
l’intera transazione fino a tre tentativi in caso di conflitto di
serializzazione o deadlock PostgreSQL. Ogni tentativo rilegge i dati e
applica le verifiche di validità. Ordine, coupon, giacenza, cronologia e
notifiche in coda vengono salvati insieme alla conferma riuscita.

Il dettaglio amministrativo dell’ordine mostra i movimenti di giacenza.
La conferma registra lo scarico per prodotto o variante. Annullamenti,
rimborsi prima della spedizione e chiusure di pagamenti ripristinano quanto
scaricato per la revisione corrente. Una revisione riporta il ripristino
delle quantità precedenti e lo scarico delle nuove. Per entrambe le righe
mostra il saldo risultante dall’unica operazione di modifica.
La migrazione riprende dagli ordini ancora attivi le quantità già scalate.
Il saldo storico di queste righe è indicato con un trattino.

In **Ordini → Cronologia** l’amministratore può aggiungere una nota interna
anche dopo la consegna o l’annullamento. La nota è visibile agli operatori
autorizzati alla lettura degli ordini. La cronologia conserva l’autore e il
tracciamento registrato al momento di ogni nuova spedizione, consegna o
correzione. Il cliente vede il tracciamento corrente nel proprio ordine.
Per gli eventi anteriori alla migrazione restano disponibili i dati registrati
all’epoca.

Nelle pagine informative, **Contenuto HTML** abilita l’inserimento dalla
libreria nel punto del cursore. Il testo alternativo viene salvato nella
lingua della scheda. I collegamenti contano tra gli utilizzi anche nelle
bozze. La pubblicazione rende accessibili le copie responsive. La rimozione
dal corpo del testo libera l’assegnazione della lingua interessata.

Con SSR attivo, la scheda delle pagine mostra entrambi i contenuti
anche senza JavaScript. Si possono salvare bozze, pubblicare, assegnare i
menu ed eliminare la pagina. La selezione HTML aggiunge l’immagine in fondo
al testo della lingua scelta e conserva le modifiche in corso. Per
pubblicare serve il corpo visualizzato nella lingua principale. Una modifica
basata su una revisione superata conserva la bozza e richiede di riaprire
la scheda. Riferimento in `base/crates/web/src/pages.rs` e
`base/crates/commerce/src/pages.rs`.

Il menu mobile della vetrina usa un controllo HTML nativo. Le pagine
assegnate al menu principale sono raggiungibili anche senza JavaScript.
La navigazione del catalogo espone le categorie nei due temi e nelle due lingue.
Le sottocategorie mantengono il percorso quando la gerarchia ha più livelli.
Un antenato disattivato nasconde il ramo nel menu. Le pagine delle sottocategorie
attive restano raggiungibili tramite il loro indirizzo diretto. Il menu dei marchi
mostra la prima pagina della directory e offre un collegamento alla successiva.
Riferimento in `base/crates/web/src/navigation.rs` e
`base/crates/commerce/src/catalog.rs`.

Le descrizioni dei prodotti e le pagine informative offrono **Visuale** e
**HTML** per i contenuti formattati. L’editor visuale gestisce titoli, elenchi,
citazioni, link e formattazione del testo. Le pagine supportano anche le
immagini della libreria con testo alternativo. Le tabelle e le altre strutture
che l’editor visuale non rappresenta si aprono nel sorgente, dove si possono
modificare e salvare con la struttura intatta.
