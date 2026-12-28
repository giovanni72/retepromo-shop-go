# Retepromo Go SaaS

L’installazione di partenza rimane un negozio completo. Quando abiliti il centrale,
il proprietario trova **Negozi** nel pannello e può creare altri negozi. La vetrina
centrale conserva nome, catalogo, clienti, ordini e impostazioni. Con
`SHOPS_ENABLED=false` resta disponibile il funzionamento a negozio singolo.

Per configurare catalogo, prezzi, checkout e ordini dopo la creazione, usa
la [guida del negozio](guida-negozio.md). Per compilare e installare il
modulo di stampa nel centrale, consulta la [guida al configuratore](configuratore.md).

## Creare un negozio

1. Apri **Negozi** (`/admin/shops`) come proprietario del centrale.
2. Inserisci il nome, il dominio completo, per esempio `negozio.esempio.it` o
   `cliente.it`, e l’email del primo proprietario. Ometti protocollo, porta e percorso.
3. Scegli chi configura il negozio e i moduli da abilitare. Senza moduli è
   disponibile la vendita ordinaria. Conferma con la tua password del centrale.
4. Verifica dominio, DNS e HTTPS prima di usare i link. Verifica anche il trasporto SMTP del centrale. Trasmetti i codici manuali tramite un canale riservato.

Il centrale risponde HTTP 202 e prepara il negozio in background. Il pannello
mostra lo stato. Se chiudi la pagina, torna in **Negozi → Panoramica**.
L’esito persiste nel registro. Il risultato con codice o password si ritira una
volta entro cinque minuti, poi usa le azioni di accesso del negozio. Se il
processo si interrompe, al riavvio la creazione risulta completata quando il
dominio è registrato, altrimenti interrotta. Verifica eventuali risorse residue
prima di riprovare. Le operazioni sullo stesso dominio sono serializzate.
Durante l’eliminazione puoi continuare a gestire gli altri domini.

### Il cliente

Con **Il cliente** la spunta predefinita invia dal centrale un link monouso di 24 ore alla fine della creazione. Con **Noi per il cliente** il primo invio si propone solo alla consegna e apre la scelta della password. Il dettaglio mostra lo storico degli invii e permette di riprovare. L’accettazione SMTP non conferma la presa in carico. Ogni nuovo invito o codice invalida il precedente anche se l’invio fallisce. Se il cliente ha chiuso la pagina prima di completare, può riaprire l’email. Non vengono inviate password.

Per la modalità manuale deseleziona l’invio. Consegna il link a `/setup` e il codice monouso valido un’ora. Il cliente sceglie
nome, password, lingue e se installare il catalogo dimostrativo. L’email è quella
indicata dal centrale e resta nascosta nella pagina pubblica. Puoi rigenerare il codice fino al completamento del setup.

### Noi per il cliente

1. Inserisci il nome del proprietario, scegli la lingua principale e, se serve,
   abilita la seconda lingua e il catalogo dimostrativo. Premi **Crea e configura**.
2. In **Da consegnare** scegli **Mostra credenziali** e conferma con la
   password del centrale. Per un minuto vedrai l’email, la password iniziale
   e il collegamento al pannello. Puoi ripetere l’operazione anche dopo un riavvio.
   Le nuove password iniziali sono casuali, cifrate nel registro con AES-GCM
   e valide 24 ore dalla generazione. La visualizzazione non rinnova la scadenza.
   Per password scadute e negozi con la procedura precedente serve una seconda conferma
   per sostituire la vecchia password iniziale. Il codice di consegna resta valido.
   Durante il setup evita di cambiare email o password del proprietario perché
   queste modifiche chiudono la possibilità di consegna dal centrale.
3. In **Negozi**, scegli **Consegna al cliente** e conferma con la password
   del centrale. Lascia attiva la spunta per l’invio automatico. Se la disattivi, comunica al cliente il link a `/admin/reset`, l’email di accesso
   e il codice monouso valido 30 minuti. Ogni rigenerazione invalida il codice
   precedente. Per i negozi precedenti la vecchia password resta valida fino alla sostituzione o alla consegna.
4. Il link di consegna apre la scelta della password anche se nello stesso browser
   è ancora aperta la sessione iniziale del negozio con **Primi passi**.
   L'apertura del link da sola non completa la consegna.
   Il cliente salva la password e accede da `/admin/login`. Le sessioni iniziali
   vengono revocate. Ricaricando la lista lo stato passa da **Da consegnare**
   a **Configurato** e non puoi più generare codici di consegna.

Lo stato **Non disponibile** indica un problema di inizializzazione. Verifica
servizio, credenziali, database e media del negozio prima di riavviare.

## Primo accesso e Primi passi

Durante la configurazione **Noi per il cliente** e nelle sessioni di assistenza, la dashboard mostra **Primi passi** anche se il cliente ha nascosto il riquadro. Chi configura il negozio condivide i progressi con il proprietario, compresi il logo saltato e la verifica fiscale. Solo il cliente può nascondere o ripristinare il riquadro per il proprio account.

Il benvenuto è riservato al primo proprietario. Dopo la consegna, **Continua la configurazione** apre la prima attività incompleta. Se è tutto pronto, **Rivedi Primi passi** apre il riepilogo. Nel percorso autonomo il benvenuto propone di inserire i dati aziendali. I collaboratori e i negozi configurati prima dell’introduzione di Primi passi restano esclusi.

**Primi passi** nella dashboard mostra otto attività. La creazione è già completata. Per i contatti servono nome del negozio, ragione sociale ed email. Il proprietario può saltare il logo e confermare la verifica fiscale. Il controllo email cerca un test SMTP riuscito con la configurazione corrente. Spedizioni e pagamenti devono coprire almeno un paese comune abilitato. Il primo prodotto pubblicato esclude il catalogo dimostrativo iniziale.

Aprendo un’attività dal benvenuto o da **Primi passi** trovi le istruzioni nella pagina di lavoro. Dopo il salvataggio, **Prosegui** porta alla prima attività ancora da completare. Puoi saltare il logo o confermare la verifica fiscale direttamente nella guida. Per l’email di prova, la guida controlla l’esito ogni 5 secondi per un massimo di 2 minuti. Puoi sempre scegliere **Aggiorna stato**. **Torna a Primi passi** riapre il riepilogo.

Se hai già salvato un prodotto in bozza, **Continua la configurazione** riapre la bozza modificata più di recente, esclusi i prodotti demo iniziali. Controlla la classe fiscale in **Prezzo e disponibilità**, poi scegli **Organizzazione → Stato → Pubblicato** e salva.

Per il cliente il riquadro scompare quando tutte le attività risultano completate o saltate. **Nascondi suggerimenti** vale anche sugli altri dispositivi. Da **Impostazioni negozio → Primi passi** puoi rivedere la lista, ripristinare il logo saltato, riaprire la verifica fiscale e mostrare di nuovo le attività in dashboard. Il percorso non blocca le vendite.

## Entrare in assistenza

In **Negozi**, il proprietario del centrale può scegliere **Entra in assistenza**
per un negozio configurato o da consegnare. Il pannello si apre in una nuova
scheda con i permessi del primo proprietario attivo in ordine di ID. L’ingresso
sostituisce l’eventuale sessione amministrativa di quel negozio nello stesso
browser, anche nelle altre schede. Salva prima le modifiche in corso.

