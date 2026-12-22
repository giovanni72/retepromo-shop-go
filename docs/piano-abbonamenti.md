# Piani di abbonamento dal centrale

**Stato al 22 dicembre 2026 — fasi 1–6 implementate.** Il proprietario del centrale può creare un quarto piano, variare un prezzo, cambiare una soglia o includere un modulo disponibile senza modificare codice o distribuire una release. Il negozio singolo con SaaS disattivato resta invariato.

## Cosa vedrà il proprietario

In **Centrale → Piani di abbonamento** l'elenco mostra stato, visibilità, canoni, moduli, numero di negozi per versione e modifiche in bozza. Azioni disponibili per piano sono crea, duplica, modifica bozza, confronta, pubblica e archivia. Un piano privato resta assegnabile dal centrale. L'archiviazione impedisce nuove assegnazioni e conserva lo storico.

Nella scheda **Negozi → Contratto e quota** si selezionano piano, periodicità, decorrenza, prova, extra e condizioni concordate. Prima della conferma si confrontano situazione attuale e futura, totale del periodo, consumi, moduli da attivare o rimuovere e impedimenti. Dopo la conferma si vede quali operazioni sono riuscite e quali richiedono intervento.

### Nuovo negozio — il piano precompila una proposta modificabile

In **Negozi → Nuovo negozio**, prima di «Crea negozio» o «Crea e configura», l'operatore autorizzato può definire tutte le condizioni senza passare da una successiva modifica del contratto.

1. Selezionare il piano di partenza e la periodicità. Consentire al centrale di indicare un piano preselezionato facoltativo. Se manca o viene archiviato, lasciare la scelta esplicita. Conservare anche la creazione senza piano per i negozi gestiti manualmente.
2. Precompilare subito tutti i valori dalla revisione pubblicata. Mostrare per ogni voce **Da piano** e **Per questo negozio**, evidenziare le differenze e offrire «Ripristina» per singola voce, sezione o intera proposta. Il ripristino non tocca dominio, anagrafica o modalità di consegna.
3. Lasciare modificabili i valori nella stessa schermata. Un valore esplicito pari a zero, una funzione disattivata e una quota illimitata sono scelte valide, distinte dal comando «Usa valore del piano».
4. Se si cambia piano dopo una modifica, mostrare il confronto e offrire «Usa i nuovi valori», «Mantieni le personalizzazioni compatibili» o «Annulla». Segnalare i conflitti da risolvere senza perdere dati. Cambiando periodicità preservare le scelte comuni e mantenere separati i prezzi mensili e annuali.
5. Prima di creare, riepilogare solo le differenze, i moduli effettivi, i costi per voce, il totale del periodo e l'eventuale prezzo successivo alla promozione. Consentire di tornare ai campi senza perdere la proposta.

| Voce precompilata | Modifiche consentite al centrale per il singolo negozio |
|---|---|
| Moduli | Togliere inclusi, aggiungere moduli anche fuori offerta, includerli gratuitamente o addebitarli come extra. Rispettare disponibilità tecnica, autorizzazioni e dipendenze |
| Funzioni | Accendere o spegnere le funzioni configurabili indipendentemente dal modulo. Per quelle dipendenti indicare il modulo necessario e proporne l'aggiunta. Le funzioni sempre presenti nella base restano visibili come tali |
| Risorse | Modificare spazio privato, prodotti, amministratori, pacchetti aggiuntivi, soglie e modalità di controllo |
| Prezzi | Modificare canone, prezzo unitario e quantità degli extra, promozione e durata, oppure fissare direttamente il totale concordato per periodo, anche gratuito se compatibile con le soglie commerciali |
| Condizioni | Modificare prova, date, assistenza e durata delle eccezioni |

Una modifica vale esclusivamente per il negozio in creazione. Nessuna duplicazione del piano e nessuna modifica al listino. Le personalizzazioni rimangono visibili e correggibili in «Contratto e quota».

### Dati iniziali facoltativi

Esempi modificabili da caricare una volta come bozze. Importi in euro IVA esclusa per negozio. Il prezzo annuale è il totale dei dodici mesi.

