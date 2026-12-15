# Retepromo Go SaaS

L’installazione di partenza rimane un negozio completo. Quando abiliti il centrale,
il proprietario trova **Negozi** nel pannello e può creare altri negozi. La vetrina
centrale conserva nome, catalogo, clienti, ordini e impostazioni. Con
`SHOPS_ENABLED=false` resta disponibile il funzionamento a negozio singolo.

## Creare un negozio

1. Apri **Negozi** (`/admin/shops`) come proprietario del centrale.
2. Inserisci il nome, il dominio completo, per esempio `negozio.esempio.it` o
   `cliente.it`, e l’email del primo proprietario. Ometti protocollo, porta e percorso.
3. Scegli chi configura il negozio e i moduli da abilitare. Senza moduli è
   disponibile la vendita ordinaria. Conferma con la tua password del centrale.
4. Verifica dominio, DNS e HTTPS prima di usare i link. La procedura non spedisce
   email. Trasmetti i codici tramite un canale riservato.

Il centrale risponde HTTP 202 e prepara il negozio in background. Il pannello
mostra lo stato. Se chiudi la pagina, torna in **Negozi** e aggiorna l’elenco.
L’esito persiste nel registro. Il risultato con codice o password si ritira una
volta entro cinque minuti, poi usa le azioni di accesso del negozio. Se il
processo si interrompe, al riavvio la creazione risulta completata quando il
dominio è registrato, altrimenti interrotta. Verifica eventuali risorse residue
prima di riprovare. Le operazioni sullo stesso dominio sono serializzate.
Durante l’eliminazione puoi continuare a gestire gli altri domini.

### Il cliente

Consegna il link a `/setup` e il codice monouso valido un’ora. Il cliente sceglie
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
   del centrale. Comunica al cliente il link a `/admin/reset`, l’email di accesso
   e il codice monouso valido 30 minuti. Ogni rigenerazione invalida il codice
   precedente. Per i negozi precedenti la vecchia password resta valida fino alla sostituzione o alla consegna.
4. Il cliente sceglie la password e accede da `/admin/login`. Le sessioni iniziali
   vengono revocate. Ricaricando la lista lo stato passa da **Da consegnare**
   a **Configurato** e non puoi più generare codici di consegna.

Lo stato **Non disponibile** indica un problema di inizializzazione. Verifica
servizio, credenziali, database e media del negozio prima di riavviare.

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
le password PostgreSQL dei negozi. Sostituirla senza una migrazione dedicata
interrompe l’accesso. Il processo web acquisisce un lock esclusivo di sessione PostgreSQL.
Una seconda istanza aggiornata sullo stesso registro si arresta. Il controllo
della connessione avviene ogni cinque secondi con timeout di tre secondi.
Se la connessione cade, il processo chiude il server HTTP ed esce.
Ferma la vecchia release prima del primo passaggio a questa versione. Avvia il normale comando `serve` dopo la build. Mantieni i servizi
di coda e scheduler del negozio centrale.

Configura DNS, certificati e proxy per ogni dominio prima della consegna. Per
i sottodomini puoi predisporre un record wildcard. Il proxy deve preservare
l’header Host, con la porta pubblica se indicata in `APP_URL`. I negozi usano
lo stesso protocollo e la stessa porta del centrale. Tutte le richieste passano
per lo stesso server. Un host sconosciuto riceve HTTP 421. Per prove locali
usa nomi come `centrale.test:8000` e `uno.centrale.test:8000` risolti sullo
stesso indirizzo. Anche i controlli HTTP devono usare l’host corretto.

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
del rispettivo negozio. Il server avvia worker e scheduler per ciascuno.

Puoi scegliere i moduli alla creazione e aggiungerli in seguito. I negozi condividono i
binari dei moduli abilitati sul server. L’accesso a Moduli, Aggiornamenti
e Negozi rimane al centrale. Le impostazioni della sorgente Koala devono
essere configurate separatamente in ogni negozio autorizzato. Senza il
modulo, menu e collegamenti di importazione sono nascosti e le pagine e
azioni dedicate restituiscono 404 agli amministratori autenticati.
L’inventario moduli centrale resta accessibile per l’attivazione.