Conferma la password centrale e indica una motivazione senza dati sensibili.
Il codice è monouso e valido cinque minuti. La sessione dura al massimo 45 minuti
dall’emissione. Un nuovo codice o **Revoca assistenza** invalida il precedente
e la relativa sessione alla richiesta successiva. Dopo il cambio definitivo
delle credenziali il centrale rimuove il segreto iniziale alla verifica periodica
(ogni 30 secondi con negozio disponibile). Puoi entrare
anche se la password iniziale è scaduta. L’assistenza non la rinnova. La fascia
**Assistenza attiva** indica il negozio e il proprietario. Le modifiche sono
effettive e risultano a nome del proprietario. I log di servizio registrano
separatamente l’ID dell’amministratore centrale all’ingresso e all’uscita esplicita.

Usa **Termina assistenza** per disconnetterti dal negozio e chiudere la sua
scheda. La scheda del centrale resta aperta sulla pagina in cui stavi lavorando.
Se il browser impedisce la chiusura automatica, puoi chiudere la scheda dopo
la conferma di disconnessione. Chiudere la scheda con la X non disconnette
la sessione del negozio.

## Attivare il centrale su un singolo server

Prerequisiti verificati nel collaudo con PostgreSQL 17 e build frontend già
eseguita. Il database centrale deve essere già migrato e configurato. Prepara
un ruolo PostgreSQL di provisioning distinto dal normale utente web, con
`LOGIN CREATEDB CREATEROLE NOSUPERUSER`, accesso al database centrale e
permessi `USAGE, CREATE` sul suo schema `public`. Usa un cluster dedicato.
Limita i privilegi pubblici del database centrale e degli altri database del
cluster. L’account di provisioning ha poteri amministrativi sul cluster.
Tieni le sue credenziali fuori dal repository e dai file pubblici.

Imposta queste variabili nell’ambiente privato del server web centrale.

| Variabile | Valore |
| --- | --- |
| `APP_URL` | Origine pubblica del centrale, ad esempio `https://www.esempio.it` |
| `SHOPS_ENABLED` | `true` |
| `SHOPS_ROOT` | Percorso assoluto privato, esterno a `public`, permessi `0700` |
| `SHOPS_KEY` | Segreto casuale indipendente generato una volta con `openssl rand -hex 32` |
| `SHOPS_PROVISION_URL` | URL PostgreSQL del ruolo dedicato, con host, porta e database identici alla connessione di scrittura del centrale. Parametri ammessi `sslmode` e `sslrootcert` |

Conserva `SHOPS_KEY` in un backup riservato. Determina le chiavi applicative e
le password PostgreSQL dei negozi. Il registro conserva l’impronta e la generazione
del segreto in `public.managed_key_state`. Una chiave diversa blocca l’avvio.

Il centrale acquisisce due lock esclusivi su sessioni PostgreSQL indipendenti.
Per avviare un’altra istanza servono entrambi. Ogni cinque secondi il server
controlla le sessioni con timeout di tre secondi per verifica. Se ne perde una,
la ricrea mantenendo l’altra. Se perde entrambe o non riesce a confermare la
continuità del lock residuo, chiude HTTP ed esce. Prevedi un supervisore con
`Restart=on-failure`. Il centrale rimane un punto comune di disponibilità.
Ferma la vecchia release prima del primo passaggio a questa versione. Avvia il normale comando `serve` dopo la build. Mantieni i servizi
di coda e scheduler del negozio centrale.

Configura DNS, certificati e proxy per ogni dominio prima della consegna. Per
i sottodomini puoi predisporre un record wildcard. Il proxy deve preservare
l’header Host, con la porta pubblica se indicata in `APP_URL`. I negozi usano
lo stesso protocollo e la stessa porta del centrale. Tutte le richieste passano
per lo stesso server. Un host sconosciuto riceve HTTP 421. Per prove locali
usa nomi come `centrale.test:8000` e `uno.centrale.test:8000` risolti sullo
stesso indirizzo. Anche i controlli HTTP devono usare l’host corretto.

Con `SHOPS_ENABLED=true` nel file usato da `shop-release proxy-config`, i frammenti
nginx inoltrano `$http_host` e sovrascrivono gli header di provenienza. Rigenera
entrambi i frammenti dopo il cambio di modalità, limita i virtual host ai domini
autorizzati, verifica con `nginx -t` e ricarica nginx. In modalità singola
rimane l’origine fissa. Con `RELEASE_PROXY_CONFIG` configurato, il centrale e
i negozi si fidano soltanto di `127.0.0.1` e `::1`. Riserva il listener Go
al proxy. Con origine HTTPS le sessioni dei negozi richiedono sempre Secure.
Anche `SESSION_SECURE_COOKIE=true` sul centrale viene propagata.

## Rotazione della chiave di rete

1. Salva un backup coordinato di registro, ruoli, database, media e chiavi. Completa eventuali rimozioni sospese. La versione 4 del registro impedisce il riavvio di versioni che conoscono soltanto le prime tre migrazioni.
2. Ferma il servizio web SaaS. Conserva la vecchia `SHOPS_KEY` nell’ambiente del comando. Genera e conserva in un gestore di segreti una nuova chiave casuale indipendente di almeno 32 caratteri.
3. Fornisci la nuova chiave al solo processo del comando tramite `SHOPS_NEXT_KEY`. Esegui `./retepromo shops:rotate-key` con la configurazione della release e l’utente del servizio. Evita segreti negli argomenti o nella cronologia.
4. Dopo il successo sostituisci `SHOPS_KEY` nella configurazione privata e rimuovi `SHOPS_NEXT_KEY`. Riavvia e verifica tutti i domini e i moduli. Aggiorna i riferimenti di gestione aprendo nuovamente il pannello.

Il comando esige l’esclusiva e aggiorna in una transazione password PostgreSQL,
credenziali assistite, segreti Stripe e PayPal e impronta. Se la conferma del commit va
persa, controlla la generazione in `managed_key_state` prima di procedere.
Una rotazione completata richiede la nuova chiave. Il negozio accetta subito
solo firme e cookie generati con la chiave corrente. Avvisa i clienti che
devono autenticarsi di nuovo e richiedere nuovi link di verifica. I processi
HTTP non caricano lo storico in `APP_PREVIOUS_KEYS`. Fino al ritiro, i servizi
che decifrano le credenziali e il worker possono leggere i dati precedenti.

I link di attivazione della registrazione cliente sono token monouso. Prima
di avviare lo scheduler, ogni negozio ricifra i link in coda con la chiave
corrente della vetrina. Anche il ritiro esegue questo passaggio se il negozio
non è ancora ripartito. La scadenza originale di 24 ore resta invariata.

Durante la ricifratura, una conferma ancora valida che ha esaurito i tentativi
con un ultimo errore transitorio riceve altri otto tentativi. Lo storico resta
intatto. Un riavvio successivo con la stessa chiave non rinnova i tentativi.
Gli errori permanenti restano nel registro email. Se il link è già scaduto,
il cliente può richiedere una nuova conferma.

### Ritirare le chiavi precedenti

1. Prima della manutenzione esegui un backup coordinato di registro, database e
   configurazione privata. Archivia separatamente i segreti dei backup storici.
   Svuota le code completando i lavori e risolvi i job falliti.
2. Ferma web e scrittori. Esegui `./retepromo shops:retire-keys` con la nuova
   `SHOPS_KEY` e la stessa configurazione della rotazione. Richiede l'esclusiva.
3. Il comando ricifra le password SMTP, Koala e FTP e i link nelle ricevute,
   invalida le sessioni dei negozi interessati e rimuove lo storico cifrato dal
   registro. La transazione è per negozio. In caso di errore correggi la causa
   e ripeti il comando. I negozi completati sono già aggiornati e i dati
   ricifrati prima di un'interruzione rimangono leggibili.
4. Verifica che `SELECT count(*) FROM managed_shops WHERE previous_keys IS NOT NULL`
   restituisca zero. Riavvia i servizi e verifica tutti i domini. Dopo una
   compromissione revoca anche le credenziali esterne e valuta i backup e i
   log precedenti. Non riutilizzare una chiave di rete precedente.

