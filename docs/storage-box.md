# Deposito globale RetePromo

## 1. Profilo e laboratorio

### Configurazione dal centrale

Aprire **Negozi → Backup → Storage Box** come proprietario del centrale. Compare anche il nodo locale quando esiste una sola VPS. Sulla [preview 8000](http://admin.retepromo.localhost:8000/admin/shops?tab=backup) scegliere **VPS node 1 centrale → Configura**. Utilizzare un subaccount diverso per ogni VPS, ciascuno limitato alla propria cartella. Mantenere separati laboratorio e produzione.

Per un nodo **Non configurato** procedere così.

1. Preparare su Hetzner un subaccount per VPS nella propria sottocartella, con scrittura, SSH sulla porta 23 e accesso dalla rete del centrale e della VPS. Nel modulo inserire utente e password del subaccount. Il sistema ricava il [nome host](https://docs.hetzner.com/storage/storage-box/access/access-overview/) e verifica la [chiave host](https://docs.hetzner.com/storage/storage-box/general/#ssh-host-keys). Controlla anche i subaccount già assegnati nei profili visibili e nei lavori dell’installer.
2. Se manca una chiave di recupero comune, premere **Scarica kit di recupero** e selezionare il file appena salvato. Il browser genera una coppia age X25519 e ricava di nuovo la parte pubblica dal file scelto. Un file diverso blocca l’invio. Il file privato resta sul dispositivo. Conservarne due copie offline protette e separate dalla VPS e dallo Storage Box. È indispensabile per aprire le ricevute in caso di perdita del server. La password Hetzner non sostituisce il kit.
3. Inserire una volta la password del proprietario e premere **Collega Storage Box**. Il centrale conserva solo il destinatario pubblico in `SHOPS_ROOT/storage-recipient` prima di procedere, anche se il primo accesso fallisce. In assenza del file riusa la chiave del profilo locale attivo. I nodi successivi e l’installer usano lo stesso destinatario. Conservare tutti i kit precedenti se esistono profili manuali con chiavi diverse.
4. La VPS genera la chiave SSH privata. Il centrale autorizza la parte pubblica. Il nodo verifica scrittura, rilettura e rimozione via SFTP, attiva Restic e verifica la ricevuta cifrata e il primo snapshot della configurazione. Il pannello mostra la cartella e i riferimenti. Attendere anche il primo ciclo di database, file e registro in **Monitoraggio**. Controllare le frequenze in **Strategia globale**. PostgreSQL fisico e WAL richiedono la [procedura dedicata](#7-protezione-fisica-postgresql-e-recupero-a-un-punto-nel-tempo).
5. Se l’accesso fallisce, conservare il kit e riprovare con lo stesso subaccount e la password corretta. Per cambiare subaccount scartare prima il profilo in attesa nelle **Impostazioni avanzate**. Se manca il modulo verificare versione, mount e profili gestiti da file.

### Cambiare o scollegare il subaccount

Aprire **Configura** sul nodo interessato. Se c’è un profilo in attesa, completarlo o scegliere **Annulla configurazione** prima di sostituire il profilo attivo.

- **Cambia subaccount** richiede le nuove credenziali Hetzner e una conferma del proprietario. Il nuovo utente deve vedere la stessa cartella `rp-…/data` nella propria home SFTP. Il nodo verifica l’identificativo del repository Restic, la ricevuta e uno snapshot prima di cambiare profilo. Se il controllo fallisce il vecchio profilo resta attivo. Un archivio vuoto o diverso richiede una migrazione separata. Dopo il cambio revocare la chiave dismessa su Hetzner al termine degli eventuali lavori precedenti.
- **Scollega subaccount** mostra la chiave da revocare. Annotarla, inserire la password del proprietario e premere **Conferma scollegamento**. Se l’archivio è impegnato attendere la fine del lavoro e riprovare. Il nodo rimuove la chiave SSH privata del profilo corrente e salva lo stato **Backup sospesi** anche per i riavvii. Conserva i riferimenti pubblici e la password Restic locale per riaprire lo stesso archivio. Il subaccount, le chiavi autorizzate su Hetzner e i backup remoti rimangono intatti. Revocare su Hetzner solo le chiavi dismesse. Eventuali configurazioni pgBackRest e WAL separate richiedono gestione indipendente.
- Durante la sospensione i backup automatici del nodo restano fermi. Le operazioni che richiedono una copia remota possono essere bloccate. Non si passa al salvataggio locale. Per riprendere scegliere **Collega Storage Box** con accesso allo stesso repository e verificare lo storico e il primo ciclo in **Monitoraggio**.

### Ripresa dopo un’interruzione

Se il collegamento è stato interrotto, ricaricare la pagina e controllare il profilo. Con **In configurazione** e un test SFTP già riuscito, scegliere **Configura → Impostazioni avanzate** e confermare **Attiva backup** con la password del proprietario. Se il test risale a oltre 30 minuti ripetere prima **Test SFTP**. Non generare un altro kit. Se il profilo risulta attivo, controllare il primo snapshot anziché ripetere il collegamento.

Il collegamento completo ha un limite HTTP di 16 minuti, le operazioni singole e l’autorizzazione SSH di 6 minuti, l’avvio delle operazioni installer di 2 minuti. Il proxy deve consentire la stessa attesa. Per verificare la regressione del limite predefinito di 30 secondi usare `RP_TEST_SLOW_STORAGE=1 go test -count=1 -run '^TestSlowStorageConnection$' ./tests/feature`.

### Impostazioni avanzate

Per usare una chiave esistente o gestire singolarmente i passaggi selezionare **Impostazioni avanzate**. Questo percorso mantiene le conferme separate.

1. Creare un subaccount Hetzner con accesso in scrittura, supporto SSH sulla porta 23 e una directory dedicata sotto la cartella SaaS. Verificare il [nome host del subaccount](https://docs.hetzner.com/storage/storage-box/access/access-overview/). Il pannello completa il dominio a partire da `u123456-sub1`. Il nodo controlla la [chiave host Ed25519 di Hetzner](https://docs.hetzner.com/storage/storage-box/general/#ssh-host-keys) senza accettare automaticamente nuove impronte.
2. Generare la coppia di recupero age su un dispositivo separato, con `age-keygen -pq=false -o recupero.agekey` su age 1.4. Per le versioni precedenti con chiavi X25519 predefinite usare `age-keygen -o recupero.agekey`. Conservare il file privato offline in luogo sicuro. Per rileggere il valore pubblico usare `age-keygen -y recupero.agekey`. In **Chiave pubblica age per il recupero** incollare solo la stringa `age1…`. Il pannello tiene separata la conferma della password per evitare che il browser inserisca un indirizzo email al posto della chiave. Per i nuovi nodi propone la chiave pubblica del centrale. È possibile sceglierne un’altra prima della prima attivazione.
3. Inserire la password del proprietario del centrale e scegliere **Salva e genera chiave**. La VPS genera la propria coppia SSH Ed25519. La chiave privata SSH resta sulla VPS. Controllare il subaccount indicato prima di autorizzare la chiave pubblica.
4. Scegliere **Autorizza SSH su Hetzner**. Inserire la password del subaccount e, separatamente, quella del proprietario del centrale. Premere **Aggiungi e verifica chiave**. Il centrale autorizza la chiave e richiede subito il test SFTP alla VPS. Per la procedura manuale copiare la chiave `ssh-ed25519 …`, [autorizzarla su Hetzner](https://docs.hetzner.com/storage/storage-box/ssh-keys/add-ssh-keys/) e premere **Test SFTP**. Il nodo crea una directory identificata da `rp-<nodo>-<id>` nella home del subaccount e scrive, rilegge, confronta e rimuove un file casuale. Entro 30 minuti confermare **Attiva backup**. Ripetere il test se scaduto.
5. Il nodo inizializza Restic sotto `data`, controlla la ricevuta cifrata `recovery-<sha256>.age` tramite SFTP e verifica il primo snapshot di configurazione con rilettura e confronto SHA-256. La schermata mostra il percorso effettivo, il riferimento e la ricevuta. Registrare questi dati separatamente. La verifica della configurazione precede la copia di database, file, registro e negozi.
6. In **Strategia globale** regolare intervalli, banda, finestra UTC e rotazione. In **Monitoraggio** verificare l’esito di ogni tipo di copia. Il primo ciclo automatico parte entro circa due minuti di normale funzionamento. Per le copie manuali e il recupero del negozio usare **Backup e ripristino**. La protezione fisica PostgreSQL e WAL richiede la [procedura dedicata](#7-protezione-fisica-postgresql-e-recupero-a-un-punto-nel-tempo) e una finestra di manutenzione.

Per la rotazione usare **Prepara nuova chiave**. Il profilo precedente rimane operativo fino al completamento delle verifiche. La sostituzione del subaccount richiede accesso allo stesso repository, con la stessa chiave pubblica age. Il controllo dell’identificativo Restic impedisce di abbandonare i punti di ripristino. Una migrazione verso un deposito vuoto richiede prima il trasferimento e la verifica delle copie. **Annulla configurazione** scarta la chiave privata in attesa. Revocare su Hetzner le autorizzazioni dismesse dopo aver controllato il nuovo accesso e la fine dei lavori già in corso. Le vecchie directory locali del profilo si conservano per questi lavori.

### Autorizzazione SSH dal pannello

Usare HTTPS in produzione e localhost per la preview. Il centrale deve poter raggiungere la porta 23 del subaccount. Per OrbStack verificare anche **External Reachability**. Il modulo richiede un contesto sicuro del browser. La chiave pubblica age serve per la ricevuta di recupero. Solo la chiave SSH generata dalla VPS viene autorizzata sul subaccount.

Il centrale rilegge il profilo in attesa dalla VPS o il lavoro sospeso dall’installer e confronta utente e chiave con quelli visualizzati. Dopo la conferma del proprietario verifica la chiave host Ed25519 prima dell’autenticazione. Legge `.ssh/authorized_keys`, esegue [`install-ssh-key`](https://docs.hetzner.com/storage/storage-box/ssh-keys/add-ssh-keys/) solo se manca la chiave OpenSSH e ricontrolla il risultato. Il comando Hetzner aggiunge entrambi i formati per le porte 22 e 23. RetePromo usa la porta 23.

La password del subaccount passa nella richiesta HTTPS. Nel percorso installer automatico passa anche sul socket Unix privato del centrale e resta in memoria fino al tentativo di autorizzazione o alla fine del lavoro. Non entra nel profilo, nel giornale persistente, nel comando remoto o nello storico e non viene inoltrata alle VPS. Non abilitare la registrazione dei corpi delle richieste al proxy. I campi si svuotano all’invio. Il servizio non garantisce l’azzeramento fisico di tutte le copie in memoria.

In caso di errore verificare la password e i permessi del subaccount. Se la chiave è già stata aggiunta ripetere **Test SFTP** dal nodo o riprendere l’installer. In caso di rotazione mantenere la vecchia chiave fino alla verifica. Annullare la configurazione sul nodo non revoca le chiavi già autorizzate su Hetzner. Rimuovere solo le chiavi dismesse, in entrambi i formati, conservando gli altri accessi.

### Verifica dell’autorizzazione

- `go test -race ./internal/storagebox ./handlers/admin/shops -run 'AuthorizeSSH|StorageAuthorizationConsistency|StorageInstallerAuthorization'` usa un servizio SSH/SFTP isolato. Controlla l’identità host prima della password, il rifiuto delle credenziali errate, il riuso della chiave e la corrispondenza del profilo.
- `tests/shop-console.mjs` prova i pulsanti del centrale e dell’installer con risposte simulate a 375 e 1440 pixel. Il test di rete Go controlla anche proprietario, dati non validi e profilo assente.
- Il test Linux `TestHetznerAccountRoundTrip` usa un subaccount di laboratorio dedicato. Con `RP_ACCOUNT_LAB_INSTALL=key` l’accesso iniziale usa la chiave di laboratorio indicata da `RP_ACCOUNT_LAB_IDENTITY`. Con `RP_ACCOUNT_LAB_INSTALL=password` legge invece una riga da stdin. Entrambe le modalità **aggiungono una chiave reale** e creano un deposito sintetico. Salvare preventivamente l’elenco delle chiavi. Dopo il test rimuovere soltanto la cartella identificata dal test e le due rappresentazioni della chiave temporanea. Verificare che gli accessi precedenti siano invariati.

### Predisposizione di una VPS esistente

I nuovi nodi usano la [procedura installer](installazione-vps.md#storage-box-e-spazio-temporaneo). Per una VPS esistente priva di profilo installare la release aggiornata, `restic`, `age`, `openssh-client` e `util-linux`. Verificare che `SHOPS_ROOT` e `SHOP_MODULE_ROOT` corrispondano alle directory `shops` e `modules` della stessa installazione. Scegliere l’identificativo `local` per il centrale e l’ID registrato per un satellite. Controllare prima che non esistano unità personalizzate `rp-check`, drop-in di backup, variabili Restic o `vault/settings` da preservare.

Da una copia verificata del progetto, come amministratore, impostare l’utente del servizio e preparare il mount. La variante seguente richiede il supporto kernel per `noswap`.

```sh
sudo env service_user=retepromo scratch_only=true size=128 options=noswap,noexec,nosuid,nodev bash -euo pipefail cmd/vps-installer/vault-system.sh
```

Nella sessione systemd dell’utente applicativo eseguire il secondo script, indicando il percorso assoluto dei sorgenti e l’ID corretto. Pianificare il riavvio web. Il controllo giornaliero resta inattivo fino al collegamento.

```sh
cd ~/.local/share/rp-shop
umask 077
node=local bash -euo pipefail /percorso/retepromo-shop-go/cmd/vps-installer/account.sh
systemctl --user restart rp-shop-web
```

Il drop-in imposta `SHOPS_STORAGE_NODE` e `SHOPS_BACKUP_HOME`. Il web legge il profilo attivo all’avvio e lo sostituisce a caldo dopo l’attivazione. I comandi di aggiornamento leggono gli stessi file. Ogni profilo usa una configurazione SSH autonoma tramite `-F`. Se manca il file di configurazione di un deposito già attivato il servizio segnala l’errore e blocca il ripiego su disco. I profili preesistenti gestiti da file restano separati. Pianificare una migrazione verificata prima di cambiarne la gestione.

Per recuperare il materiale di emergenza scaricare la ricevuta su una macchina isolata. Verificare lo SHA-256 rispetto al nome registrato, decifrare con `age -d -i recupero.agekey` ed estrarre in una directory privata vuota. Il tar contiene `store.env`, `shops.env` e `vault/password`. Ricreare una chiave SSH dedicata su quella macchina e autorizzarla sul subaccount. Usare il percorso `rp-<nodo>-<id>/data` annotato e il nome del nodo originale per il recupero. Proteggere i file estratti come segreti.

### Un hostname per nodo

Per mantenere la gestione storica tramite file, prima della fase servizi impostare `VPS_VAULTS` sul percorso di una directory privata esterna al repository. Salvare i file direttamente in questa directory, sostituendo `ID` con l'identificativo assegnato dall'installer alla VPS. Su Hetzner destinare a ogni subaccount una cartella scrivibile separata, ad esempio `Rete Promo SaaS/nodo-001-centrale` e `Rete Promo SaaS/laboratorio`. Abilitare il supporto SSH per la porta 23. Usare il [dominio e l'utente del subaccount](https://docs.hetzner.com/storage/storage-box/access/access-overview/) indicati in console.

| File | Contenuto su una sola riga, esclusa la chiave privata |
| --- | --- |
| `storage-box.conf` | `host-predefinito 23 ssh-ed25519 CHIAVE_HOST_BASE64 DESTINATARIO_AGE` |
| `ID.target` del primo nodo | `u123456-sub1.your-storagebox.de u123456-sub1` |
| `ID.target` del secondo nodo | `u123456-sub2.your-storagebox.de u123456-sub2` |
| `ID.key` di ciascun nodo | Chiave privata SSH dedicata al rispettivo subaccount |

Gli esempi sono fittizi. Verificare [l'impronta del server](https://docs.hetzner.com/storage/storage-box/general/#ssh-host-keys) per ciascun nome attraverso un canale indipendente. Nel profilo globale inserire il materiale pubblico base64 della chiave host verificata. Associare invece la parte pubblica di `ID.key` al subaccount. Conservare la chiave privata age separatamente. Nessuna credenziale amministrativa del box sulle VPS.

Con il profilo globale `ID.target` ammette `hostname utente` oppure il solo `utente` per mantenere l'host predefinito. Il nome esplicito sostituisce quello globale sia in `HostName` sia in `vault.hosts` per l'alias SSH `rp-vault`. Porta, chiave host Ed25519 e destinatario age restano comuni. Se il server presenta una chiave diversa la connessione si interrompe. Il repository Restic è relativo alla home del subaccount (`data`), così come le ricevute `recovery-*.age`. Senza file globale resta valido il formato storico `host utente ssh-ed25519 CHIAVE_HOST_BASE64 DESTINATARIO_AGE` con porta 22 e percorso `/repo/data`.

L'installer applica i file durante la configurazione dei servizi. Modificare `ID.target` da solo non aggiorna i nodi già installati e non sposta gli archivi esistenti. Per pgBackRest impostare lo stesso hostname e utente del nodo nel profilo descritto nella sezione 7.

### Temporanei in RAM nelle nuove installazioni

La fase Systemd crea e avvia `run-rpbackup.mount` e lo abilita al riavvio. Il mount `tmpfs` privato su `/run/rpbackup` appartiene a `retepromo`, con modo 0700 e opzioni `nodev,nosuid,noexec`. Il limite riguarda i file temporanei condivisi dai processi Restic. Il consumo di memoria dei processi si aggiunge a questo valore. La dismissione del nodo ferma e disabilita il mount gestito.

| Variabile del processo installer | Valore predefinito | Effetto |
|---|---|---|
| `VPS_VAULT_TMP_MIB` | `128` | Limite da 64 a 1024 MiB. Il filesystem cresce a richiesta. |
| `VPS_VAULT_ALLOW_SWAP` | `false` | Richiede `noswap`. Con `true` ammette che il kernel sposti pagine del tmpfs nello swap. |

Il kernel deve accettare [l'opzione noswap di tmpfs](https://man7.org/linux/man-pages/man5/tmpfs.5.html). Il laboratorio Ubuntu isolato su OrbStack ha richiesto `VPS_VAULT_ALLOW_SWAP=true`. Impostarlo esplicitamente solo se si accetta lo swap. Se il montaggio fallisce l'installer si ferma. Verificare `journalctl -u run-rpbackup.mount` e la compatibilità del kernel prima di riprovare. Una configurazione systemd preesistente diversa blocca la procedura. Per cambiare la quota di un nodo in uso pianificare una finestra senza processi Restic e allineare l'unità prima di riapplicare il profilo.

L'installer scrive `SHOPS_RESTIC_TMPDIR=/run/rpbackup` in `vault/settings`. Web, supervisore, comandi di recupero e controlli usano pacchetti Restic con obiettivo 4 MiB, cache disattivata e temporanei sul mount. Il limite di 4 MiB riguarda la dimensione obiettivo dei pacchetti. Il processo può mantenerne diversi contemporaneamente. L'applicazione lascia invariato il `TMPDIR` generale. In assenza del mount privato le operazioni falliscono. I vecchi profili senza `SHOPS_RESTIC_TMPDIR` mantengono il comportamento precedente. Aggiornare anche i binari applicativi quando si adotta il nuovo profilo.

Controlli sul nodo come `retepromo` dopo l'installazione e dopo un riavvio

```sh
systemctl is-active run-rpbackup.mount
findmnt -M /run/rpbackup
df -h /run/rpbackup
systemctl --user is-active rp-check.timer
cd ~/.local/share/rp-shop
# Profilo dal pannello, usare l’ID di questo nodo
control/current/bin/shop-recovery account status local
control/current/bin/shop-recovery account check local
# Per i soli profili storici usare invece
# . ./vault/env
# vault_restic cat config >/dev/null
```

Il controllo quotidiano del profilo gestito ha un limite complessivo di due ore. `scripts/check-vault.sh` attende fino a un'ora il lock del produttore e usa la stessa configurazione SSH. Alla saturazione del tmpfs verificare i processi attivi, gli eventuali residui e i log prima di riprovare. Non cancellare temporanei in uso. Conservare spazio separato per i dati ripristinati e per i WAL di PostgreSQL.

### Collaudo su OrbStack

Lo script `bash scripts/test-storage-box.sh` avvia un server SFTP temporaneo con accesso solo su loopback, due chroot e autenticazione a chiave. Il test inizializza due repository, verifica le configurazioni e rifiuta chiave SSH e password Restic incrociate. È possibile passare un comando di test come argomento. Container e credenziali vengono rimossi al termine. Non simula quote o snapshot ZFS del provider.

Per provare i profili generati dall'installer eseguire `bash scripts/test-storage-box.sh go test -count=1 -v ./cmd/vps-installer -run TestStorageBox`. Due client temporanei risolvono `node1.box.test` e `node2.box.test` sullo stesso deposito. Il nome predefinito è volutamente irraggiungibile. Ogni client scrive e rilegge un file via SFTP, apre il proprio repository Restic e verifica il rifiuto di una chiave host diversa.

### Collaudo degli account del 28 dicembre 2026

Il test facoltativo Linux `TestHetznerAccountRoundTrip` richiede un subaccount di laboratorio dedicato, `RP_ACCOUNT_LAB_USER`, `RP_ACCOUNT_LAB_IDENTITY` con il percorso della chiave già autorizzata, `shop-recovery` nel PATH, age e il mount privato. Ogni esecuzione crea una cartella casuale, ne stampa il nome e usa solo dati sintetici. Rimuovere la cartella di quella prova dopo le verifiche. La chiave nuova deve essere rifiutata prima dell’autorizzazione. Solo il test sostituisce la coppia con quella di laboratorio.

Su OrbStack sono riusciti il ciclo completo con Restic 0.18.1 e, in Ubuntu 24.04 con Restic 0.16.4, il percorso degli script dell’installer, il timer, la verifica integrale di due pacchetti e il ripristino in una directory vuota. Confrontati entrambi i file. Controllati anche la decifratura della ricevuta e il rifiuto della nuova chiave senza perdere l’accesso originario. Il test `TestStorageAccountLiveAgent` esercita il percorso locale e quello remoto sul socket del nodo. Richiede una radice di laboratorio isolata già collegata in `RP_STORAGE_AGENT_LAB` e l’ID in `RP_STORAGE_AGENT_ID`.

Nella prova della preview 417 su OrbStack, la chiave di laboratorio ha autorizzato una nuova chiave temporanea sul Box reale. Verificati SFTP, snapshot, ripristino, ricevuta e isolamento della rotazione fallita. In una seconda prova sullo stesso subaccount, dopo lo scollegamento e la riconnessione allo stesso repository è stato riletto lo snapshot originale. Il cambio tra utenti diversi è stato simulato. Rimossi i dati sintetici e verificato il file delle autorizzazioni identico all’originale. La password è stata provata sul server SSH isolato. Il test dell’installer automatico usa una funzione di autorizzazione simulata e verifica anche la sospensione e il giornale. Con `CHECK_AGE=1` il test Chromium controlla il kit scaricato con il comando locale `age`.

La pausa e la ripresa del lavoro sono coperte da `TestInstallerStorageResume`. Il test Chromium `tests/shop-console.mjs` usa il frontend compilato e risposte HTTP simulate a 375 e 1440 pixel. Il collaudo ha lasciato invariati gli accessi Hetzner e la configurazione dei backup effettivi del centrale.

### Collaudo dimensionale su SFTP reale

`TestLargeMediaRestore` viene eseguito solo su Linux con abilitazione esplicita. Genera i file casuali durante l'invio, verifica la rilettura dell'archivio e usa `shop-recovery` per ricostruire i file in una nuova directory. Confronta dimensione e SHA-256 per ogni file. Al termine Go rimuove l'estrazione locale. Gli snapshot restano nel repository di prova.

Usare una VM o un container dedicato, un subaccount di laboratorio, un alias `rp-vault` con verifica rigorosa, un nuovo repository Restic inizializzato nel percorso di prova e una password privata esterna al progetto. Il mount privato da 128 MiB è per Restic. Il volume vuoto `/restore` per l'estrazione deve avere almeno 4 GiB liberi. Installare il binario `shop-recovery` della stessa revisione nel `PATH`. Esempio nella macchina Linux con sorgenti e Go disponibili

```sh
export SHOPS_RESTIC_REPOSITORY="sftp:rp-vault:rp-size-${RUN_ID:?}/media"
export SHOPS_RESTIC_PASSWORD_FILE="${LAB_PASSWORD_FILE:?}"
export SHOPS_RESTIC_TMPDIR=/run/rpbackup SHOPS_BACKUP_NODE=size-lab
export TMPDIR=/restore
RP_LAB_LARGE=32MiB go test -count=1 -v -timeout 10m ./internal/storagebox -run '^TestLargeMediaRestore$'
RP_LAB_LARGE=3GiB go test -count=1 -v -timeout 90m ./internal/storagebox -run '^TestLargeMediaRestore$'
TMPDIR="$SHOPS_RESTIC_TMPDIR" RESTIC_REPOSITORY="$SHOPS_RESTIC_REPOSITORY" \
  RESTIC_PASSWORD_FILE="$SHOPS_RESTIC_PASSWORD_FILE" restic --no-cache -o sftp.connections=1 --pack-size 4 check --read-data
```

Il test da 3 GiB genera 96 file da 32 MiB. Prevedere circa tre riletture del contenuto se si esegue anche il controllo integrale del deposito. In un container senza sorgenti compilare il test Linux con `go test -c` e passare al binario `-test.v -test.run '^TestLargeMediaRestore$' -test.timeout=90m`.

### Misure del 28 dicembre 2026

Prova su OrbStack con subaccount Hetzner dedicato, dati sintetici e repository nuovi. I tempi dipendono da rete, concorrenza, CPU e comprimibilità dei dati.

| Prova | Risultato osservato |
|---|---|
| Media, Restic 0.18.1 | 3 GiB casuali in 96 file. Il produttore ha terminato in 5 min 46 s. Backup verificato in 15 min 52 s complessivi, inclusa la rilettura remota. |
| Recupero selezionando lo snapshot verificato | 9 min 58 s per estrarre l'intero archivio con `shop-recovery`. Controllati dimensione e SHA-256 di tutti i 96 file. |
| Controllo indipendente | `restic check --read-data` ha riletto 622 pacchetti su 622 senza errori. |
| Temporanei di Restic | Campionamento ogni 100 ms circa sul tmpfs da 128 MiB. Picco di 18.192 KiB (17,77 MiB), residuo zero. |
| Ubuntu 24.04, Restic 0.16.4 | Mount e timer operativi dopo il riavvio. Con solo 1 MiB libero sul tmpfs, tentativo da 32 MiB fallito senza nuovi snapshot. A spazio liberato, nuovo backup e recupero riusciti. |
| PostgreSQL 17, pgBackRest 2.58.0 | Database da 1.486.730.931 byte. Backup fisico in 107,4 s, verifica in 164 s. Rimossa la sorgente, recuperate su un nuovo cluster tutte le 180.000 righe, incluse 5.000 cancellate dopo il punto scelto. SHA-256 aggregato identico. |

Il container dei media aveva la radice in sola lettura. Il contatore `memory.peak` dell'intero container ha raggiunto circa 470 MiB prima del ripristino e 3,03 GiB dopo estrazione e confronto. Include anche la cache dei file. Dimensionare separatamente il tmpfs, la memoria dei processi e lo spazio necessario per ospitare il ripristino.

Il caricamento iniziale del database ha preceduto l'attivazione dei WAL. Il comando di ripristino fisico ha richiesto 14,45 s e l'avvio del database altri 4,84 s. Il tempo di provisioning e la verifica finale si aggiungono a questi valori. Il backup fisico di 280,7 MB riflette la compressione dei dati sintetici.

## 2. Streaming e verifica

Il monitor usa Restic senza cache. Backup e rilettura hanno un limite di una connessione SFTP per processo. Verificato con Restic 0.19.1. Richiedere CLI con snapshot_id completo, dump e tag JSON. database.dump è pg_dump custom. files.tar contiene alberi ordinati senza link e complete.rp contiene un tar (shop.json, media e solo immagini condivise autorizzate) seguito direttamente dal dump custom. Leggere con archive/tar fino a EOF, poi passare lo stesso reader a pg_restore. I blocchi vengono deduplicati da Restic, il produttore rilegge comunque i file. Il completo remoto manuale o automatico riapre il negozio prima del trasferimento dei contenuti. Vedere la sezione 10.

Nessun archivio temporaneo integrale. Restano buffer del processo, file privato effimero per PostgreSQL e temporanei interni della CLI. Per i nuovi flussi considerare soltanto snapshot verified. Un esito positivo richiede produttore e Restic riusciti, rilettura remota con SHA-256 corrispondente e pg_restore su destinazione nulla per i dump. Un errore può lasciare pending, mai utilizzabile come punto valido. Il controllo non equivale a una prova di avvio.

Test con bash scripts/test-storage-box.sh bash scripts/test-box-postgres.sh go test -count=1 ./internal/storagebox e bash scripts/test-transfer.sh. Il primo copre anche dump troncato e sorgente interrotta. Il secondo ripristina il registro in un database di prova.

## 3. Strategia distribuita

### Depositi separati per le nuove attivazioni

Il centrale e l’installer usano lo stesso profilo gestito. Con `SHOPS_BOX_LAYOUT=split-v1` il subaccount della VPS contiene tre repository Restic fratelli. Tutti usano la password del nodo e la stessa connessione SFTP autenticata. La ricevuta age include `vault/repositories.json` con le identità da controllare durante il recupero.

| Directory | Contenuto | Avvio |
| --- | --- | --- |
| `registry` | Registro SaaS | Timer autonomo |
| `database` | Dump periodici del centrale e dei negozi | Timer autonomo |
| `data` | Copie complete, media, kit e copie di servizio | Ciclo delle copie pesanti |

I timer verificano le scadenze ogni minuto. I dump dello stesso deposito rimangono in sequenza. Un trasferimento lungo su `data` lascia disponibili gli altri due depositi. Il limite di banda vale per processo. I tempi dipendono anche dal collegamento e dal numero di negozi.

Durante una copia lunga, i dump periodici del negozio possono proseguire anche se una modifica amministrativa è in attesa. Quando terminano le letture in corso, la modifica ha precedenza sulla copia pesante successiva. Se la modifica è già in corso, il timer dei database passa agli altri negozi e riprova al ciclo successivo. Il rinvio non registra un tentativo fallito e non sposta la scadenza.

Per il ripristino da CLI esportare le impostazioni del profilo e usare `shop-recovery box --repository database` oppure `--repository registry` con i consueti parametri. Il valore predefinito è `data`. Per i profili precedenti resta valido il deposito singolo. Il cambio di credenziali conserva lo schema e confronta le identità. Il servizio non sposta gli archivi esistenti e non inizializza nuovamente un deposito atteso assente. I controlli di integrità, la rotazione e la cancellazione esplicita coprono i diversi depositi.

La prova `TestStorageBoxCriticalDuringFull` mantiene aperto il trasferimento di una copia completa con una modifica amministrativa in coda. Prima di sbloccarlo richiede tre dump verificati, uno per il registro, uno per il centrale e uno per il negozio. Un secondo negozio in manutenzione deve essere saltato e recuperato al ciclo successivo. La prova `TestStorageBoxProbeWithoutLock` controlla la disponibilità durante una verifica esclusiva e richiede un errore per un deposito inesistente.

Per eseguire entrambe le prove nel laboratorio isolato usare `bash scripts/test-storage-box.sh bash scripts/test-box-postgres.sh bash scripts/storage-box/test-streams.sh`.


Il centrale trasmette la strategia al satellite sul canale di gestione durante status. Ogni nodo conserva l'ultima configurazione valida in SHOPS_ROOT/backup-policy.json, sostituita atomicamente. In assenza di file valgono 30 minuti per il registro, 60 per i database (anche centrale), 30 per i media dei negozi inclusi i caricamenti e 240 per il catalogo centrale. Frequenze da 5 a 1440 minuti. Priorità ai database, poi ai completi meno recenti tra le 02 e le 06 UTC, poi ai media. Con SHOPS_BACKUP_INITIAL_FULL il primo completo parte anche fuori finestra fino alla verifica. Retry dopo 5 minuti per tentativi conclusi con errore. Un ciclo lungo può ritardare i successivi.

Limite di banda in KiB/s per direzione (0 libero), partenza sfalsata per alias e un solo produttore per deposito tramite lock di sistema. Il lock è locale. Anche le letture di ripristino attendono il turno sullo stesso deposito. Il salvataggio mantiene l’esclusiva fino alla conferma `verified`, inclusa la rilettura. Il recupero selettivo la conserva fra verifica ed estrazione. Il comando di verifica da shell cede il lock a `shop-recovery` durante la lettura. Il test `TestStorageBoxReadDuringPromotion` simula la collisione e la cancellazione di una lettura in attesa. Nel dimensionare i nodi riservare capacità sul box per ripristini e manutenzione, compreso il limite di due connessioni per la pulizia Restic. Test con go test ./internal/shops ./internal/storagebox, inclusi finestra a cavallo della mezzanotte, persistenza, dati invalidi e lock.

### Catalogo condiviso

Nel profilo separato le copie automatiche dei negozi riutilizzano in `data` una versione verificata del catalogo per VPS. La versione è determinata dall’insieme ordinato delle impronte degli originali immutabili. Una variazione genera un nuovo archivio in streaming. Le copie manuali e di trasferimento restano autonome.

Ogni negozio salva in `rp-catalog.json` solo i digest autorizzati e il riferimento alla versione. Per il recupero usare il pannello o `shop-recovery box` aggiornato. Il comando Restic da solo estrae il riferimento. Il recupero legge il catalogo remoto e ricostruisce solo i percorsi richiesti verificando gli originali. Se un digest manca, la prova fallisce. Durante il recupero possono coesistere due letture SFTP. Per migrare il deposito conservare insieme le copie e le rispettive versioni del catalogo.

La rotazione raggruppa le copie per negozio e tipo anche fra diverse versioni. Elimina una versione condivisa solo dopo aver verificato che nessuno snapshot la richiami. Con la rotazione spenta le versioni restano nel deposito. Il collaudo `TestStorageBoxLinkedCatalog` controlla il riuso e l’isolamento di due negozi, la lettura del dump e la rimozione dell’ultima dipendenza.

## 4. Operazioni critiche

Con profilo attivo i comandi manuali, il pre-delete completo o solo database, il pre-transfer e le migrazioni usano lo stesso repository. La destinazione delle migrazioni passa al processo di gestione, mai al processo isolato del negozio. In caso di errore non si effettua una copia locale di emergenza. Il nome shop_…-boxfull-… identifica un punto remoto autenticato con SHOPS_KEY. La ripresa di una cancellazione controlla firma e rilettura. Il trasferimento conserva separatamente il proprio protocollo con staging temporaneo e sorgente trattenuta per rollback. Non dimensionare lo spazio per il solo backup durante un trasferimento.

Con Nessun backup la cancellazione esplicita rimuove i punti Restic con tag ID del negozio su ciascun nodo configurato. La liberazione dei blocchi richiede prune. Non elimina dati dal WAL, dagli snapshot del provider, dai precedenti backup di registro o dagli archivi storici privi del tag ID. Gestire la scadenza separatamente.

shop-release cerca vault/settings accanto a control, oppure le variabili del processo. Prima di migrare salva configuration.env, media e dump in complete.rp e sincronizza il riferimento nel log di attivazione. Controlla lock, assenza di altri client, registro migrazioni e originali. Senza profilo resta il comportamento storico. Per i nodi esistenti verificare configurazione dei servizi web e supervisore prima dell'attivazione. I vecchi backup non vengono spostati o eliminati.

Collaudo con bash scripts/test-storage-box.sh bash scripts/test-box-postgres.sh go test -p 1 -count=1 ./cmd/shop-release ./internal/shops -run 'RemoteDeployment|MigrationRemote|RemoteReference|LocalPreview' e test-transfer.sh per la compatibilità.

## 5. Pannello, allarmi e rotazione

In Negozi → Backup il titolare del centrale conferma con password la strategia. La propagazione avviene al prossimo status. Il pannello separa stato del nodo e deposito, data della sonda e spazio libero/totale comunicato da SFTP df in blocchi da 1 KiB. Non sommare dati di subaccount sullo stesso deposito. Un server senza statvfs può non rendere disponibile la quota. Il box di laboratorio mostra lo spazio del filesystem Docker. Soglia locale 85%, monitor HTTPS VPS_ALERT_URL per i nodi installati anche sotto il 10% libero e in caso di errori. Il pannello segnala completi mancanti oltre 26 ore anche con zero report.

Confermare la rotazione solo dopo aver verificato accesso e recupero. Di default è disabilitata. Fuori dalla finestra dei completi, ogni 23 ore al primo turno disponibile (anche a finestra di 24 ore), il nodo prende il lock, esegue restic check, applica forget e infine prune sul deposito dedicato. Raggruppamento per host e tag (ID, tipo). Mantiene l'ultima copia, le ultime 24 ore, i periodi configurati e il tag protected. Vengono rimossi anche i pending rp-v1 dello stesso host vecchi almeno 48 ore, esclusi protected e verified. Le copie legacy e gli snapshot del provider sono fuori rotazione. I periodi Restic sono riferiti alla copia più recente di ogni gruppo. Non gestisce le quote Hetzner né i suoi snapshot dal pannello.

Restic richiede un limite SFTP di almeno due connessioni per `prune`. Il monitor imposta `sftp.connections=2` per `forget --prune` e `prune`. Se il vecchio limite ha interrotto la pulizia, la rimozione dei riferimenti scaduti può essere già riuscita. Controllare i punti rimasti e il repository. A scrittori fermi, sul solo deposito interessato, completare la pulizia con `restic --no-cache -o sftp.connections=2 prune` e verificare con `restic --no-cache check --read-data`. Un nuovo `forget --prune` senza copie da rimuovere può saltare la pulizia. Il test di rotazione usa due date distanti per provocare una scadenza effettiva.

Controlli con npm run check, npm run types:check, npm run build, node --test tests/shop-network.test.mjs, scripts/test-shop-network.sh e bash scripts/test-storage-box.sh go test -count=1 ./internal/shops -run StorageBox.

## 6. Ripristino su destinazione vuota

Conservare fuori dal nodo le chiavi e i riferimenti firmati. In Negozi → Backup usare dominio originale e nome boxfull dello storico attività o della cancellazione. Ripristinare con la stessa identità SHOPS_KEY, accesso al repository originario, pacchetti compatibili e dominio libero. Non sostituire la chiave di un altro nodo popolato. Il primo passaggio controlla il flusso remoto, il secondo scrive media e dump direttamente nelle risorse nuove. Le immagini condivise sono verificate per digest e installate una alla volta. Riutilizzare un file esistente solo se l'originale coincide. Le sessioni vengono invalidate.

Sulla macchina di recupero isolata esportare SHOPS_RESTIC_REPOSITORY, SHOPS_RESTIC_PASSWORD_FILE e SHOPS_BACKUP_NODE del nodo perso. Per il profilo a basso consumo predisporre anche il mount privato ed esportare SHOPS_RESTIC_TMPDIR. Usare l'ID esadecimale completo dello snapshot verified. Eseguire i comandi con shop-recovery della release aggiornata.

```sh
shop-recovery box --snapshot "$MEDIA" --source files.tar --file media/example/original --output /restore/selected
shop-recovery box --snapshot "$NODE" --source files.tar --output /restore/node
shop-recovery box --snapshot "$DB" --source database.dump --env /restore/isolated.env
shop-recovery box --snapshot "$DEPLOY" --source complete.rp --env /restore/central.env
```

Per --env usare file privato, database vuoto e servizi spenti. L'ultimo comando è per il pre-update centrale, richiede le stesse chiavi e destinazione media inesistente. Le immagini possono essere già pubblicate se PostgreSQL fallisce. In tal caso mantenere il target isolato. Con --output si estrae solo il tar, senza dump, in una directory nuova. Non usare dati reali di pagamento per le prove.

SHOPS_BACKUP_HOME indica la radice standard rp-shop e abilita il kit node giornaliero. Include store.env, shops.env, registro di attivazione, release attiva, registro moduli, installazioni verificate e strategia se presente. Trattarlo come materiale segreto. Reinstallare servizi, token IPC, configurazioni esterne dei moduli e accessi SSH. Verificare firme, versioni, permessi, collegamento current e percorsi prima dell'avvio. Il kit richiede anche dati PostgreSQL e media. Non è un'immagine del sistema operativo.

Test con bash scripts/test-storage-box.sh bash scripts/test-box-postgres.sh go test -p 1 -count=1 ./cmd/shop-recovery ./internal/storagebox ./internal/shops . -run 'TestBoxRecovery|TestSafeExtraction|TestStorageBoxShop|TestNodeFiles'. Comprende ripristino di 10.000 righe in un DB nuovo, un file selezionato e il ciclo creazione, copia manuale, eliminazione con copia, dominio errato e ripristino di un negozio sintetico.

## 7. Protezione fisica PostgreSQL e recupero a un punto nel tempo

Il laboratorio usa Docker su OrbStack. Il server SSH espone SFTP sulla 23 del container con pubblicazione solo su loopback e porta host casuale. I due subaccount hanno chroot separate. Dall'interno del container i repository sono /box/node1/repo/data e /box/node2/repo/data. Il test PITR usa /box/node2/repo/pg, indipendente dal repository Restic. Il server, i cluster e il materiale segreto temporaneo vengono eliminati al termine. Le immagini Docker restano disponibili. Non vi è alcun deposito persistente in questo laboratorio.

Eseguire dalla radice con Bash, Docker OrbStack, Go, OpenSSH, Python 3, Restic e client PostgreSQL.

```sh
bash scripts/test-storage-box.sh bash scripts/test-box-postgres.sh bash scripts/storage-box/test-streams.sh
bash scripts/test-storage-box.sh bash scripts/storage-box/test-pitr.sh
```

La prima prova include archivi cifrati, deduplicazione, controllo integrale del repository e ricostruzione di un negozio su un secondo cluster PostgreSQL con una radice vuota. La seconda usa PostgreSQL 17 e pgBackRest 2.58.0 con SFTP, chiave host verificata e cifratura AES-256-CBC. Crea un backup fisico, inserisce un ordine, fissa un punto nominato, sostituisce l'ordine e interrompe l'accesso SFTP. Controlla errore e ripresa tramite pg_stat_archiver, elimina l'intera sorgente e usa un nuovo container per il recupero. L'ordine originale deve esistere e il successivo deve essere assente.

### Predisposizione di un nodo dedicato

Durante il collaudo su Hetzner, OpenSSH ha usato Ed25519 e pgBackRest 2.58.0 con libssh2 ha negoziato ECDSA. La chiave privata del subaccount è rimasta Ed25519. L'installer prepara `/var/lib/postgresql/rp-box/known_hosts` come `postgres` con l'indirizzo effettivo del nodo. Aggiunge le chiavi pubbliche ECDSA e RSA del provider solo per host sotto `.your-storagebox.de`, porta 23 e impronta Ed25519 ufficiale. Per gli altri server usa solo la chiave dichiarata. Un file esistente diverso interrompe l'installazione. Verificare eventuali rotazioni con la [lista ufficiale Hetzner](https://docs.hetzner.com/storage/storage-box/general/#ssh-host-keys) e mantenere il [controllo strict di pgBackRest](https://pgbackrest.org/configuration.html#section-repository). Il test `TestStorageBoxPinnedPostgresHosts` confronta tutte le impronte.

Il percorso assoluto si ricava con `pwd` in SFTP, ad esempio `/home/pg` se la home esposta è `/home`. Il generatore usa `repo1-bundle=y` in `[global:backup]` per raggruppare i file piccoli. La preparazione delle chiavi host lascia separati identità del client, passphrase, configurazione del cluster, abilitazione dei WAL e timer fisico.

1. Prima di attivare il servizio verificare su una destinazione di collaudo la versione di pgBackRest con libssh2, i permessi SFTP, il percorso assoluto esposto al subaccount e il numero di connessioni disponibili. Usare una directory distinta per cluster. Verificare chiavi host e impronte con il provider. Conservare separatamente chiavi e configurazioni di recupero cifrate.
2. Come postgres predisporre /var/lib/postgresql/rp-box privata con identity e identity.pub. Controllare known_hosts generato dall'installer o predisporlo se assente (host tra parentesi quadre e porta per SSH non standard). Generare il profilo una volta sola. Il generatore rifiuta sovrascritture. Per il recupero conservare **la stessa passphrase** e il profilo originale fuori dalla VPS e dallo Storage Box.
3. I comandi seguenti sono un esempio da adattare a sistema e subaccount. Su Ubuntu verificare i percorsi effettivi con SHOW data_directory, SHOW unix_socket_directories e SHOW port. Aggiungere le impostazioni di scripts/storage-box/postgresql.conf al cluster dedicato durante manutenzione autorizzata. Richiede riavvio di PostgreSQL. Evitare di sostituire un archive_command preesistente senza migrazione controllata.

```sh
python3 scripts/storage-box/configure.py --host "$BOX_HOST" --account "$BOX_USER" \
  --directory "$BOX_PG_PATH" --pgdata /var/lib/postgresql/17/main \
  --socket /var/run/postgresql --output /var/lib/postgresql/rp-box/pgbackrest.conf
# Dopo aver configurato e riavviato il cluster
cfg=/var/lib/postgresql/rp-box/pgbackrest.conf
pgbackrest --config="$cfg" --stanza=rp stanza-create
pgbackrest --config="$cfg" --stanza=rp check
pgbackrest --config="$cfg" --stanza=rp --type=full backup
pgbackrest --config="$cfg" --stanza=rp info
```

4. Installare rp-pg-full.service e rp-pg-full.timer in /etc/systemd/system dopo aver verificato il percorso del binario. Abilitare il timer dopo daemon-reload. Backup fisico giornaliero alle 00:15 UTC con ritardo casuale massimo 30 minuti. Conservazione dei 15 completi e dei WAL necessari. Verificare gli esiti di systemd e pgBackRest info. I timer fisici richiedono privilegi di sistema, separati dal pannello dei backup logici.
5. Il monitor campiona pg_stat_archiver ogni minuto e mostra ultimo invio o errore. Un archivio inattivo non certifica un guasto né la presenza di un backup di base. Il timeout di 180 secondi favorisce l'invio con traffico basso, senza garanzia di RPO. In mancanza di SFTP PostgreSQL conserva i segmenti in pg_wal e può riempire il disco. Sorvegliare lo spazio anche fuori dall'app, ripristinare il deposito o aumentare la capacità e, se necessario, fermare gli scrittori. Non scartare segmenti e non forzare successi fittizi.

### Perdita del nodo

Isolare la vecchia VPS e impedire doppie scritture. Su destinazione privata senza traffico usare stessa major PostgreSQL, architettura e percorsi compatibili, stesso profilo e directory dati vuota. Ripristinare anche configurazioni PostgreSQL esterne alla directory dati. Esempio per un punto nominato esistente nell'archivio:

```sh
pgbackrest --config="$cfg" --stanza=rp --type=name --target="$POINT" \
  --target-action=promote --archive-mode=off restore
```

Avviare il cluster isolato, verificare timeline e dati. Per recuperare un solo negozio esportare il database interessato da questa istanza e riconciliare media e transazioni esterne. Per la sostituzione del nodo ricostruire il kit, i media e le configurazioni, verificare le firme, eseguire doctor e controllare worker e domini prima della riapertura. Riattivare l'archiviazione e creare un nuovo completo prima delle scritture. Il PITR riguarda PostgreSQL. I file e i servizi esterni hanno una cronologia distinta. Il laboratorio non certifica il recupero integrale di una VPS Hetzner né i tempi per un catalogo di produzione.

Riferimenti operativi per [pgBackRest SFTP](https://pgbackrest.org/configuration.html), [recupero pgBackRest](https://pgbackrest.org/command.html) e [archiviazione continua PostgreSQL 17](https://www.postgresql.org/docs/17/continuous-archiving.html).

## 8. Interruzioni e diagnostica

Restic riceve SIGINT alla cancellazione del contesto e dispone di 15 secondi per chiudere. Sotto il lock locale del file password, prima della scrittura, del controllo o della pulizia, il nodo elenca i lock del deposito dedicato. Solo se **tutti** appartengono allo stesso hostname e i rispettivi PID sono inesistenti esegue `restic unlock` e verifica nuovamente. Host diverso, PID riusato, operazione attiva o formato sconosciuto richiedono attesa o verifica manuale. Evitare di condividere repository tra VPS e non forzare mai lo sblocco globale. Un lock del vecchio hostname dopo ricostruzione richiede verifica dell'assenza di altri client.

Lo storico riporta fase e causa classificata senza stderr o credenziali. Il timeout non impedisce di registrare la fine del tentativo. Una connessione raggiungibile da sola non certifica la promozione. Collaudo su SFTP e PostgreSQL temporanei con `bash scripts/test-storage-box.sh bash scripts/test-box-postgres.sh go test -count=1 -p 1 ./internal/storagebox ./internal/shops ./cmd/shop-recovery -run 'StorageBox|DiagnosticPrivacy|TestBoxRecovery'`. TestStorageBoxInterrupted rifiuta il lock vivo, termina forzatamente il produttore di prova e controlla promozione e integrità successive.

## 9. Copie e ripristini dal pannello

Negozi → Backup → Backup e ripristino manuale. L'avvio richiede la conferma del proprietario. Il servizio applicativo che detiene il registro esegue un'operazione manuale alla volta con un limite di 12 ore. La password resta fuori dal lavoro. La pagina interroga lo stato ogni tre secondi e può essere chiusa. Il registro conserva l'ultimo esito per proprietario, compreso il riferimento dell'archivio. Il progresso mostra la fase effettiva senza stimare una percentuale.

Interrompi invia una cancellazione cooperativa legata all'identificativo e al proprietario. Un'operazione già conclusa può aver avuto effetto. Dopo il riavvio controllare storico, dominio e ultimo punto verificato. Prepara nuovo tentativo ripopola il modulo e richiede una nuova conferma. Nessuna riscrittura automatica di un negozio. Anche i tentativi automatici rimasti aperti vengono marcati terminati al riavvio per consentire il successivo tentativo.

Collaudi con TestStorageBoxManualLifecycle su PostgreSQL temporaneo e `bash scripts/test-transfer.sh` per copia e ripristino effettivi dopo la cancellazione del contesto HTTP, verifica del contratto e del registro.

## 10. Durata del fermo e priorità

Con Storage Box, il completo automatico e quello manuale attendono il turno Restic a negozio aperto. Dopo il drenaggio si esporta uno snapshot PostgreSQL in sola lettura, si raccolgono metadati, percorsi autorizzati del catalogo e inventario dei media in memoria. Questa preparazione ha un minuto di budget, oltre al drenaggio e alla riapertura. Il trasferimento dei contenuti e pg_dump --snapshot avvengono a negozio riaperto. File sopraggiunti saranno inclusi al giro successivo. Sostituzioni, variazioni rilevate o file mancanti invalidano il tentativo. Nessuna copia integrale in locale. Monitorare il costo della transazione aperta fino al termine del dump e la memoria per inventari molto grandi.

Solo con i profili storici a deposito unico si rivalutano registro e database fra i lavori pesanti. Nei nuovi profili i due timer sono indipendenti. Budget di 12 ore per completo, media e kit, due ore per le altre copie automatiche. Le frequenze sono obiettivi e il ritardo può superare l'intervallo. Per ridurre la perdita di ordini serve anche WAL. Cancellazioni, trasferimenti e modalità locale mantengono le proprie garanzie di arresto.

TestStorageBoxShop su OrbStack verifica HTTP 200 prima del trasferimento e l'esclusione, al ripristino, di un file nato dopo lo snapshot. TestInventoryChanges rifiuta una modifica durante la cattura.

## 11. Allarmi e conservazione

Il pannello dell’installer distingue ritardi ed errori di integrità. Il monitor esterno dell’installer e il monitor systemd del nodo leggono lo stesso stato dell’agente. Il primo usa `VPS_ALERT_URL`, il secondo conserva localmente le transizioni in attesa di un canale configurato. Consultare la [procedura multi-VPS](gestione-multi-vps.md) per configurare il recapito e le sonde. Il timer locale non può notificare la perdita totale del proprio nodo.

Il pannello e l'agente segnalano registri, database, media, completi, kit atteso e rotazione abilitata privi di verifica oppure oltre l'intervallo più una tolleranza del 10% (minimo cinque minuti). Durante la prima acquisizione sono visibili anche i punti ancora mancanti. Il monitor indipendente con `vault` abilitato usa le scadenze del nodo o soglie di riserva sui nodi precedenti. Installare il monitor e provare l'invio con i recapiti operativi prima dell'apertura.

L’installer configura `rp-check.timer` ai minuti 10 e 40 UTC. Per i profili gestiti esegue `account scheduled-check` fuori dalla finestra dei completi. Se la finestra supera 12 ore, riserva ai completi le prime 12 per lasciare tempo ai controlli. Durante una rotazione rinvia il controllo. Durante un backup sullo stesso deposito aspetta al massimo un secondo e continua sugli altri. La sonda di disponibilità legge la configurazione con `--no-lock`, quindi il controllo esclusivo non genera falsi allarmi e la sonda non interferisce con la conferma delle copie.

Il controllo avanza per dodicesimi deterministici con `restic check --read-data-subset=n/12`. Una singola parte ha un limite di 3 minuti sui depositi critici o storici e 15 minuti su `data` separato. I progressi sono nel profilo in `integrity.json`. Solo il completamento di tutti i depositi aggiorna l’ultimo esito positivo. La verifica successiva può iniziare dopo 12 ore. Un errore o 36 ore senza conferma generano l’allarme. I pacchetti aggiunti a una parte già controllata sono coperti dal ciclo successivo. Per un controllo immediato usare `shop-recovery account check NODO`, che esegue tutte le parti rilasciando il blocco tra i passaggi.

I timer installati prima di questo aggiornamento vanno rigenerati con l’installer. Il profilo senza collegamento non genera una verifica positiva. La rotazione, se abilitata, rimane fuori dalla finestra dei completi salvo programmazione continua e ha un limite di tre minuti per deposito critico. Se i limiti vengono superati, verificare gli allarmi, la banda e le dimensioni prima di considerare valido il ciclo.

Collaudi di rotazione su SFTP, protezione pending, cancellazione ripetibile, riavvio e controllo integrale su PostgreSQL temporaneo con `bash scripts/test-storage-box.sh bash scripts/test-box-postgres.sh bash scripts/storage-box/test-streams.sh`. Per gli allarmi eseguire anche `python3 -B -m unittest discover -s scripts -p test_monitor_fleet.py`.

## 12. Recupero selettivo e perdita del nodo

In Negozi → Backup → Ripristino selezionare il completo oppure l'ultimo database o i media verificati del nodo centrale, inclusi i negozi locali. Confermare con la password del proprietario. La selezione resta vincolata al registro, al dominio, all'ID del negozio, al tipo e al nodo Restic. Il servizio rifiuta punti superati o pending. Il negozio attivo rimane online. La riconciliazione di ordini, transazioni e file è separata. Per altri nodi o versioni precedenti usare la CLI della sezione 6.

Configurare solo sul servizio web del centrale le eventuali destinazioni. Nessun URL o percorso di scrittura viene accettato dal browser.

- `SHOPS_RECOVERY_DATABASE_URL` indica un PostgreSQL isolato con indirizzo diverso, database vuoto da template0 di nome rp_recovery_ seguito da lettere minuscole, numeri o underscore. Usare un ruolo dedicato senza privilegi di amministrazione e nessun altro client. Preparare una nuova destinazione vuota per ripetere il recupero. Il caricamento usa una transazione unica.
- `SHOPS_RECOVERY_MEDIA_ROOT` è il punto di montaggio esterno dedicato in modalità 0700, senza link, su dispositivo distinto da directory padre e cartella negozi. Supportare rename esclusivo. I file vengono pubblicati sotto l'ID del punto senza sovrascrivere. Se manca il mount l'operazione fallisce.

Per PostgreSQL fisico configurare il profilo separato della sezione 7 e copiare postgresql.conf come /var/lib/postgresql/rp-box/archive.conf. Come postgres sul cluster dedicato fermo eseguire `sh scripts/storage-box/pitr.sh prepare /percorso/postgresql.conf` con il vero file di configurazione. Verificare anche gli include esistenti. Dopo l'avvio usare `sh scripts/storage-box/pitr.sh bootstrap` per inizializzazione, verifica e prima base, quindi installare il timer giornaliero. Conservare fuori dal nodo anche configurazione cifrante pgBackRest e accesso SFTP del profilo PostgreSQL.

In emergenza isolare l'origine, ricostruire sistema, major PostgreSQL e strumenti su macchina vuota, recuperare kit e credenziali fuori nodo. Preparare la directory dati vuota e il profilo recuperato. Eseguire come postgres `sh scripts/storage-box/pitr.sh recover time "2026-12-28 15:00:00+00"` sostituendo l'istante UTC oppure `recover name NOME`. Avviare in isolamento, attendere pg_is_in_recovery() falso, verificare gli ordini e ripristinare i media. Controllare account, moduli, indirizzi, code e stato dei pagamenti prima di riaprire il traffico. L'archiviazione viene esclusa sul clone. Ricreare protezione e prova di recupero prima di promuoverlo.

TestStorageBoxSelective recupera 10.000 righe su un secondo cluster e i media in una radice di prova. Verifica isolamento, rifiuto della destinazione occupata e assenza di sovrascrittura. `bash scripts/test-storage-box.sh bash scripts/storage-box/test-pitr.sh` verifica sia il punto nominato sia il timestamp dopo rimozione dell'origine.

## 13. Prove periodiche e criteri per la produzione

Il workflow SaaS esegue le integrazioni SFTP, PostgreSQL, trasferimento del registro, PITR, monitor e simulazione dello snapshot del provider. In Chromium la console copre selezione, stato dopo ricarica, interruzione e nuovo tentativo a 375 e 1440 px. La schedulazione giornaliera e l'avvio manuale comprendono 3 GiB. La disponibilità delle esecuzioni dipende da GitHub Actions e dal branch predefinito. I push di sviluppo con skip ci non costituiscono un'attestazione di CI.

```sh
bash scripts/test-storage-box.sh bash scripts/storage-box/test-snapshots.sh
RP_LAB_LARGE=3GiB bash scripts/test-storage-box.sh bash scripts/storage-box/test-size.sh
bash scripts/test-network-recovery.sh
bash scripts/test-transfer.sh
```

La simulazione copia un piccolo repository fuori dal chroot, ne verifica l'inaccessibilità all'utente SFTP e recupera in un nuovo percorso dopo la perdita di accesso all'originale. In produzione configurare gli [snapshot automatici dello Storage Box](https://docs.hetzner.com/storage/storage-box/snapshots/) con un account amministrativo esterno alle VPS. Verificare quota, date e recupero su copia separata. Il ripristino globale può eliminare modifiche successive su tutto il Box. Mantenere anche una copia indipendente con credenziali di cancellazione non disponibili al nodo. Una simulazione non abilita queste protezioni presso il provider.

Prova del 28 dicembre 2026 su VM OrbStack Debian 13 vuota, SFTP in container separato, Restic 0.18.0, area temporanea privata di 128 MiB. Il flusso di 96 file sintetici da 32 MiB ha terminato l'invio in 17,62 s e la verifica in 35,64 s complessivi. Ripristino in 17,16 s e confronto SHA-256 riuscito per 96 su 96. Prova separata del negozio in radice vuota su altro cluster PostgreSQL 17 in 1,83 s fino alla readiness, con ordine precedente incluso e quello successivo escluso. Il test di interruzione su Restic 0.16.4 ha recuperato il lock abbandonato. Non estrapolare i tempi alla rete reale o alla ricostruzione dell'intera VPS.

Obiettivi iniziali da misurare su infrastruttura equivalente alla produzione. Perdita massima di cinque minuti per gli ordini con WAL, un'ora per i media, negozio disponibile entro un'ora e nodo entro quattro ore. Il predefinito del catalogo centrale di quattro ore deve essere ridotto per perseguire l'ora sui media. Verificare periodicamente il recupero con dati rappresentativi, cronometrando dal fermo fino a verifica di ordini, allegati, servizi, code, pagamenti, TLS e accesso dei clienti. Ripetere dopo modifiche a chiavi, schema o destinazione.

## Collaudo dei depositi separati su OrbStack, 28 dicembre 2026

SFTP con due chroot locali, PostgreSQL usa e getta e credenziali sintetiche. Nessun accesso al fornitore. Il collaudo ha mantenuto aperta la copia completa mentre registro e database completavano i dump. Ha verificato il rientro di un lettore in attesa della conferma, il recupero del catalogo per due negozi e il controllo a dodicesimi con un deposito occupato. La prova indipendente con `RP_LAB_LARGE=3GiB bash scripts/test-storage-box.sh bash scripts/storage-box/test-size.sh` ha verificato il backup in 35,48 secondi e il ripristino in 17,10 secondi, con 96 impronte SHA-256 corrispondenti. Sono tempi della rete locale simulata.

I test su monitor e installer usano destinatari di prova e controllano gli avvisi per ritardo e integrità simultanei, il rientro e le notifiche in sospeso. L’installazione ripetuta conserva il file di configurazione. Il collaudo non certifica un recapito esterno di produzione.
