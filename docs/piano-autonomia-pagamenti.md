# Stripe e PayPal gestiti dal proprietario del negozio

Piano e criteri iniziali per RetePromo Shop Go, a partire da `0a44128`. La [guida operativa](pagamenti-proprietario.md) descrive il comportamento implementato e i limiti del collaudo. La diagnosi seguente riguarda la base di partenza. La prima versione mantiene credenziali proprie per negozio, Stripe Checkout ed Elements, PayPal con reindirizzamento e i flussi di incasso e rimborso attuali.

## Obiettivo e responsabilità

Il centrale installa il pacchetto sul nodo e assegna il servizio. Il commerciante collega il proprio conto in **Vendite → Pagamenti** usando la propria password di amministratore. Il metodo diventa visibile ai clienti solo quando il proprietario lo attiva esplicitamente e i controlli del checkout hanno esito positivo.

| Operazione | Centrale | Proprietario locale | Altri amministratori e assistenza |
|---|---|---|---|
| Installare pacchetti, assegnare e sospendere | Sì | No | No |
| Configurare durante allestimento assistito | Sì, dal centrale, con tracciamento | Dopo la presa in carico | No |
| Collegare, verificare, sostituire le chiavi dopo la consegna | No | Sì, con conferma personale | No |
| Leggere segreti già salvati | No | Un campo per volta con password | No |
| Consultare stato e problemi | Stato tecnico | Stato e identificativo mascherato | Solo informazioni operative secondo permessi |
| Gestire nome, paesi, istruzioni e ordinamento | Dal negozio secondo permessi | Sì | Secondo permessi attuali |
| Abilitare incassi online o cambiare ambiente | No | Sì | No |
| Gestire ordini e rimborsi | Secondo permessi del negozio | Secondo permessi del negozio | Nessun nuovo privilegio |

La sospensione deve bloccare nuovi pagamenti. Prima di ritirare il processo verificare le operazioni aperte e preservare la riconciliazione. Distinguere sospensione, rimozione dell'assegnazione e cancellazione delle credenziali. La cancellazione definitiva resta fuori dalla prima versione.

## Diagnosi sul codice

1. **Accesso** — `routes/web.go` protegge le operazioni di rete con `RequireOwner` e `requireNetwork`. Anche `localManagement` esclude i negozi gestiti. `handlers/admin/shops/management.go` verifica la password centrale. Mantenere queste barriere. La sessione di assistenza può assumere l'identità del proprietario in `support/adminaccess/support.go`. Un controllo del solo ruolo sarebbe insufficiente.
2. **Allestimento** — `internal/shops/assistance.go` ritira le credenziali iniziali al completamento della consegna. Per distinguere l'allestimento usare lo stato assistito effettivo e la conferma del negozio. Una data di consegna assente da sola non identifica un negozio assistito. Verificare anche la finestra tra cambio password e aggiornamento del registro.
3. **Assegnazione** — `checkKeys` e `checkPayPal` richiedono credenziali utilizzabili quando il modulo è selezionato. `network.go` tenta la connessione dei moduli selezionati. `Contract.Included` descrive il contratto, mentre `Store.Modules` governa il funzionamento. Evitare di trasformare implicitamente i contratti esistenti in autorizzazioni.
4. **Processi** — `shop_runtime.go`, `shop_process.go` e `services/services.go` isolano il negozio dal registro. Il negozio riceve un client dedicato. Le credenziali cifrate risiedono nel registro del nodo. Conservare questa separazione.
5. **Riavvio** — `Network.Handler` conta le richieste in corso. `ChangeModules` chiama `stopStore`, che aspetta la conclusione delle richieste. Se il salvataggio del negozio attende il proprio riavvio, si crea un'attesa circolare. Anche una verifica sincrona che acquisisse un blocco detenuto da chi aspetta il negozio potrebbe bloccarsi.
6. **Nodi** — `remote_admin.go` trasporta già dati PayPal, senza un campo analogo per Stripe. PayPal controlla il conto anche presso i nodi collegati. `uniqueStripe` confronta gli esercizi locali. Serve un coordinamento comune, anche per due richieste simultanee da nodi diversi.
7. **Ordini** — `internal/deploymentdb/payments.go` blocca operazioni aperte e rimborsi pendenti o in revisione. Un ordine pagato può comunque essere ancora rimborsabile. `support/checkout/refunds.go` richiede la stessa identità di conto e ambiente registrata nel pagamento. Sostituirla può rendere impossibile il rimborso dello storico.

## Decisioni proposte

### 1. Separare assegnazione e collegamento

Usare `Modules` come elenco esplicito delle assegnazioni già incluso in inventario, storico, trasferimenti e backup. Un provider assegnato privo di credenziali resta **Da configurare** e il nodo non avvia il gateway. La revoca rimuove il modulo e conserva le chiavi cifrate. La riassegnazione può ripristinare lo stesso collegamento. Richiedere il pacchetto sul nodo competente.