La creazione e la rotazione dei ruoli PostgreSQL inviano al server un
verificatore SCRAM-SHA-256 con sale casuale. Proteggi anche i log DDL che
possono contenere il verificatore. Usa autenticazione PostgreSQL SCRAM.

## Dati e moduli

All’avvio il ruolo di provisioning applica in una transazione le migrazioni mancanti
del registro centrale. Le versioni sono in `public.managed_registry_migrations`,
i negozi in `public.managed_shops` e gli stati di creazione in `public.managed_provisioning`.
Un errore di accesso o di schema centrale impedisce l’avvio. Le righe con dominio,
identificativo o array dei moduli non validi vengono escluse e segnalate nel log.
La registrazione avviene solo dopo creazione del database da `template0`,
migrazioni e generazione del codice. Il ruolo e il database di ciascun negozio
hanno lo stesso identificativo casuale. I media risiedono sotto
`SHOPS_ROOT/<id>/media`. Le sessioni, le cache e le code usano il database
del rispettivo negozio. Per ogni negozio gestito il centrale avvia un unico
processo figlio `shop-runtime` che esegue vetrina, pannello amministrativo,
worker e scheduler. Il riavvio del processo coinvolge tutti e quattro.
Il centrale conserva routing, migrazioni,
gestione dell'account iniziale e controllo della rete. Un socket Unix dedicato
espone le operazioni del catalogo pubblico ai soli negozi abilitati.
Se un figlio termina,
il centrale ritenta dopo 1, 2, 4 secondi e così via fino a 30 secondi.
Il registro degli errori del singolo negozio raccoglie gli errori delle sue
applicazioni in `SHOPS_ROOT/<id>/error-journal`. Rispetta `ERROR_JOURNAL_ENABLED`
e `ERROR_JOURNAL_MAX_FILES`, mantenendo separato il percorso del centrale.

### Istruzioni visive nel centrale e nei negozi