| Piano | Mese | Anno | Prodotti | Media privati | Amministratori | Moduli inclusi |
|---|---:|---:|---:|---:|---:|---|
| Start | 29 | 290 | 2.000 | 5 GiB | 2 | Stripe, PayPal |
| Pro | 99 | 990 | 20.000 | 20 GiB | 5 | Stripe, PayPal, Configuratore |
| Business | 249 | 2.490 | 100.000 | 50 GiB | 15 | Stripe, PayPal, Configuratore, Catalogo centrale |

Prova iniziale proposta di 30 giorni, ordini illimitati. Ogni riga è indipendente. Nessuna eredita le modifiche di un'altra. Enterprise può essere un piano privato su preventivo. Il limite commerciale di 100.000 prodotti richiede una prova di carico prima di essere pubblicizzato.

### Soglia commerciale per Configuratore prodotti e Catalogo centrale

**Minimo richiesto per la vendita con entrambi i moduli — 199 € al mese per negozio, IVA esclusa.** Il catalogo riunisce i principali distributori del settore della personalizzazione. Il valore per il rivenditore comprende la possibilità di selezionare e aggiornare l'assortimento di più fornitori e di preventivare i prodotti personalizzati.

La proposta Business di 249 € mensili lascia margine di trattativa. Con due mensilità di sconto il prezzo annuo di 2.490 € equivale a 207,50 € al mese. Il minimo annuo è 2.388 €. Applicare due mesi gratuiti a un mensile già ridotto a 199 € porterebbe il totale a 1.990 €, sotto soglia.

- Configurare il minimo nel centrale come regola di listino associata alla coppia di moduli. La modifica del singolo contratto non può disattivarla. Il prezzo del solo Catalogo centrale resta da definire separatamente.
- Controllare i moduli concessi al negozio dopo le personalizzazioni, indipendentemente da nome del piano, extra gratuiti, assegnazione manuale o stato tecnico di installazione. Vale anche per Pro con Catalogo aggiunto e per negozi senza piano standard.
- Confrontare il canone ricorrente finale dopo sconti con 19.900 centesimi per ogni mese coperto, senza arrotondare la media. Verificare sia il periodo promozionale sia quello ordinario. Escludere attivazione e servizi una tantum. La prova gratuita a scadenza resta separata dalla vendita e richiede un prezzo successivo valido per la conversione.
- Mostrare il minimo e la differenza in anteprima. Consentire di correggere il prezzo o rimuovere un modulo senza perdere le altre modifiche. Nessun aumento silenzioso. Validare lato server alla pubblicazione delle offerte con prezzo, alla creazione, alla modifica dei moduli anche diretta, al cambio piano e al rinnovo. Conservare le condizioni già in corso fino alla revisione commerciale.

**Casi limite da collaudare** — Accettare 199 € e 2.388 €, rifiutare 198,99 € e 2.387,99 €. Rifiutare anche un totale concordato gratuito o una promozione sotto soglia con entrambi i moduli. Verificare che Pro senza Catalogo resti assegnabile a 99 €.

## Punto di partenza e regole comuni