### 2. Interfaccia e permessi

In **Vendite → Pagamenti** mostrare una scheda per ciascun provider concesso, anche a negozio vuoto. Distinguere stato del collegamento, ambiente, ricezione webhook e visibilità al checkout. Mostrare URL copiabile prodotto dal server, data dell'ultima verifica, identificativo mascherato e motivo di un eventuale blocco.

- **Stripe** — ID conto, chiave segreta, segreto di firma webhook, chiave pubblicabile per Elements. Rilevare Test o Live dalle chiavi e impedire combinazioni discordanti. Conservare il checkout ospitato quando manca la chiave pubblicabile.
- **PayPal** — Sandbox o Live, Merchant ID, Client ID, Client Secret, Webhook ID. Riutilizzare i campi di `PayPalSettings.vue` e il calcolo server dell'eventuale tunnel autorizzato per i soli test locali.
- **Azioni** — Configura, Verifica connessione, Salva, Aggiorna credenziali, Attiva al checkout, Sospendi. Una modifica azzera il precedente esito di verifica. Dopo un cambio ambiente richiedere nuova attivazione. Mostrare un avviso chiaro quando l'acquirente userebbe fondi simulati.

Introdurre risorse dedicate nella sezione amministrativa del negozio. Ogni azione sensibile richiede proprietario attivo, sessione diretta senza assistenza, conferma password locale, CSRF, limiti di frequenza e controllo della revisione. Controllare anche le rotte esistenti di modifica del metodo e le operazioni centrali e remote per impedire percorsi alternativi. Dopo la consegna il centrale conserva il controllo commerciale. L'eventuale aiuto tecnico non autorizza la sostituzione del beneficiario.

### 3. Applicazione sul nodo

1. Il negozio valida la richiesta e conferma l'identità. Il server ricava il negozio dalla sessione e dal processo. Il browser non può scegliere dominio, nodo, ID di un altro negozio o indirizzo di destinazione del webhook.
2. Usare un canale locale dedicato tra processo negozio e gestore del nodo, con identità vincolata al singolo negozio e alla generazione dell'istanza. Esporre solo le operazioni necessarie. Non consegnare al negozio la chiave di rete né l'accesso al database centrale. Nel funzionamento senza isolamento usare lo stesso contratto interno.
3. Il gestore accetta la proposta con ID univoco e revisione attesa. Restituisce una risposta di presa in carico prima di attendere blocchi o riavvii. Il pannello segue lo stato con richieste brevi e tollera indisponibilità durante il riavvio. Nessun segreto nelle risposte, nelle proprietà Inertia, nella cronologia browser, nei log o nelle code generiche.
4. Conservare la proposta solo sul nodo in forma cifrata e con scadenza breve. Le verifiche senza salvataggio non cambiano la configurazione. Il salvataggio ripete la verifica. Prima di applicare ricontrollare proprietario e versione di accesso, consegna, concessione, revisione, nodo, trasferimenti e pacchetto. Scartare proposte obsolete o già applicate.
5. Prenotare centralmente l'identità del conto prima dell'applicazione usando impronte protette, senza trasmettere le chiavi al pannello centrale. Serializzare le assegnazioni concorrenti, incluse quelle durante l'allestimento. Se il coordinatore non è disponibile sospendere le nuove associazioni, lasciando operativi i collegamenti validi.
6. Riutilizzare il percorso di cambio moduli per arrestare solo il negozio coinvolto, ricontrollare le operazioni economiche, avviare il candidato, salvare configurazione e revisione e pubblicare l'istanza. Se qualcosa fallisce riprendere la versione precedente. Gestire l'interruzione tra commit locale e conferma centrale con riconciliazione della prenotazione. Mai riavviare due volte per lo stesso invio.
7. Registrare attore e provenienza, negozio, provider, ambiente, azione, revisione, esito e data. Separare gli ID degli utenti del negozio dagli ID centrali. Escludere segreti e corpi delle richieste. Eliminare i dati temporanei dopo l'esito o la scadenza.

### 4. Controlli economici

- PayPal dispone già di verifica OAuth, URL ed eventi del webhook. Distinguere il controllo del collegamento dalla verifica del beneficiario sull'ordine prima della cattura. Gestire webhook non più presenti anche quando sono conservate credenziali di un modulo disattivato.
- Per Stripe esporre tramite il contratto di verifica del modulo il controllo remoto dell'account che oggi avviene durante le operazioni. Distinguere **Conto verificato** da **Firma webhook verificata**. La seconda richiede un evento valido per l'endpoint e la configurazione correnti. Una rotazione invalida la prova precedente. Segnalare i pacchetti privi della nuova capacità.
- Consentire il cambio di conto o ambiente con conferma esplicita solo senza lavoro aperto. Conservare i rimborsi nel gestionale per il conto compatibile. Per le altre operazioni rimandare al conto originario presso il provider. Non segnare automaticamente come rimborsati gli ordini storici.
- In produzione richiedere HTTPS e indirizzi attendibili. Respingere modifiche durante trasferimento, rimozione, incompatibilità del pacchetto e revisione economica. Conservare il controllo del conto e dell'importo nel checkout.