Ogni negozio utilizza credenziali Stripe proprie.
Senza un profilo SSR i nuovi negozi usano il rendering nel browser. Su [Ubuntu OrbStack](negozio-orbstack.md) il profilo `*` abilita SSR fin dal primo avvio. Il trasporto mail iniziale scrive sul log.
La scheda del negozio verifica la configurazione SMTP. Per provare l’invio
apri le impostazioni email del negozio dal link e avvia il test manuale.
Prima dell’uso pubblico verifica SMTP, pagamenti, imposte e spedizioni
per ogni singolo negozio. Pianifica separatamente backup di database,
ruoli, registro, chiavi e media. Il ripristino coordinato dei negozi resta manuale.
In caso di interruzione forzata durante la creazione verifica eventuali
risorse non registrate prima di riprovare.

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
| Importazione Koala | Completa o metti in pausa le importazioni in coda o in esecuzione |
| Catalogo centrale | Le immagini e i prodotti importati restano disponibili. Il modulo è indipendente dal configuratore |
| Stripe | Completa pagamenti e rimborsi aperti, inclusi quelli in revisione |

Il pannello centrale blocca la rimozione dei pacchetti assegnati. Per i moduli
condivisi blocca anche la disattivazione globale finché sono assegnati.

### Stripe per negozio

Installa il pacchetto Stripe verificato nel centrale. Puoi lasciarlo inattivo
nel centrale. Dopo aver creato il negozio scegli **Gestisci moduli → Stripe**.
Inserisci ID account dedicato, chiave segreta, segreto del webhook e,
per Elements, chiave pubblicabile. Usa l’indirizzo del negozio seguito da
`/api/payments/stripe/webhook`. Per le chiavi live serve HTTPS anche
alla riattivazione del modulo e al riavvio del servizio. Abilita il metodo
di pagamento nelle impostazioni del negozio. Il test locale di avvio controlla il
contratto del modulo e il formato delle chiavi. La validità remota delle chiavi
richiede il collegamento al provider.

Il servizio web avvia il binario installato con un processo, un socket privato e
un token distinti per negozio. Il registro centrale conserva le chiavi cifrate
con AES-GCM e una chiave derivata da `SHOPS_KEY` e dall’identificativo del negozio.
La riattivazione recupera la configurazione salvata. Per ruotare le chiavi dello
stesso account seleziona **Aggiorna credenziali**. Conserva una copia separata
delle credenziali nel gestore dei segreti. I backup di eliminazione del singolo
negozio escludono le chiavi Stripe salvate nel registro centrale.

**Elimina negozio** richiede il dominio esatto e la password del proprietario
centrale. L’operazione è definitiva. Scegli una delle tre opzioni.

| Scelta | Contenuto della nuova copia |
| --- | --- |
| Completo (predefinito) | Dump PostgreSQL, scheda e moduli in `shop.json`, cartella `media/` e immagini autorizzate in `shared-catalog/` |
| Solo database | Dump PostgreSQL in formato custom |
| Nessun backup | Nessuna nuova copia |

Il servizio web deve trovare `pg_dump` e `pg_restore` nel PATH per le due
opzioni con backup. Il pannello mostra la directory privata sotto
`SHOPS_ROOT/deleted-backups/`. Proteggi queste copie e conserva separatamente
`SHOPS_KEY` e i pacchetti della release. Il codice applicativo è comune.
Per il ripristino manuale servono anche il ruolo, il registro e le chiavi.
La copia locale occupa spazio sulla stessa macchina.