- Il [registro PostgreSQL del centrale](../internal/shops/registry.go) appartiene al provisioning. Estenderlo con migrazioni additive in `registryMigrations`. I dati del listino restano fuori dai database dei negozi.
- [Contract e SaveContract](../internal/shops/contract.go) gestiscono già cliente, piano libero, inclusioni, date inclusive UTC, prova, versione concorrente e quota media. La [scheda attuale](negozi.md#scheda-commerciale) applica subito la quota. Un cambio futuro deve rimanere separato fino alla decorrenza.
- Conservare tre informazioni distinte. Il **listino** indica quanto si offre oggi. Il **contratto** conserva una copia delle condizioni concordate. Lo **stato operativo** riporta limiti applicati e moduli realmente funzionanti. Pubblicare una nuova versione non modifica nessun contratto.
- Riutilizzare i controlli del [gestore contratti](../handlers/admin/shops/contracts.go), la conferma del proprietario per operazioni sensibili, il registro attività e i vincoli di concorrenza per negozio. Verificare sempre sul server identità, versione e permessi. Nessun segreto di pagamento nel listino o nei log.
- L'incasso del canone SaaS, la fatturazione, i solleciti e la sospensione automatica sono un progetto separato. Stripe e PayPal nei piani riguardano il checkout del commerciante. La scadenza conserva il comportamento informativo attuale.

## Fase 1 — Registro e regole di calcolo

**Obiettivo** — Salvare e ricalcolare un'offerta riproducibile, senza effetti sui negozi.

- Registrare piano con ID stabile, codice univoco, stato, visibilità, ordinamento e versione pubblicata. Conservare revisioni numerate con autore e data. Una revisione pubblicata è immutabile. Modificarla genera una bozza.
- Definire canoni mensile e annuale indipendenti in centesimi, valuta EUR iniziale, durata prova, prezzo promozionale per periodicità, finestra di adesione e numero di periodi agevolati. Distinguere gratuito, periodicità disabilitata e su preventivo. Vietare importi negativi, intervalli incoerenti e somme fuori scala.
- Per ogni risorsa registrare unità, soglia o illimitato e modalità informativa o bloccante. Per ogni modulo usare l'identificativo tecnico del registro, con scelta incluso, acquistabile o escluso. Consentire extra a prezzo per periodo, anche a pacchetti di spazio o utenti. Separare le caratteristiche descrittive come il livello di assistenza.
- Un solo calcolo lato server per anteprima e assegnazione. Partire dal canone del periodo, applicare la promozione valida, sostituire il canone con l'eventuale prezzo concordato e aggiungere gli extra una sola volta. Le deroghe esplicite a soglie e moduli prevalgono sul pacchetto, rispettando i vincoli tecnici. Tracciare motivo, autore, durata e valore originario.
- Nuovi valori e combinazioni si configurano dal pannello. Nuove risorse da misurare richiedono un contatore e controlli applicativi. Nuovi moduli richiedono un pacchetto supportato. Impedire di dichiarare bloccante una soglia finché manca il controllo.

- Prevedere un elenco di funzioni con identificativi stabili, valori iniziali e dipendenze. Conservare per ogni deroga il valore esplicito e la sua provenienza. Rendere selezionabili solo funzioni con controllo effettivo nel negozio.
- In modalità **Totale concordato** l'importo finale sostituisce la somma di canone ed extra. Mostrare comunque la somma teorica e lo scostamento. Se cambia la composizione richiedere la riconferma del totale o il ritorno al calcolo automatico. Rimuovere un modulo incluso non riduce automaticamente il canone.

**Verifica** — Migrazione su registro vuoto e popolato, doppia pubblicazione concorrente, calcoli esatti, promo scaduta, extra già incluso, periodo disabilitato e lettura dei vecchi contratti invariata.

### Esito della fase 1

- Il [registro dei piani](../internal/shops/plan_registry.go) aggiunge tre tabelle del centrale per bozze, revisioni pubblicate e impostazioni. Salvataggio, pubblicazione e archiviazione controllano la versione. Archiviare il piano preselezionato rimuove la preselezione. Il minimo della coppia è configurabile a partire da 199 €. Un aumento incompatibile con offerte pubblicate viene respinto.
- Il [calcolo dell'offerta](../internal/shops/plan.go) usa centesimi di euro, data di adesione e prezzi distinti per periodicità. Le tre bozze iniziali sono facoltative e non vengono inserite automaticamente. Gli extra hanno prezzi espliciti per ogni periodicità abilitata. Per aggiungere un modulo fuori offerta serve specificare il prezzo, anche zero.
- Nella prima fase solo la quota media era bloccante. Dalla fase 4 tutte e tre le risorse supportano il blocco. La fase 5 introduce il controllo delle importazioni Koala. Lo storico delle revisioni registra autore e data. Lo storico delle deroghe sul singolo contratto è previsto nella fase 3.
- Eseguiti localmente `go vet ./internal/shops` e `go test ./internal/shops -count=1` con PostgreSQL 17 temporaneo. Per includere il [test del registro](../internal/shops/plan_registry_test.go) impostare `PLAN_TEST_POSTGRES` con la connessione a un server di prova con privilegio CREATEDB. Il test crea ed elimina database dedicati, applica le migrazioni su registro vuoto e con contratto esistente e verifica concorrenza, storico, soglie e archiviazione. Senza la variabile il test PostgreSQL viene saltato.
- Nessuna attivazione sulla 8000, nessuna modifica dei contratti operativi. Il pannello e le autorizzazioni HTTP sono documentati nella fase 2.

## Fase 2 — Gestione del listino nel pannello centrale

**Obiettivo** — Amministrare offerte senza intervenire sul database.

- Aggiungere elenco filtrabile ed editor con sezioni Generale, Prezzi e prova, Limiti, Moduli ed extra, Anteprima. Mostrare il costo mensile equivalente dell'annuale e il risparmio calcolato, senza imporre uno sconto.
- Leggere i moduli riconosciuti da [shopmodules](../internal/shopmodules/registry.go). Mostrare disponibilità, prerequisiti, incompatibilità e restrizioni di accesso, compresa l'autorizzazione al catalogo. Mantenere leggibili le revisioni con moduli ritirati.
- Alla pubblicazione mostrare le differenze dalla versione precedente e quanti contratti restano alle vecchie condizioni. Separare pubblicazione interna e visibilità sulla pagina pubblica. Impedire sovrascritture da schede obsolete.

**Verifica** — Creare un piano privato con solo Catalogo centrale, duplicarlo, cambiare costo e soglie, pubblicare e archiviare. Verificare accesso negato a gestori dei negozi e utenti non autorizzati anche tramite richiesta diretta.

### Esito della fase 2

- [Pannello del listino](../resources/js/pages/Admin/Plans.vue) e [azioni del centrale](../handlers/admin/shops/plans.go) disponibili nel codice locale. Il proprietario può partire da zero o da un modello, confrontare e pubblicare una bozza privata o pubblica, impostare la preselezione e la soglia, consultare lo storico, duplicare e archiviare.
- La disponibilità dei moduli è indicativa del centrale al caricamento della pagina. L'assegnazione effettiva richiederà verifica sul nodo di destinazione. Il numero di contratti per revisione è stato collegato nella fase 3. La visibilità è memorizzata per il collegamento al sito nella fase 6.
- Verificati localmente `TestShopNetwork` con PostgreSQL 17 e moduli temporanei, `TestAdminModuleInventoryRequiresOperationsAccess`, vet dei pacchetti interessati, `npm run types:check`, `npm run check` e `npm run build`. Il [test Chromium](../tests/shop-plans.mjs) usa la build con risposte HTTP simulate a 375 e 1440 pixel. Il flusso HTTP reale è coperto separatamente da [network_test.go](../network_test.go).
- Nessun aggiornamento della release sulla porta 8000.

## Fase 3 — Creazione personalizzata, assegnazione e rinnovo

**Obiettivo** — Usare il listino nella creazione del negozio e nella [scheda commerciale](../resources/js/components/admin/ShopContract.vue).

- Integrare la proposta modificabile descritta sopra nel [form di creazione](../resources/js/pages/Admin/Shops.vue). Usare una sola selezione dei moduli, evitando divergenze tra spunte del piano e moduli inviati per l'installazione.
- Nel [gestore di creazione](../handlers/admin/shops/shops.go) ricevere revisione e modifiche esplicite, verificare permessi e ricostruire l'offerta sul server. Se la revisione cambia prima della conferma, mostrare il confronto conservando le modifiche.
- Salvare le condizioni confermate insieme alla [richiesta di creazione](../internal/shops/provision.go) prima di avviare il lavoro asincrono. Da quel momento usare quella copia anche in caso di ripresa. Associare il contratto al negozio creato una sola volta e verificare le impostazioni prima della consegna. In caso di errore mostrare la fase incompleta ed evitare contratti attivi orfani.

- Conservare nella scheda ID e revisione del piano, copia completa delle condizioni effettive, periodicità, decorrenza e scadenza. Tenere distinta la versione del contratto usata contro scritture concorrenti. Conservare lo storico per ID negozio anche se cambia dominio.
- Lasciare le schede libere come **Personalizzato esistente**, con prezzo sconosciuto dove assente. Proporre associazioni manuali con confronto puntuale. Mai dedurre il contratto dal solo nome. Conservare anche i negozi senza piano.
- Offrire rinnovo alle condizioni concordate o passaggio esplicito a una nuova revisione. Rispettare la fine degli sconti temporanei. Permettere cambio immediato o programmato al rinnovo, annullabile finché in attesa anche dopo la decorrenza. Gestire fine mese, anni bisestili e prova con scadenza obbligatoria. Nessun conguaglio automatico.
- Ricalcolare alla conferma e rifiutare un preventivo superato. Conservare separatamente la richiesta in attesa, con identificativo univoco, vecchia e nuova configurazione. Prima delle fasi 4 e 5 consentire solo simulazioni per cambi con effetti tecnici non supportati.

**Verifica** — Pro a 99 € resta a 99 € dopo la pubblicazione a 119 €. Il rinnovo può conservare 99 € o adottare 119 € con conferma. Una richiesta ripetuta non prolunga due volte la durata. Nessuna modifica anticipata della quota.

**Collaudo della creazione** — Selezionare Pro e verificare 99 €/mese, 20 GiB, cinque amministratori e moduli previsti. Togliere PayPal, disabilitare una funzione configurabile e portare lo spazio a 35 GiB. Aggiungere il Catalogo centrale e simulare un extra di 100 €. Verificare che il totale automatico di 199 € sia valido. Ridurre il canone base a 89 € e verificare il blocco a 189 €. Fissare il totale concordato a 199 € e verificare che l'extra non venga sommato nuovamente. Creare un secondo Pro e controllare che abbia tutti i valori originali. Ripetere con ripristino parziale, cambio piano, prezzo zero e creazione assistita.

### Esito della fase 3

- Il [modulo della proposta](../resources/js/components/admin/ShopOffer.vue) è condiviso da creazione e scheda commerciale. Il [servizio abbonamenti](../internal/shops/subscription.go) rilegge la revisione pubblicata, calcola l'offerta, verifica il totale confermato e conserva la copia delle condizioni. I listini privati sono utilizzabili dal proprietario.
- Il registro aggiunge la copia concordata alla richiesta asincrona e conserva lo storico per ID negozio. Il contratto viene scritto insieme al negozio. Resta il comportamento esistente per le creazioni interrotte, senza riavvio automatico del provisioning. Le richieste programmate sono conservate a parte nel contratto con un ID univoco. La versione della scheda protegge da conferme ripetute.
- Le date sono inclusive UTC. Il mese di rinnovo mantiene il giorno di partenza quando possibile. Se manca quel giorno il periodo si chiude a fine mese. Una scadenza manuale può abbreviare il primo periodo. La prova non consuma le mensilità promozionali. L'adesione alla promozione dipende dalla data iniziale.
- Il [collaudo HTTP](../network_test.go) copre anteprima, soglia fuori listino, creazione personalizzata, conservazione della revisione al rinnovo, rifiuto della revisione obsoleta, cambio programmato, annullamento, cambio immediato, conteggio per revisione e quote. I [test diretti](../internal/shops/subscription_test.go) coprono cambio alla decorrenza, fine mese, anno bisestile, prova e fine promozione. Il [test Chromium](../tests/shop-console.mjs) usa risposte simulate a 375 e 1440 pixel. Vedi anche la [guida operativa](negozi.md#creare-un-negozio-con-condizioni-personalizzate).
- La fase 4 estende i controlli a prodotti e amministratori. La fase 5 applica i cambi di modulo e la funzione di importazione Koala. Per l'assegnazione contrattuale sui server remoti serve la fase 6.

## Fase 4 — Misurazione e applicazione dei limiti

**Obiettivo** — Rendere effettive le quote anche per operazioni concorrenti o massive.

| Risorsa | Regola proposta | Punti da coprire |
|---|---|---|
| Media | Riutilizzare MiB e avviso al 90%. 1 GiB = 1.024 MiB. Zero significa illimitato nel formato esistente | Upload, copie private, import, cestino. Escludere media condivisi secondo la [regola vigente](negozi.md#quota-media-per-negozio) |
| Prodotti | Contare schede non eliminate, incluse bozze e disattivate. Varianti escluse | Creazione, duplicazione, ripristino, import Koala, catalogo centrale e processi in coda |
| Amministratori | Contare proprietario, utenti abilitati e posti riservati da inviti validi, senza doppio conteggio. Escludere assistenza temporanea | Creazione, invito, accettazione, riattivazione e revoca |

- Applicare una copia locale versionata delle regole. Il negozio continua a usare l'ultima configurazione valida durante un'interruzione del centrale. Controllare capacità e scrittura in modo atomico per risorsa, con prenotazione e rilascio per import lunghi.
- Per un downgrade oltre soglia mostrare l'eccedenza. Proporre rinvio oppure conferma esplicita con blocco dei soli incrementi. Consentire riduzioni, modifiche senza incremento, accesso del proprietario e vendita dei prodotti esistenti. Nessuna cancellazione automatica.
- Mostrare consumo, residuo, data della misurazione ed eventuale dato indisponibile. Ricontrollare i consumi alla decorrenza. Non trattare un errore di misura come consumo zero.

**Verifica** — Con un solo posto libero e due scritture concorrenti ne riesce una. Testare import interrotto e ripreso, passaggio a illimitato, spazio condiviso, riduzione oltre soglia e ritorno sotto limite.

### Esito della fase 4

- Nei negozi gestiti locali la migrazione 145 introduce contatori PostgreSQL per prodotti e amministratori. All’apertura il centrale inizializza i contatori mancanti dai dati esistenti e riallinea le regole alla versione contrattuale. Le scritture successive usano i controlli locali. La quota media continua a usare il blocco sul filesystem.
- Ogni scheda importata impegna il posto nella stessa transazione della scrittura. Il rollback lo libera. Koala conserva la riga in attesa e il catalogo centrale segnala il limite. Le nuove proposte standard prevedono soglie bloccanti. Le revisioni pubblicate e gli accordi esistenti mantengono le proprie condizioni.
- La [scheda consumi](negozi.md#consumi-e-riduzioni-di-quota) confronta consumi e proposta. Il centrale conserva la conferma di eventuali eccedenze per il cambio programmato e verifica le riduzioni alla decorrenza.
- Verificati localmente concorrenza sull’ultimo posto, migrazione con dati, riduzioni, illimitato, pausa e ripresa, amministratori, quota media e console desktop e mobile.

## Fase 5 — Moduli e applicazione coordinata del piano

**Obiettivo** — Allineare contratto e negozio con una procedura riprendibile.

Alla prima creazione e ai cambi successivi applicare i valori effettivi del negozio, comprese le funzioni disattivate. Verificarli nell'interfaccia, nelle operazioni lato server e nei processi in coda. Una funzione disattivata deve restare inaccessibile anche tramite richiesta diretta. La verifica finale confronta il negozio con la proposta confermata, inclusi gli scostamenti dal piano originale.

1. Calcolare differenze tra inclusioni, extra, eccezioni e moduli attivi. Mostrare eventuali assegnazioni manuali preesistenti e richiedere una scelta prima di rimuoverle.
2. Verificare nodo, versione, pacchetti, dipendenze, credenziali necessarie e lavori in corso. Per i pagamenti distinguere diritto incluso, configurazione del commerciante e operatività. Mai abilitare incassi senza configurazione valida.
3. Registrare la richiesta e serializzare le operazioni per negozio. Riutilizzare [ChangeModules](../internal/shops/manage.go) e la gestione delle quote rispettando i lock esistenti. Avviare i worker dedicati richiesti dal modulo e verificarne la salute. Evitare doppi avvii nei tentativi successivi.
4. Prima di disattivare verificare import attivi, carrelli configurati, ordini, allegati e pagamenti pendenti. Se manca una modalità sicura, rinviare la rimozione e indicare il motivo. Conservare dati e storico.
5. Verificare lo stato effettivo prima di confermare il passaggio. Per operazioni parziali registrare i passi riusciti, ripristinare dove sicuro oppure mostrare **Da riallineare** con ripresa dello stesso intervento. Non dichiarare conclusa una modifica incompleta.
6. Far elaborare le decorrenze da un processo pianificato con controllo della revisione. Anche il comando manuale sui moduli deve verificare il contratto o registrare una deroga autorizzata.

**Verifica** — Start → Pro → Business e ritorno, pacchetto mancante, credenziali assenti, errore dopo applicazione quota, worker fermo e ripresa dopo riavvio. Verificare sul negozio configuratore, carrello, checkout e storico ordini.

### Esito della fase 5

- Il contratto locale applica le inclusioni effettive e le eccezioni. Il comando manuale protegge la composizione concordata. La [scheda contratto](negozi.md#moduli-e-funzioni-del-contratto-locale) espone aggiunte, rimozioni, conferma e ripresa.
- La prima funzione configurabile è `koalaImport`. L’assenza di una scelta esplicita conserva il comportamento precedente. Il connettore disabilitato resta escluso dai processi del negozio. Le richieste dirette e la coda verificano la disponibilità.
- Il registro `managed_plan_changes` conserva la richiesta con versione del contratto e revisione dei moduli. La procedura riusa il blocco del dominio e la procedura di cambio moduli. Prepara la nuova istanza con le quote precedenti, poi aggiorna contratto, assegnazioni e storico nella stessa scrittura del registro. Il database del negozio e il filesystem hanno meccanismi di ripristino separati.
- Gli stati `requested` e `prepared` consentono di riprovare la proposta. Con `registered` il contratto è già stato registrato e manca la verifica dei processi. Solo dopo il riscontro del negozio l’intervento passa a `complete`. I servizi condivisi devono essere disponibili sul nodo. L’assegnazione non installa pacchetti.
- Prove locali su passaggi Start → Pro → Business → Start, accesso diretto, coda Koala, pacchetto assente, errore di registrazione dopo il cambio quota, riavvio e ripresa senza duplicati. La fase 6 copre i nodi remoti.

## Fase 6 — Nodi remoti, backup e rilascio

**Obiettivo** — Usare lo stesso flusso su una VPS e su più nodi.

- Il centrale che gestisce l'offerta invia al nodo proprietario le condizioni approvate e la revisione tramite il [canale amministrativo esistente](../internal/shops/remote_admin.go). Il nodo verifica identità, generazione di assegnazione e compatibilità. Rifiutare cambi che un agente precedente applicherebbe solo in parte.
- Gestire timeout con esito incerto rileggendo lo stato prima di riprovare. Coordinare aggiornamenti con trasferimenti, ripristini e rimozioni. Conservare contratto e richieste pendenti sul nodo attivo, impedendo esecuzioni dalla copia inattiva.
- Includere listino, revisioni e storico nel backup del registro. Verificare anche il ripristino del singolo negozio senza listino disponibile, usando le condizioni salvate e segnalando riferimenti mancanti.
- Aggiungere filtri per versione, prova, rinnovo, superamento soglie e anomalie. Mostrare canone contrattuale distinto da importi incassati. Esporre nella pagina pubblica solo le revisioni visibili, senza deroghe e dati cliente.

**Verifica** — Simulare nodo irraggiungibile, risposta persa, trasferimento prima del rinnovo e ripristino da backup precedente. Un solo contratto attivo per negozio. Nessuna doppia applicazione o divulgazione di prezzi privati.

### Esito della fase 6 in locale

- [x] Console unica per contratto, consumi e storico. Filtri per revisione,
  prova, cambio al rinnovo, eccedenze e anomalie. Controllo della pagina
  pubblica con bozza, revisione visibile e revisione privata.
- [x] Prova su due nodi con PostgreSQL temporanei. Creazione remota a 99 €,
  modifica a 95 €, rifiuto della seconda scrittura con versione superata,
  trasferimento prima del rinnovo e controllo dello storico. La vecchia
  assegnazione viene rifiutata.
- [x] Simulazione di agente irraggiungibile e risposta persa sul socket.
  La rilettura deve restituire lo stesso identificativo dell’operazione.
- [x] Ripristino del singolo negozio senza listino e segnalazione della
  revisione mancante. Ripristino del registro da Restic con `pg_restore`
  su database vuoto e lettura delle condizioni storiche.
- [x] Chromium a 375 e 1440 pixel con risposte HTTP simulate per console e
  listino. Verificata anche la scelta del nodo durante la creazione.
- [x] Verificati blocco dei comandi remoti e rifiuto delle schede precedenti
  al ripristino. Superati `go vet ./...`, `go test ./...`, `bash scripts/test-transfer.sh`,
  `npm run types:check`, `npm run check` e `npm run build`.
- [x] Audit e attivazione del 22 dicembre sulla porta 8000 di OrbStack.
  La preview firmata `0.4.0-dev.288` proviene dalla copia di lavoro locale
  basata su `b8cc289`, con modifiche non committate. Verificati backup,
  registro da 23 a 27, otto servizi, impronta dei processi e asset serviti.
  Un negozio controllato senza errori. Nessun piano pubblicato o assegnato
  durante il rilascio. Chromium ha verificato la landing e il reindirizzamento
  al login. Il test di vendita a 199 € con entrambi i moduli è stato eseguito
  su nodi temporanei.
- [x] Regressioni dei punti 1–8 del report. Su due nodi temporanei sono stati
  verificati il cambio automatico con orario simulato, il trasferimento
  consentito dopo il rifiuto, la lettura concorrente e il recupero delle quote
  dopo un errore al commit. Il test del listino verifica che, in caso di errore,
  la pagina conservi i contenuti personalizzati e nasconda le offerte fino al
  riallineamento. Il centrale riprova ogni 30 secondi.
- [x] Preview firmata `0.4.0-dev.289` attivata il 22 dicembre sulla porta 8000
  dalla copia di lavoro locale. Verificati backup, otto servizi, impronta di
  quattro processi, risposte HTTP e asset di Piani e Negozi. Un negozio
  controllato senza errori. Nessun piano creato o assegnato durante il rilascio.
- [x] Preview firmata `0.4.0-dev.290` attivata il 22 dicembre sulla porta 8000.
  Recupero automatico dopo esito incerto del salvataggio. Il [test su due nodi](../transfer_test.go)
  trattiene la scrittura oltre il termine della verifica e controlla quote,
  versione e storico. La scheda superata viene respinta. Una seconda prova
  copre il riallineamento alla scrittura con memoria obsoleta. Verificati
  otto servizi, binari, asset e un negozio senza errori.
- [x] Audit finale della creazione remota. Il [test SSH](../transfer_test.go)
  scarta la risposta del nodo dopo la creazione e verifica che il centrale
  colleghi il dominio solo dopo aver riconosciuto l’operazione. Il preventivo
  permette di rimuovere Koala insieme alla funzione di importazione ereditata.
- [ ] Attivazione su una release di esercizio, verifica del primo negozio e
  apertura progressiva su ulteriori nodi. Vedi la [guida operativa](negozi.md#contratti-su-più-server-e-ripristino).

## Ordine di consegna e collaudo

- **Fasi 1–2** — Listino utilizzabile nel centrale. Nessun effetto sui negozi.
- **Fase 3** — Assegnazione commerciale e simulazione dei cambi. I contratti esistenti restano invariati fino alla conferma.
- **Fasi 4–5** — Attivazione controllata su un negozio locale di prova. Verificare prima una singola VPS. Tenere disabilitati i cambi remoti finché non superano la fase 6.
- **Fase 6** — Collaudo multi-VPS e apertura progressiva. Prima del rilascio verificare backup, ripristino e disattivazione dei nuovi comandi mantenendo le ultime condizioni operative valide.

Per ogni fase aggiornare questa checklist con esito, prove e problemi aperti. Eseguire i test Go pertinenti, i controlli TypeScript e la build quando cambia l'interfaccia, più prove browser sui flussi modificati. Prima dell'attivazione completa eseguire `go test ./...`, `go vet ./...`, `npm run types:check`, `npm run check` e `npm run build`. Documentare separatamente verifiche locali, eventuale pubblicazione Git e release effettivamente collaudata su OrbStack.