Il titolare configura [le regole fotografiche di Remo](modulo-ai/README.md#istruzioni-visive) dal pannello del catalogo interessato. Le regole del centrale e le osservazioni sulle immagini rimangono nel database centrale. Ogni negozio ha testi, categorie, codici stampa e memoria delle osservazioni indipendenti, anche quando utilizza immagini condivise.

Per abilitare la funzione, aggiornare la base fino alla migrazione 174 e il modulo Assistente AI alla versione 1.9.1 sul nodo interessato. Su OrbStack aggiornare anche il [ponte oMLX](modulo-ai/README.md#collegamento-privato-della-preview-orbstack). Verificare l’assegnazione al negozio e il modello multimodale. Una sessione di assistenza non dà accesso a Remo.

### Isolamento dei processi Linux

Il valore predefinito `SHOPS_ISOLATION=linux` richiede binari Linux statici
(`CGO_ENABLED=0`), Bubblewrap con supporto per `--disable-userns`, namespace
utente abilitati, systemd utente con `XDG_RUNTIME_DIR` e controller cgroup v2
CPU, memoria e PID delegati. Avvia il servizio dalla directory della release
con `public/` disponibile. Verifica prima del passaggio sullo stesso host e
con lo stesso utente tramite `TEST_LINUX_ISOLATION=1 CGO_ENABLED=0 go test -count=1 ./internal/tenantbox`.
Per l'integrazione completa su Linux usa
`NETWORK_TEST_ISOLATION=linux CGO_ENABLED=0 bash scripts/test-shop-network.sh`.

Ogni processo ha namespace utente, PID e filesystem separati. L'UID interno
65534 è mappato sull'utente del servizio. Non vengono creati account Unix
permanenti. Il figlio vede i propri media e log, i file pubblici, il catalogo
condiviso in lettura e i moduli assegnati. La rete resta condivisa con l'host.
Stripe e PayPal hanno ciascuno una sandbox dedicata con 128 MiB e una CPU. Il servizio non ripiega
automaticamente sulla modalità di sviluppo se manca un prerequisito.

Solo per test e sviluppo HTTP su loopback, localhost o domini .test puoi
scegliere `SHOPS_ISOLATION=development`. Questa opzione disabilita sandbox e
quote del kernel. La suite portabile la seleziona esplicitamente.

Alla creazione puoi lasciare vuota la selezione o scegliere fra Configuratore
prodotti, Catalogo centrale, Stripe e PayPal, se disponibili.
Puoi assegnare Stripe e PayPal anche in seguito da **Gestisci moduli**.
Per ricevere pagamenti occorre configurare le credenziali del singolo negozio.
Il pannello verifica nuovamente la disponibilità dei moduli al salvataggio.
I negozi condividono i binari dei moduli abilitati sul server. L’accesso a Moduli, Aggiornamenti
e Negozi rimane al centrale. Il modulo Importazione Koala è riservato al centrale.
I negozi possono importare i prodotti pubblicati dal centrale tramite il modulo
Catalogo centrale. Le pagine e le azioni Koala restituiscono 404 nei negozi.
L’inventario moduli centrale resta accessibile per l’attivazione.

Ogni negozio utilizza credenziali Stripe e PayPal proprie.
I nuovi negozi ereditano SSR attivo anche senza un profilo esplicito. Nella [preview OrbStack](negozio-orbstack.md) controlla `INERTIA_SSR` e i profili dei negozi prima di interrogare il servizio SSR. Il trasporto mail iniziale scrive sul log.
La scheda del negozio verifica la configurazione SMTP. Per provare l’invio
apri le impostazioni email del negozio dal link e avvia il test manuale.
Prima dell’uso pubblico verifica SMTP, pagamenti, imposte e spedizioni
per ogni singolo negozio. Pianifica separatamente backup di database,
ruoli, registro, chiavi e media. Per un cluster dedicato è disponibile il [ripristino a freddo del nodo](rete-operativa.md#backup-coordinato-a-freddo).
In caso di interruzione forzata durante la creazione verifica eventuali
risorse non registrate prima di riprovare. In modalità multi-VPS, se un dominio
resta occupato dopo una creazione o un’eliminazione, usa
[Verifica assegnazione](rete-operativa.md#verifica-assegnazione) in **Infrastruttura**.

## Gestione di un negozio esistente

In **Negozi → Gestisci moduli** il proprietario centrale può spuntare le
funzioni da attivare e togliere la spunta a quelle da disattivare, anche prima
della configurazione, prima della consegna o dopo la consegna. Conferma con
la password centrale e **Salva modifiche**. Si riavvia soltanto il negozio
interessato. Se è indisponibile, le modifiche valgono dal prossimo avvio riuscito.
La pagina rifiuta modifiche basate su una revisione superata o su un negozio
eliminato e ricreato con lo stesso dominio. Anche l’azione dedicata a Catalogo
centrale verifica il riferimento del negozio e la revisione dei moduli. In caso
di conflitto ricarica l’elenco e ricontrolla le selezioni prima di confermare.

**Storico moduli** mostra la configurazione iniziale rilevata e le successive
variazioni con data, ora e ID del proprietario. Il registro salva assegnazioni e
storico nella stessa istruzione SQL. In `public.managed_module_history` registra
anche se sono cambiate le credenziali, senza riportarne i valori. Le disattivazioni conservano le impostazioni.
Puoi anche tornare alle sole funzioni di base.

| Modulo | Prima di disattivare |
| --- | --- |
| Configuratore prodotti | Attendi che i carrelli attivi con configurazioni siano completati o svuotati |
| Catalogo centrale | Le immagini e i prodotti importati restano disponibili. Il modulo è indipendente dal configuratore |
| Stripe e PayPal | Completa pagamenti e rimborsi aperti, inclusi quelli in revisione |

Il pannello centrale blocca la rimozione dei pacchetti assegnati. Per i moduli
condivisi blocca anche la disattivazione globale finché sono assegnati.

### PayPal per negozio

In **Gestisci moduli** assegna PayPal. Il proprietario del negozio può seguire la [guida a credenziali, webhook e rimborsi](paypal.md).
Puoi usare Stripe e PayPal insieme. I processi, i socket e le credenziali sono separati.

### Stripe per negozio

Installa il pacchetto Stripe verificato nel centrale. Puoi lasciarlo inattivo
nel centrale. Dopo aver creato il negozio scegli **Gestisci moduli → Stripe**.
Il proprietario apre [Vendite → Pagamenti](pagamenti-proprietario.md) nel negozio. Inserisce ID account dedicato, chiave segreta, segreto del webhook e,
per Elements, chiave pubblicabile. Usa l’indirizzo del negozio seguito da
`/api/payments/stripe/webhook`. Per le chiavi live serve HTTPS anche
alla riattivazione del modulo e al riavvio del servizio. Abilita il metodo
di pagamento nelle impostazioni del negozio. Il test locale di avvio controlla il
contratto del modulo e il formato delle chiavi. La validità remota delle chiavi
richiede il collegamento al provider.

Il servizio web avvia il binario installato con un processo, un socket privato e
un token distinti per negozio. Dopo l’avvio il supervisore verifica Stripe ogni
dieci secondi. Dopo tre controlli falliti o un’uscita inattesa riprova con
attesa progressiva da 1 a 30 secondi, verificando pacchetto e versione.
Se il pacchetto non corrisponde il pannello segnala il blocco e il journal
registra una sola segnalazione per episodio. Il supervisore ricontrolla ogni
30 secondi. Ripristina la versione approvata oppure usa l'aggiornamento dal
pannello Moduli del centrale che riavvia i servizi in modo coordinato.
Il registro centrale conserva le chiavi cifrate
con AES-GCM e una chiave derivata da `SHOPS_KEY` e dall’identificativo del negozio.
La riattivazione recupera la configurazione salvata. Per ruotare le chiavi o cambiare conto usa **Aggiorna credenziali o cambia conto** dopo avere sospeso il metodo. Per rimborsare pagamenti di un altro conto usa il pannello del provider originale. Conserva una copia separata
delle credenziali nel gestore dei segreti. Solo i nuovi backup completi firmati includono le chiavi Stripe cifrate.

**Elimina negozio** richiede il dominio esatto e la password del proprietario
centrale. L’operazione è definitiva. Scegli una delle tre opzioni.

| Scelta | Contenuto della nuova copia |
| --- | --- |
| Completo (predefinito) | Dump PostgreSQL, scheda e moduli in `shop.json`, cartella `media/` e immagini autorizzate in `shared-catalog/` |
| Solo database | Dump PostgreSQL in formato custom |
| Nessun backup | Elimina definitivamente anche i backup precedenti e le copie di trasferimento su tutti i nodi |

La rimozione elimina i file del negozio, compresi i media privati, i contatori
delle quote e i log in `error-journal/`. Se la pulizia fallisce, il negozio
rimane sospeso e puoi usare **Completa eliminazione** dopo aver risolto il problema.
Con **Nessun backup** il centrale contatta ogni nodo configurato. La cancellazione
riguarda solo l’ID del negozio confermato, anche quando il dominio è stato
riutilizzato. Comprende la directory privata con i backup di migrazione,
gli archivi completi e i dump in `deleted-backups/`, le copie di trasporto,
i database e i ruoli delle copie trattenute anche prima della loro scadenza.
Se un nodo manca, non risponde o non supporta la procedura, la cancellazione
resta in sospeso. Ripristina la connessione e scegli **Completa eliminazione**.
Le copie già cancellate non sono recuperabili. Le eliminazioni avviate prima
di questo aggiornamento mantengono la scelta originale.

Con **Completo** o **Solo database** rimangono i backup precedenti e le eventuali
copie di migrazione in `backups/`. Per tutte le modalità si conservano il
catalogo condiviso, il registro delle attività e i marcatori tecnici che
impediscono la riattivazione di trasferimenti tardivi. I backup generali del
centrale, gli archivi WAL e gli snapshot del provider hanno conservazione separata.
Con [Storage Box](storage-box.md) i nuovi punti dei negozi sono remoti. La scelta
Nessun backup rimuove anche i riferimenti Restic con tag ID del negozio,
senza cancellare i blocchi condivisi o gli snapshot esterni del provider.

Il servizio web deve trovare `pg_dump` e `pg_restore` nel PATH per le due
opzioni con backup. Senza repository il pannello mostra la directory privata sotto
`SHOPS_ROOT/deleted-backups/`. Proteggi queste copie e conserva separatamente
`SHOPS_KEY` e i pacchetti della release. Il codice applicativo è comune.
In **Backup e ripristino** puoi anche creare una copia completa senza eliminare il negozio.
La copia ferma temporaneamente il singolo negozio. Il nome firmato è riportato nello storico.
I nuovi archivi completi includono le credenziali cifrate, le versioni e le impronte dei pacchetti.
Il ripristino automatico richiede la stessa SHOPS_KEY e i medesimi pacchetti installati,
il dominio originale libero, database, ruolo e directory media assenti.
Conserva le vecchie chiavi separatamente e rinnova le copie dopo ogni rotazione.
Il sistema verifica la firma e il contenuto, ricrea ruolo e database, elimina sessioni e cache
e prepara il processo prima di pubblicare il negozio. Prima di procedere riconcilia pagamenti
e attività in coda con i servizi esterni. Le operazioni successive alla copia non sono incluse.
I vecchi archivi non firmati e le copie solo database richiedono ripristino manuale.
La copia locale occupa spazio sulla stessa macchina.

Il sistema ferma le richieste e i worker del negozio, verifica il dump con
`pg_restore` e controlla gli originali condivisi rispetto alla loro impronta SHA-256 nel backup
completo. Pubblica la copia prima di rimuovere database, ruolo, media privati
e registrazione. Un errore di backup interrompe la procedura. Se la rimozione
rimane in sospeso, risolvi eventuali connessioni aperte e ricarica **Negozi**.
Usa **Completa eliminazione**. Il sistema ricontrolla l’impronta SHA-256 della
copia originale. Durante l’attesa il negozio rimane offline anche dopo un riavvio.
La verifica dell’impronta si applica alle due modalità con backup.

## Aggiornamento automatico dei database

La procedura di attivazione aggiorna il database centrale. Dopo la lettura del
registro il centrale accetta richieste mentre controlla i database in parallelo.
Condivide tre posti tra avvii, riavvii e creazioni. Ogni apertura ha un limite
di dieci minuti. Un negozio in apertura risponde HTTP 503 fino a verifica completata.
Gli errori di apertura prima delle migrazioni vengono ritentati dopo almeno
30 secondi, con controllo ogni 10 secondi. Registri incompatibili o vuoti,
backup e migrazioni falliti richiedono un intervento manuale.

In **Negozi → Aggiornamento database** trovi la versione del software, lo stato
del centrale e i filtri per i negozi aggiornati e quelli con errori. Il riepilogo
si riferisce all’ultimo avvio e alle creazioni successive. La scheda di ciascun
negozio riporta l’ora italiana del controllo e le migrazioni applicate rispetto
al totale previsto. Dopo un riavvio senza modifiche il negozio risulta in linea.

Con migrazioni in attesa, il servizio usa `pg_dump` in formato custom e verifica
la lettura dell’archivio con `pg_restore` prima di procedere. Rendi entrambi i
comandi disponibili nel PATH del servizio web. Gli archivi dei singoli database
restano in `SHOPS_ROOT/<id>/backups/`, con nomi riportati nel riepilogo.
Pianifica conservazione e copia fuori dal server. I media sono separati.
Il backup è attivo anche su localhost. Esclusivamente per dati di sviluppo
su HTTP con host localhost o IP di loopback, `SHOPS_SKIP_LOCAL_BACKUP=true`
consente di omettere il backup prima della migrazione dei negozi. Il flag
non cambia i backup di rimozione o quelli della release centrale. All’avvio il ruolo di provisioning concede al ruolo
di scrittura del centrale il solo permesso aggiuntivo di lettura su
`public.managed_shops`, `public.managed_shop_history`, `public.managed_module_history`,
`public.managed_registry_migrations`, `public.managed_provisioning`, `public.managed_activity`, `public.managed_activity_id_seq`, `public.managed_key_state`
e sulle sequenze `public.managed_shop_history_id_seq` e
`public.managed_module_history_id_seq` per consentire il dump con `pg_dump`.

In caso di errore il negozio coinvolto risponde HTTP 503 e i suoi processi
restano fermi. Gli altri negozi proseguono. Verifica il motivo nel riepilogo
e nel log del servizio web. In caso di registro vuoto, fuori ordine o contenente
migrazioni sconosciute controlla la compatibilità della release. Dopo aver
corretto la causa usa **Riavvia negozio** e conferma con la password del centrale. Le migrazioni completate restano applicate.

## Storico aggiornamenti

In **Negozi → Aggiornamento database → Storico aggiornamenti** il proprietario
del centrale può filtrare gli eventi per dominio ed esito. **Storico** nella
scheda di un negozio apre il registro con il dominio già selezionato. Gli
eventi sono ordinati dal più recente, a gruppi di 20, con orario italiano.
**Dettagli aggiornamento** mostra le migrazioni applicate e, se presente,
il nome del backup verificato.

Il registro PostgreSQL centrale `public.managed_shop_history` conserva gli eventi
senza scadenza dalla prima attivazione della funzione. La registrazione di un
nuovo negozio e il suo primo evento sono atomici. Per i negozi esistenti,
ogni avvio registra il tentativo prima di verificare il database e salva poi
l’esito, anche se non sono necessarie modifiche. **Esito non registrato**
indica che manca la conferma finale, ad esempio dopo un arresto improvviso.
Controlla l’evento successivo prima di intervenire sul database.

## Collaudo isolato

Dalla radice del progetto, con Go, Node, Python 3, OpenSSL, Docker e client PostgreSQL 17 o successivo disponibili,
esegui come utente normale.

```sh
npm run build:ssr
go test -count=1 ./...
# Per eseguire solo la rete
bash scripts/test-shop-network.sh
```

La suite ordinaria include il test SaaS e il collaudo nginx TLS in Docker.
`-short` esclude queste due prove. I test feature e carrello avviano PostgreSQL
temporaneo quando `DATABASE_URL` non è esportata. Se la esporti, usa solo un
cluster di test dedicato. Il workflow SaaS esegue la suite su push, pull
request, avvio manuale e ogni notte sul ramo predefinito.

Il workflow usa la modalità `development` per la rete. Per verificare anche
Bubblewrap e le quote del kernel segui le [prove Linux](#isolamento-dei-processi-linux).
Il workflow esegue anche le seguenti prove su ambienti temporanei separati.

```sh
bash scripts/test-central-module.sh
bash scripts/test-network-plan.sh
bash scripts/test-network-recovery.sh
```

La prova di rete `test-shop-network.sh` crea un PostgreSQL temporaneo su loopback, compila i quattro moduli e usa richieste HTTP in memoria. Verifica configurazione iniziale,
rifiuto delle richieste non ammesse, tre negozi su host diversi, permessi
PostgreSQL, moduli, riavvio e annullamento di una creazione fallita. Simula anche
una migrazione mancante, registri incompatibili, errori di backup, fallimento
e ripresa di una migrazione e aggiornamento locale senza backup.
Verifica il rifiuto del secondo centrale, la perdita del lock PostgreSQL,
l’esclusione di una riga non valida, la riconciliazione di una creazione interrotta
e il passaggio al rendering nel browser. La prova finale attende il primo
tentativo automatico di riapertura di un negozio temporaneamente indisponibile.
Alla fine arresta solo il container e i processi della prova.

## Prestazioni per dominio

Per pianificare i pool e distribuire domini tra registri indipendenti vedi
[Distribuzione dei domini](rete-operativa.md#distribuzione-dei-domini).

Imposta le variabili nell'ambiente del servizio web SaaS e riavvialo.
I domini sono minuscoli, senza schema o porta. Il profilo di dominio eredita i campi omessi
dal profilo facoltativo `*`. Un valore esplicito, anche `false` o `0`, prevale. Rimuovi i profili dei domini dismessi prima
di riassegnarli. Un dominio assente usa `*` oppure i valori predefiniti.

```dotenv
SHOPS_RUNTIME='{"*":{"pool":4,"ssr":true,"concurrency":16},"negozio1.localhost":{"pool":8,"ssr":true,"concurrency":24}}'
SHOPS_CENTRAL_CONCURRENCY=24
```

- `pool` indica il massimo di connessioni web del negozio (1–1000, assente o 0 vale 4). Per admin e worker `background_pool` imposta separatamente lo stesso massimo per ciascuno (1–4, assente o 0 usa il minore fra `pool` e 4). Per il centrale resta `DB_MAX_CONNECTIONS`. Somma i massimi di tutti i processi, comprese le repliche, lasciando margine per manutenzione e altri client PostgreSQL. Aggiungi una connessione per negozio per la gestione e il ponte del catalogo. Sei secondari da 8+4+4+1 possono richiedere 102 connessioni.
- `ssr` abilita Inertia sul singolo dominio. Il centrale usa `INERTIA_SSR`. Tutti i domini abilitati usano lo stesso renderer indicato da `INERTIA_SSR_URL`, normalmente su loopback alla porta 13714. Avvia il servizio della release e verifica sia `/health` del renderer sia l'HTML di ogni dominio.
- In **Negozi → dettaglio → Rendering SSR** il proprietario conferma con la password centrale **Eredita**, **Attivo** o **Disattivato**. Eredita segue il profilo del dominio e i campi del profilo `*` sul nodo assegnato. Se manca il campo `ssr` sia sul dominio sia sul profilo `*`, SSR è attivo. Questo vale anche per i negozi esistenti in modalità **Eredita** dopo un aggiornamento. Per mantenere il rendering nel browser imposta `"ssr":false` sul profilo interessato. Un cambio effettivo riavvia soltanto quel negozio. Il registro e le copie complete conservano la scelta durante ripristini e trasferimenti.
- Con `SHOPS_SSR_AUTOSTART=true` (predefinito) su Linux, all’apertura di un negozio con SSR abilitato e URL standard `http://127.0.0.1:13714`, il nodo richiede l’avvio dell’unità utente `rp-shop-ssr.service`. Se l’unità manca, viene cercata quella dell’installazione standard, `retepromo-ssr.service`. Alla prima installazione con `SHOPS_ENABLED=true` nel file di configurazione passato all’installatore, almeno un profilo con SSR attivo (anche per default), avvio automatico e URL standard, serve Node.js. L’installatore prepara e verifica il servizio locale anche con `INERTIA_SSR=false`. Se abiliti SaaS successivamente o tramite un file separato, predisponi l’unità per la release corrente su ciascun nodo. Con un renderer gestito esternamente imposta `false`. L’unità condivisa rimane accesa quando un negozio disattiva SSR.
- Stato, tempo medio dei rendering riusciti e fallback descrivono le richieste dall’ultimo avvio del negozio. Lo stato passa da attesa a operativo o degradato con le richieste. Se il cambio resta in sospeso, controlla il servizio, riavvia il negozio e verifica l’HTML pubblico. Anche in fallback Go genera metadati, link canonici e dati strutturati. Le offerte vengono omesse per prezzi personalizzati, ricarichi quantità o condizioni fiscali diverse da quelle predefinite.
- `SHOPS_SSR_TIMEOUT_MS` limita l’attesa del renderer condiviso in modalità SaaS (50–5000 ms, predefinito 1200). Un endpoint su loopback per dominio separa i contatori e i timeout, senza cambiare il client HTTP globale. Dopo tre errori consecutivi sullo stesso dominio il rendering passa al browser per dieci secondi. Una sola richiesta prova il recupero. Il journal riporta `ssr_fallbacks` per dominio. Il server Vite di sviluppo resta escluso.
- `concurrency` e `SHOPS_CENTRAL_CONCURRENCY` limitano GET e HEAD per processo e dominio, inclusi gli asset gestiti da Go. Il limite predefinito è 16 per negozio e 24 per il centrale. Zero disattiva il limite, il massimo è 10000. Le sonde sotto `/health/` sono escluse. La coda ammette fino a quattro volte il limite per due secondi, poi risponde HTTP 429 con `Retry-After: 1`. Le scritture restano fuori dal limite.
- Ogni 30 secondi il web scrive `SaaS traffic` nel journal per dominio. Durata media e massima includono la coda, P95 e P99 usano fino alle ultime 2048 risposte della finestra, in microsecondi. Sono disponibili richieste attive, picco, attese e rifiuti. Per ogni pool, `open`, `busy` e `limit` sono istantanei, `waits` e `wait_ms` cumulativi dalla creazione del pool. Le statistiche dei processi figli sono campionate ogni cinque secondi.
- `parallelism` imposta `GOMAXPROCS` per il figlio (1–1024, predefinito 2). `memory_mib` imposta `GOMEMLIMIT` (32–1048576 MiB, predefinito 256). In modalità Linux systemd applica anche CPUQuota pari al 100% per ogni CPU, MemoryMax pari a memory_mib, zero swap e 256 task per processo. Il renderer Node rimane condiviso.

### Limiti del processo web SaaS

- `SHOPS_ADMIN_POOL` (1–1000) stabilisce il massimo del pool admin centrale. Zero mantiene il valore di configurazione del database.
- `SHOPS_DB_IDLE_SECONDS` (1–86400) rilascia le connessioni inattive dei pool predefiniti del processo web dopo il tempo indicato. Zero conserva il comportamento del framework. I servizi esterni delle code e dello scheduler leggono le loro impostazioni.
- `SHOPS_DB_BUDGET=auto` riserva ai pool il 75% delle connessioni PostgreSQL non riservate. Un valore esplicito (1–100000) abilita il riepilogo `SaaS database pools` ogni 30 secondi. Zero lo disattiva. Il conteggio somma i massimi configurati dei pool predefiniti del processo web centrale e dei negozi caricati, compresi i worker interni. Se il margine è negativo, il journal emette un avviso. Il centrale rifiuta nuove creazioni che supererebbero il budget, contando anche i negozi registrati indisponibili e le prenotazioni in coda. I negozi già registrati continuano ad avviarsi. Zero disattiva anche il controllo preventivo.
- Fuori da questo budget considera due connessioni dedicate ai lock, fino a tre connessioni del pool del registro e le ulteriori connessioni temporanee delle operazioni di gestione.
- Prima di aggiungere un dominio riserva spazio per altri processi, provisioning, repliche, sovrapposizioni durante i riavvii e utenze riservate. Un profilo di dominio con `pool=6` e `background_pool=2` aggiunge fino a 11 connessioni per processo web.

### PgBouncer

Conserva una connessione diretta al registro per provisioning e operazioni con
lock di sessione. La [matrice di compatibilità](https://www.pgbouncer.org/features.html)
esclude questi lock con transaction pooling. Il [pool per coppia utente e database](https://www.pgbouncer.org/config.html#default_pool_size)
resta distinto per ogni negozio. Valuta un proxy dedicato ai soli flussi web
se le attese crescono e il budget di PostgreSQL è insufficiente, verificando
prima le query preparate e i limiti complessivi. La preview usa connessioni dirette.

### Capacità e monitoraggio SaaS

Il pannello usa campioni in memoria per istanza. Fino a quattro controlli simultanei
con timeout di due secondi, prima raccolta dopo tre secondi e nuova raccolta
30 secondi dopo la precedente. **Verifica servizi** aggiorna un singolo negozio.
La paginazione locale mostra venti negozi per volta.

I limiti seguenti sono facoltativi. Zero li disattiva. Per nuove creazioni e
ripristini, incluse le prenotazioni in coda, il centrale applica
`SHOPS_MAX_STORES`, `SHOPS_MEMORY_BUDGET_MIB` e `SHOPS_CPU_BUDGET` alle somme
di negozi, memoria configurata e parallelismo dei secondari. Riserva a parte
le risorse del centrale, dei moduli e del database. `SHOPS_MIN_FREE_MIB` verifica
lo spazio disponibile sul volume SHOPS_ROOT prima delle prenotazioni e dei backup
del singolo negozio. È una soglia di ingresso e non garantisce spazio per l'intero dump.

### Stato della vetrina

Da **Vetrina** scegli Aperta, Sospesa o In manutenzione e conferma con la
password centrale. Il cambio è persistente e controlla lo stato precedente.
I due stati di chiusura rispondono con 503 alle nuove richieste pubbliche.
In manutenzione viene indicato un nuovo tentativo dopo 600 secondi.
Le richieste già ammesse possono terminare. Rimangono attivi amministrazione,
asset compilati, health/live, webhook Stripe e PayPal, scheduler e worker.
Il backup conserva anche la modalità della vetrina.

### Piani di abbonamento

Come proprietario del centrale apri **Piani di abbonamento** (`/admin/plans`).
Scegli Start, Pro o Business per precompilare una bozza privata, oppure usa
**Nuovo piano**. Imposta un codice univoco in minuscolo. Il codice non cambia
dopo il primo salvataggio. Gli importi sono in euro IVA esclusa e il canone
annuale copre dodici mesi. Le quote media sono espresse in MiB.

Con **Salva bozza** conservi le modifiche senza sostituire la versione pubblicata.
Usa **Verifica e pubblica** per confrontare le condizioni e confermare con la
password del centrale. Per i piani che includono Configuratore e Catalogo centrale
anche le promozioni devono rispettare il minimo mensile e dodici volte tale
importo sull'annuale. In **Impostazioni** puoi aumentare la soglia e scegliere
il piano predefinito tra quelli pubblicati. In **Storico** puoi duplicare una
vecchia versione. L'archiviazione toglie l'eventuale preselezione.

La pubblicazione lascia invariati i contratti esistenti. Lo storico conta le
assegnazioni per revisione nel registro locale. Nella sezione **Piani** della
pagina pubblica, se attiva, appaiono nome, descrizione e tariffe di base della
sola revisione corrente visibile. Bozze, piani privati, archiviati, sconti
individuali, recapiti e note commerciali restano nel centrale.

### Creare un negozio con condizioni personalizzate

1. Apri **Negozi → Nuovo negozio**. Con più server scegli il nodo attivo
   desiderato oppure **Automatico**. Il piano predefinito si seleziona
   all'apertura. Puoi scegliere un altro piano, un accordo **Personalizzato**
   senza listino oppure la gestione manuale senza contratto.
2. Imposta periodicità, prova, date e assistenza. La decorrenza e la scadenza
   comprendono il giorno indicato in UTC. Il primo periodo deve comprendere oggi.
   Per una prova la durata determina la scadenza. Per un periodo a pagamento
   la scadenza vuota viene calcolata automaticamente. Puoi anticiparla, senza
   conguaglio. La nota commerciale consente di motivare le eccezioni.
3. Controlla i moduli inclusi, attiva o disattiva le singole voci e imposta gli
   eventuali extra. Un modulo fuori offerta aggiunto manualmente parte da zero.
   I moduli non disponibili vanno rimossi prima della creazione. Le credenziali
   di pagamento richiedono la configurazione del commerciante.
4. Modifica i limiti e i pacchetti. Una soglia personalizzata sostituisce il
   valore comprensivo dei pacchetti. Per prodotti, amministratori e media privati
   scegli una quota informativa, bloccante o illimitata. Imposta la percentuale
   di avviso nella scheda centrale. Zero disattiva il preavviso.
5. Scegli il canone di piano, una base personalizzata più extra o un totale
   concordato che comprende già gli extra. Verifica il riepilogo, in particolare
   la tariffa dopo la prova o la promozione. Per vendere Configuratore e Catalogo
   centrale insieme occorre un accordo con prezzo, anche fuori listino.
6. Se cambi piano, scegli se usare tutti i nuovi valori o mantenere le eccezioni
   compatibili. Il comando **Aggiorna listino** recupera una revisione pubblicata
   durante la compilazione. Conferma con la password centrale. Il server ricontrolla
   revisione, prezzo e moduli prima di avviare la creazione.

### Consumi e riduzioni di quota

In **Negozi → Contratto e quota** controlla i consumi, la data della misura,
lo spazio o i posti rimasti e le eventuali eccedenze. **Aggiorna consumi**
ripete la lettura. Una misura indisponibile resta esplicita. Se la versione
del contratto è cambiata, riapri la scheda.

- Ogni scheda prodotto occupa un posto, comprese le bozze e le schede
  disattivate. Le varianti non occupano posti aggiuntivi. Quando si raggiunge il limite,
  libera un posto o aumenta la soglia prima di aggiungere altri prodotti.
- Il proprietario e gli altri amministratori attivi occupano un posto ciascuno.
  L’invito iniziale valido riserva il posto del primo proprietario fino
  all’attivazione o alla scadenza. L’assistenza temporanea usa l’account
  esistente. Disattivare un amministratore libera il posto.
- Lo spazio privato si misura in MiB secondo le [regole della quota media](#quota-media-per-negozio).
  Le immagini condivise restano escluse.

Se il nuovo limite bloccante è inferiore al consumo, puoi rinviare la modifica
o confermare la riduzione. Il negozio conserva i dati e può continuare a vendere,
modificare e ridurre i contenuti. Si bloccano solo gli aumenti oltre quota.
Senza conferma, un cambio programmato che alla decorrenza trova un’eccedenza
rimane in attesa. Riduci il consumo o conferma nella scheda.

### Scheda commerciale

Apri **Negozi → Contratto e quota**. La voce **Storico contratto** mostra
le ultime 50 registrazioni per identificativo del negozio. Le vecchie schede
senza riferimento al listino conservano il nome libero e il prezzo sconosciuto.
Un nome uguale a quello di un'offerta non crea un'associazione automatica.

- **Rinnova alle condizioni attuali** prolunga di un periodo il contratto
  concordato, anche se il listino è cambiato. Il primo rinnovo dopo una prova
  avvia il primo periodo a pagamento. Le promozioni terminano dopo il numero di
  periodi concordato. Il rinnovo richiede conferma manuale.
- **Assegna piano** applica subito le nuove condizioni. Per conservare le
  personalizzazioni sul listino attuale usa il pulsante dedicato e verifica il
  riepilogo. Se cambiano i moduli, il centrale riavvia il singolo negozio.
  Prevedi una breve interruzione per quel dominio.
- **Applica al rinnovo** prepara il nuovo contratto per il giorno successivo
  alla scadenza. La quota resta invariata fino alla decorrenza. Puoi annullare
  il cambio finché è in attesa, anche dopo la decorrenza. Il nodo controlla
  ogni minuto e verifica i possibili impedimenti prima di fermare il negozio.
  Ogni tentativo dispone di 15 minuti. Dopo un errore il nodo riprova dopo
  5 minuti e raddoppia l’attesa fino a un’ora. Il riavvio azzera l’attesa.

La scadenza non sospende la vetrina e non genera incassi o fatture. Lo storico
e le copie delle condizioni commerciali contengono dati riservati. Consulta il
[piano di implementazione](piano-abbonamenti.md) per i limiti delle singole fasi.

### Contratti su più server e ripristino

In **Negozi** usa i filtri per revisione, prova, cambio al rinnovo, limiti
superati e anomalie. La scheda distingue canone corrente e prossimo rinnovo.
Gli importi rappresentano le condizioni del contratto. Per verificare gli
incassi consulta il sistema di pagamento. Se un nodo è irraggiungibile,
l’elenco può mostrare l’ultima rilevazione disponibile.

- Prima di salvare, verifica dominio e nodo. Il centrale invia le condizioni
  approvate e il nodo ricalcola l’offerta. Entrambi devono usare una release
  compatibile. Se la conferma si perde, il centrale rilegge l’esito. Se resta
  incerto, aggiorna l’elenco, controlla contratto e storico prima di riprovare.
  Se la creazione remota è confermata dalla rilettura, il centrale completa
  il collegamento del dominio. Genera un nuovo accesso dalla scheda del
  negozio perché il codice originale non è recuperabile.
- Se compare **Esito del salvataggio incerto**, attendi il controllo del nodo
  e aggiorna la scheda. Quando il registro torna disponibile, il nodo rilegge
  il contratto al controllo periodico o prima del prossimo salvataggio.
  Ripristina le quote e verifica eventuali cambi dei moduli senza ripetere
  la vendita. Se la versione è cambiata, riapri la scheda e controlla lo
  storico prima di confermare altre modifiche. Il filtro **Anomalie abbonamento**
  mostra anche i contratti in verifica e le quote in attesa di riallineamento.
- Se il contratto è registrato ma le quote sono in attesa, il nodo riprova
  il riallineamento al controllo successivo. Verifica lo storico prima di
  inserire altre modifiche.
- Prima di trasferire, completa eventuali interventi interrotti. Puoi usare
  **Abbandona intervento** solo prima della registrazione. Per revocare anche
  un cambio programmato ancora in attesa, annullalo separatamente. Il cambio al rinnovo
  segue il negozio e resta sospeso mentre la copia è bloccata. Dopo il passaggio
  verifica nodo assegnato, scadenza, moduli e consumi.
- Il backup del registro di ciascun nodo contiene listino, revisioni e storico
  completo del nodo. Il backup completo di un negozio conserva condizioni, cambio
  programmato e fino a 50 registrazioni contrattuali. Un ripristino usa i dati
  della copia anche se la revisione manca dal listino. In tal caso la console
  segnala l’anomalia. Riapri la scheda prima di ogni modifica.
- Per sospendere i comandi di abbonamento tra server imposta
  `SHOPS_DISABLE_REMOTE_PLANS=true` e riavvia il servizio interessato. Sul
  centrale blocca invio e trasferimenti di negozi con piano, sugli agenti
  disabilita il protocollo. Restano operativi i contratti e i cambi al rinnovo
  già approvati sul nodo attivo. Per riabilitare il protocollo rimuovi il flag
  e riavvia dopo aver allineato le release.

### Moduli e funzioni del contratto

Per abbinare **Configuratore prodotti** e **Catalogo centrale** su un negozio
senza piano, apri **Contratto e quota** e scegli un piano o un accordo
**Personalizzato**. Il minimo è 199 € al mese o 2.388 € all’anno, salvo
una soglia superiore impostata dal centrale. Anche se uno dei due moduli
è già attivo, l’aggiunta manuale del secondo richiede il passaggio dal
contratto. I negozi che avevano già entrambi i moduli conservano le condizioni
in essere.

In **Negozi → Contratto e quota** seleziona il piano e controlla i moduli
da attivare e rimuovere. Se il negozio aveva assegnazioni manuali, usa
**Mantieni** accanto a ciascun modulo da conservare. Controlla il prezzo
dell’extra e il totale. Conferma esplicitamente le rimozioni rimaste.
Per un negozio con abbonamento o cambio programmato, effettua i cambi di
composizione da questa scheda. La gestione dei moduli continua a permettere
la configurazione delle credenziali secondo i permessi del negozio.

- Per **Stripe** e **PayPal**, l’inclusione dà diritto a configurare il servizio.
  Le credenziali restano separate dal piano. L’operatività richiede un servizio
  configurato e raggiungibile. Il cambio di piano non cancella le credenziali.
- Prima di rimuovere il configuratore
  verifica carrelli attivi, bozze con grafiche, allegati e ordini configurati
  ancora aperti. Per i pagamenti risolvi anche i rimborsi pendenti.
  Il centrale non elimina ordini, allegati o configurazioni per forzare il cambio.

Se compare **Da riallineare**, verifica il contratto e il motivo del blocco.
Dopo aver risolto il problema, riapri la scheda, scegli **Riprendi lo stesso
intervento** e conferma con la password. Se la registrazione è già riuscita,
il centrale verifica i processi senza registrare un secondo cambio. Se la
registrazione è stata interrotta prima della conferma, il centrale ricontrolla
la proposta e le revisioni. Un’offerta superata richiede una nuova proposta.

### Quota media per negozio

In **Contratto e quota** usa **Aggiorna consumi** per confrontare l'occupazione
con la quota salvata (1 MiB = 1.048.576 byte). La soglia di avviso nella scheda
è quella del contratto, con il 90% come valore iniziale nei modelli standard.
Si sommano le dimensioni logiche dei file privati sotto `media`, inclusi originali,
miniature, formati responsive, libreria locale, file orfani e cestino. Restano
esclusi database, backup e archivio condiviso. Le foto collegate dal catalogo
centrale e le loro varianti condivise occupano zero byte della quota del negozio.
Una copia caricata privatamente viene invece conteggiata. Per liberare spazio elimina
definitivamente i file dal cestino.

Upload, duplicazioni, acquisizioni, importazioni e rigenerazioni devono rientrare
nel limite, incluse le varianti generate. Ogni file viene verificato separatamente.
Se abbassi il limite o ripristini un backup sopra quota, i file rimangono
disponibili e sono consentite le operazioni che non aumentano l'occupazione.
Il limite riguarda le scritture applicative, non riserva spazio sul volume
per operazioni temporanee o interventi manuali.

Il centrale rigenera `media-quota/limit` dal contratto all'avvio del negozio
e lo aggiorna al cambio quota. Il processo isolato lo legge in sola lettura.
In caso di errore di lettura le scritture si fermano. Verifica permessi e registro
e riavvia la rete per riallineare il limite. Aggiorna insieme centrale, processi
web e worker.

Con quota positiva il primo aumento misura i file privati. Il contatore
`media-usage`, esterno ai media e ai backup, conserva il totale per negozio.
Le scritture successive aggiornano solo la differenza in byte sotto lo stesso
lock della quota. La cancellazione definitiva misura la sola cartella eliminata.
Il processo isolato può aggiornare il contatore ma il limite resta in sola lettura.

Il contatore viene invalidato prima della modifica e riscritto solo a operazione
riuscita. Dopo interruzioni, record danneggiati, riavvio del negozio, cambio
quota, pulizia degli orfani o avvio di un’acquisizione dalla libreria, il primo
aumento utile ricalcola il totale. Lo stesso avviene se cambia la data di modifica
della directory principale o è passata un’ora dalla scansione.
Le modifiche manuali nelle sottocartelle possono passare inosservate fino al
ricalcolo. Dopo interventi esterni usa **Aggiorna consumi** prima di riaprire
le scritture. Il comando del pannello forza sempre una verifica completa e
riallinea il contatore.

### Spazio nella dashboard del negozio

Nel pannello del singolo negozio SaaS chi ha il permesso di lettura della
dashboard o della libreria media vede **Spazio media**. Il riquadro mostra
occupazione, spazio disponibile e quota totale. Dal 90% segnala lo spazio in
esaurimento. Al 100% indica il blocco dei nuovi caricamenti e, se il limite
è superato, mostra di quanto. Con quota zero mostra **Senza limite**.

Il riquadro si carica separatamente all'apertura della dashboard. **Aggiorna**
rilegge solo il dato del negozio corrente, usando il contatore se valido.
Per i negozi senza limite il conteggio parte alla prima consultazione e le
scritture successive lo aggiornano finché resta valido. Il collegamento alla
libreria è visibile solo a chi ha accesso ai media.

### Consumi nel pannello centrale

In **Gestione negozi → Spazio media dei negozi** il proprietario del centrale
vede i negozi della rete, anche con vetrina sospesa o in manutenzione. Le righe
mostrano occupazione, residuo, quota e stato. A lettura completata compaiono
prima le quote superate, poi quelle esaurite e quelle in esaurimento (dal 90%).
Il filtro **Dal 90% in su** comprende tutti e tre i casi. Cerca per nome o dominio
e seleziona il negozio per raggiungere la sua scheda di gestione.

La pagina legge i contatori a gruppi di 20, con al massimo quattro letture
contemporanee per richiesta e cinque secondi per singolo negozio. Se la lettura
fallisce o il negozio è in eliminazione, la riga indica **Non disponibile**.
Usa **Aggiorna consumi** per rileggere i contatori della lista. Per forzare
una scansione di un singolo archivio usa **Aggiorna consumi** nella sua
scheda **Contratto e quota**, poi aggiorna i consumi.

### Profilo del pilota

Per un nodo con il budget della [prova D3](audit/macrofase-d.md) si può riservare un pool maggiore a un singolo negozio. Sostituire il dominio e integrare i valori nei profili esistenti conservando le impostazioni SSR e gli altri limiti.

```dotenv
SHOPS_RUNTIME='{"*":{"pool":4,"background_pool":1,"concurrency":16},"promozioni.test":{"pool":8}}'
```

Con 49 domini ordinari, un dominio di punta e 12 connessioni centrali si riservano 49 × 7 + 11 + 12 = 366 connessioni. Su 410 ne rimangono 44. Con 8 su tutti servirebbero 562 connessioni. Verificare sempre il budget reale e misurare anche le code dei worker prima di ridurre i pool in background. Per annullare la prova ripristinare il profilo precedente e ricontrollare le metriche dei processi riavviati.

Per aggiungere nodi e distribuire i negozi, consulta le
[operazioni dal centrale](rete-operativa.md#operazioni-dal-centrale).
Il trasferimento impone un fermo completo anche a pannello, worker e webhook.
La manutenzione ordinaria della sola vetrina non offre questo blocco.
Se la destinazione diventa irraggiungibile durante la copia, usa
[Annulla trasferimento](rete-operativa.md#trasferimento-e-annullamento) prima
dell’esclusione definitiva. Controlla la disponibilità dell’origine anche se la
pulizia remota è in attesa. Dopo l’esclusione definitiva completa il passaggio
con **Riprendi**. Per le istruzioni nel pannello apri **Negozi → Guida SaaS**
e cerca “Riprendi annullamento”.