Il sistema ferma le richieste e i worker del negozio, verifica il dump con
`pg_restore` e controlla gli originali condivisi rispetto alla loro impronta SHA-256 nel backup
completo. Pubblica la copia prima di rimuovere database, ruolo, media privati
e registrazione. Un errore di backup interrompe la procedura. Se la rimozione
rimane in sospeso, risolvi eventuali connessioni aperte e ricarica **Negozi**.
Usa **Completa eliminazione**. Il sistema ricontrolla l’impronta SHA-256 della
copia originale. Durante l’attesa il negozio rimane offline anche dopo un riavvio.
Restano intatti lo storico, le precedenti copie di migrazione e l’archivio condiviso.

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
L’installazione locale con APP_URL uguale a `http://localhost:8000` salta il
backup dei negozi. All’avvio il ruolo di provisioning concede al ruolo
di scrittura del centrale il solo permesso aggiuntivo di lettura su
`public.managed_shops`, `public.managed_shop_history`, `public.managed_module_history`,
`public.managed_registry_migrations`, `public.managed_provisioning`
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
bash scripts/test-shop-network.sh
```

La prova crea un PostgreSQL temporaneo su loopback, compila i quattro moduli e usa richieste HTTP in memoria. Verifica configurazione iniziale,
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

Imposta le variabili nell'ambiente del servizio web SaaS e riavvialo.
I domini sono minuscoli, senza schema o porta. Il profilo di dominio eredita i campi omessi
dal profilo facoltativo `*`. Un valore esplicito, anche `false` o `0`, prevale. Rimuovi i profili dei domini dismessi prima
di riassegnarli. Un dominio assente usa `*` oppure i valori predefiniti.

```dotenv
SHOPS_RUNTIME='{"*":{"pool":4,"ssr":true,"concurrency":16},"negozio1.localhost":{"pool":8,"ssr":true,"concurrency":24}}'
SHOPS_CENTRAL_CONCURRENCY=24
```

- `pool` indica il massimo di connessioni web del negozio (1–1000, assente o 0 vale 4). Per admin e worker `background_pool` imposta separatamente lo stesso massimo per ciascuno (1–4, assente o 0 usa il minore fra `pool` e 4). Per il centrale resta `DB_MAX_CONNECTIONS`. Somma i massimi di tutti i processi, comprese le repliche, lasciando margine per manutenzione e altri client PostgreSQL. Sei secondari da 8+4+4 possono già richiedere 96 connessioni.
- `ssr` abilita Inertia sul singolo dominio. Il centrale usa `INERTIA_SSR`. Tutti i domini abilitati usano lo stesso renderer indicato da `INERTIA_SSR_URL`, normalmente su loopback alla porta 13714. Avvia il servizio della release e verifica sia `/health` del renderer sia l'HTML di ogni dominio.
- `SHOPS_SSR_TIMEOUT_MS` limita l’attesa del renderer condiviso in modalità SaaS (50–5000 ms, predefinito 1200). Dopo tre errori consecutivi il rendering passa al browser per dieci secondi. Una sola richiesta prova il recupero. Il journal riporta `ssr_fallbacks` per dominio. Il server Vite di sviluppo resta escluso.
- `concurrency` e `SHOPS_CENTRAL_CONCURRENCY` limitano GET e HEAD per processo e dominio, inclusi gli asset gestiti da Go. Valori da 0 (nessun limite predefinito) a 10000. Le sonde sotto `/health/` sono escluse. La coda ammette fino a quattro volte il limite per due secondi, poi risponde HTTP 429 con `Retry-After: 1`. Le scritture restano fuori dal limite.
- Ogni 30 secondi il web scrive `SaaS traffic` nel journal per dominio. Durata media e massima includono la coda, P95 e P99 usano fino alle ultime 2048 risposte della finestra, in microsecondi. Sono disponibili richieste attive, picco, attese e rifiuti. Per ogni pool, `open`, `busy` e `limit` sono istantanei, `waits` e `wait_ms` cumulativi dalla creazione del pool. CPU e RAM di Go e Node sono condivise, misurabili a livello di servizio.

### Limiti del processo web SaaS

- `SHOPS_ADMIN_POOL` (1–1000) stabilisce il massimo del pool admin centrale. Zero mantiene il valore di configurazione del database.
- `SHOPS_DB_IDLE_SECONDS` (1–86400) rilascia le connessioni inattive dei pool predefiniti del processo web dopo il tempo indicato. Zero conserva il comportamento del framework. I servizi esterni delle code e dello scheduler leggono le loro impostazioni.
- `SHOPS_DB_BUDGET` (1–100000) abilita il riepilogo `SaaS database pools` ogni 30 secondi. Zero lo disattiva. Il conteggio somma i massimi configurati dei pool predefiniti del processo web centrale e dei negozi caricati, compresi i worker interni. Se il margine è negativo, il journal emette un avviso. Il centrale rifiuta nuove creazioni che supererebbero il budget, contando anche i negozi registrati indisponibili e le prenotazioni in coda. I negozi già registrati continuano ad avviarsi. Zero disattiva anche il controllo preventivo.
- Fuori da questo budget considera una connessione dedicata al lock, fino a tre connessioni del pool del registro e le ulteriori connessioni temporanee delle operazioni di gestione.
- Prima di aggiungere un dominio riserva spazio per altri processi, provisioning, repliche, sovrapposizioni durante i riavvii e utenze riservate. Un profilo di dominio con `pool=6` e `background_pool=2` aggiunge fino a 10 connessioni per processo web.

### PgBouncer

Conserva una connessione diretta al registro per provisioning e operazioni con
lock di sessione. La [matrice di compatibilità](https://www.pgbouncer.org/features.html)
esclude questi lock con transaction pooling. Il [pool per coppia utente e database](https://www.pgbouncer.org/config.html#default_pool_size)
resta distinto per ogni negozio. Valuta un proxy dedicato ai soli flussi web
se le attese crescono e il budget di PostgreSQL è insufficiente, verificando
prima le query preparate e i limiti complessivi. La preview usa connessioni dirette.