Per la verifica dei provider e la conferma dell’identità consultare [Stripe Webhooks](https://docs.stripe.com/events/manage-webhook-endpoints), [PayPal Webhooks](https://developer.paypal.com/api/webhooks/v1), [OWASP Authentication](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html).

## Fasi e criteri di uscita

| Fase | Intervento | Prova necessaria prima di proseguire |
|---|---|---|
| 1 | Registro, concessioni, compatibilità, consegna e permessi | Un negozio esistente conserva gli incassi. Uno nuovo riceve entrambi i provider senza chiavi e senza esporli in vetrina. Un modulo revocato resta revocato. |
| 2 | Canale privato, operazioni idempotenti, coordinamento nodi e recupero | Due negozi non possono registrare lo stesso conto. Un doppio invio, un riavvio o un nodo irraggiungibile non perdono la configurazione precedente. |
| 3 | Verifica dei due provider, rotazioni e protezioni dello storico | Verificare chiavi errate, cambio conto confermato, webhook PayPal errato e blocco delle operazioni aperte. Nessun pagamento di prova parte da Verifica. |
| 4 | Pannello del negozio, allestimento centrale e gestione remota | Un proprietario completa la configurazione senza credenziali centrali. Collaboratore e supporto vengono respinti anche inviando direttamente le richieste. Verifica a 375 e 1440 pixel. |
| 5 | Migrazione su copia isolata, trasferimento, backup, ripristino e prove sulla 8000 | Provare entrambi i provider nello stesso negozio, locale e remoto. Verificare ospite, registrato, annullamento, ripresa, chiusura browser, duplicati, rimborso interno ed esterno e sospensione. |
| 6 | Attivazione progressiva e guide | Aggiornare nodi e pacchetti compatibili, abilitare prima un negozio pilota e verificare lo storico. Predisporre disattivazione della nuova interfaccia mantenendo incassi e rimborsi esistenti. |

A ogni fase verificare il diff e i test pertinenti prima del Git update. Prima del pilota eseguire suite Go completa, race test mirati, vet, controlli TypeScript e frontend, build SSR e prove di rete su nodi isolati. Per il rollback dopo una migrazione usare una versione compatibile con il registro aggiornato. Non ripristinare un archivio precedente sopra transazioni successive.

## Prove da eseguire su dati isolati

| Caso | Risultato osservabile |
|---|---|
| Due proprietari su nodi differenti salvano nello stesso momento il medesimo conto | Una sola associazione confermata. L'altro negozio riceve un errore senza conoscere identità o dominio del primo. |
| Un utente modifica dominio, ID negozio o ID operazione nella richiesta | Nessuna lettura o scrittura fuori dal negozio autenticato. |
| Assistenza aperta come proprietario, password iniziale appena ritirata o ruolo revocato durante il salvataggio | Le richieste non autorizzate falliscono anche se la pagina era già aperta. |
| Il nodo si arresta dopo avere salvato le chiavi e prima della conferma centrale | Al riavvio la revisione e lo stato del registro consentono di completare o annullare la prenotazione senza doppia assegnazione. |
| Aggiornamento di PayPal mentre Stripe ha un ordine aperto | Il controllo economico riguarda il solo provider modificato. La sessione Stripe deve poter riprendere dopo il riavvio. |
| Credenziali precedentemente valide ma webhook ritirato | Riconnessione bloccata con istruzioni per creare il nuovo endpoint. La sola presenza di chiavi cifrate non vale come verifica. |
| Credenziali salvate prima della consegna | Il proprietario può conservarle o sostituirle rispettando i vincoli sul beneficiario. Se il centrale ha conosciuto le chiavi, raccomandare la rotazione presso il provider alla consegna. |
| Ispezione delle risposte, dei log, dei messaggi di errore e dei backup | Nessuna chiave segreta in chiaro. I backup completi conservano solo i dati cifrati previsti e non ripristinano richieste di modifica scadute. |

## Esito atteso del collaudo

Un negozio consegnato, senza accesso al centrale, collega entrambi i provider con le proprie chiavi, incassa e rimborsa. Le operazioni restano attribuite al negozio corretto. Il centrale può vedere lo stato e sospendere nuove vendite senza leggere i segreti nell'interfaccia. Nessun nuovo collegamento eredita un vecchio webhook temporaneo. Il collaudo Sandbox già svolto copre il flusso economico PayPal precedente, non ancora l'autonomia del proprietario.
