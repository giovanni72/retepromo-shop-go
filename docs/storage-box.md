# Deposito globale RetePromo

## 1. Profilo e laboratorio

### Un hostname per nodo

Prima della fase servizi impostare `VPS_VAULTS` sul percorso di una directory privata esterna al repository. Salvare i file direttamente in questa directory, sostituendo `ID` con l'identificativo assegnato dall'installer alla VPS. Su Hetzner destinare a ogni subaccount una cartella scrivibile separata, ad esempio `Rete Promo SaaS/nodo-001-centrale` e `Rete Promo SaaS/laboratorio`. Abilitare il supporto SSH per la porta 23. Usare il [dominio e l'utente del subaccount](https://docs.hetzner.com/storage/storage-box/access/access-overview/) indicati in console.

| File | Contenuto su una sola riga, esclusa la chiave privata |
| --- | --- |
| `storage-box.conf` | `host-predefinito 23 ssh-ed25519 CHIAVE_HOST_BASE64 DESTINATARIO_AGE` |
| `ID.target` del primo nodo | `u123456-sub1.your-storagebox.de u123456-sub1` |
| `ID.target` del secondo nodo | `u123456-sub2.your-storagebox.de u123456-sub2` |
| `ID.key` di ciascun nodo | Chiave privata SSH dedicata al rispettivo subaccount |

Gli esempi sono fittizi. Verificare [l'impronta del server](https://docs.hetzner.com/storage/storage-box/general/#ssh-host-keys) per ciascun nome attraverso un canale indipendente. Nel profilo globale inserire il materiale pubblico base64 della chiave host verificata. Associare invece la parte pubblica di `ID.key` al subaccount. Conservare la chiave privata age separatamente. Nessuna credenziale amministrativa del box sulle VPS.

Con il profilo globale `ID.target` ammette `hostname utente` oppure il solo `utente` per mantenere l'host predefinito. Il nome esplicito sostituisce quello globale sia in `HostName` sia in `vault.hosts` per l'alias SSH `rp-vault`. Porta, chiave host Ed25519 e destinatario age restano comuni. Se il server presenta una chiave diversa la connessione si interrompe. Il repository Restic è relativo alla home del subaccount (`data`), così come le ricevute `recovery-*.age`. Senza file globale resta valido il formato storico `host utente ssh-ed25519 CHIAVE_HOST_BASE64 DESTINATARIO_AGE` con porta 22 e percorso `/repo/data`.

L'installer applica i file durante la configurazione dei servizi. Modificare `ID.target` da solo non aggiorna i nodi già installati e non sposta gli archivi esistenti. Per pgBackRest impostare separatamente lo stesso hostname e utente del nodo nel profilo descritto nella sezione 7.

### Collaudo su OrbStack

Lo script `bash scripts/test-storage-box.sh` avvia un server SFTP temporaneo con accesso solo su loopback, due chroot e autenticazione a chiave. Il test inizializza due repository, verifica le configurazioni e rifiuta chiave SSH e password Restic incrociate. È possibile passare un comando di test come argomento. Container e credenziali vengono rimossi al termine. Non simula quote o snapshot ZFS del provider.

Per provare i profili generati dall'installer eseguire `bash scripts/test-storage-box.sh go test -count=1 -v ./cmd/vps-installer -run TestStorageBox`. Due client temporanei risolvono `node1.box.test` e `node2.box.test` sullo stesso deposito. Il nome predefinito è volutamente irraggiungibile. Ogni client scrive e rilegge un file via SFTP, apre il proprio repository Restic e verifica il rifiuto di una chiave host diversa.

## 2. Streaming e verifica

Il monitor usa Restic senza cache e con una connessione SFTP per processo. Verificato con Restic 0.19.1. Richiedere CLI con snapshot_id completo, dump e tag JSON. database.dump è pg_dump custom. files.tar contiene alberi ordinati senza link e complete.rp contiene un tar (shop.json, media e solo immagini condivise autorizzate) seguito direttamente dal dump custom. Leggere con archive/tar fino a EOF, poi passare lo stesso reader a pg_restore. I blocchi vengono deduplicati da Restic, il produttore rilegge comunque i file. Il completo sospende il negozio durante la produzione, lo riapre prima della rilettura.

Nessun archivio temporaneo integrale. Restano buffer del processo, file privato effimero per PostgreSQL e temporanei interni della CLI. Per i nuovi flussi considerare soltanto snapshot verified. Un esito positivo richiede produttore e Restic riusciti, rilettura remota con SHA-256 corrispondente e pg_restore su destinazione nulla per i dump. Un errore può lasciare pending, mai utilizzabile come punto valido. Il controllo non equivale a una prova di avvio.

Test con bash scripts/test-storage-box.sh bash scripts/test-box-postgres.sh go test -count=1 ./internal/storagebox e bash scripts/test-transfer.sh. Il primo copre anche dump troncato e sorgente interrotta. Il secondo ripristina il registro in un database di prova.

## 3. Strategia distribuita

Il centrale trasmette la strategia al satellite sul canale di gestione durante status. Ogni nodo conserva l'ultima configurazione valida in SHOPS_ROOT/backup-policy.json, sostituita atomicamente. In assenza di file valgono 30 minuti per il registro, 60 per i database (anche centrale), 30 per i media dei negozi inclusi i caricamenti e 240 per il catalogo centrale. Frequenze da 5 a 1440 minuti. Priorità ai database, poi ai completi meno recenti tra le 02 e le 06 UTC, poi ai media. Con SHOPS_BACKUP_INITIAL_FULL il primo completo parte anche fuori finestra fino alla verifica. Retry dopo 5 minuti per tentativi conclusi con errore. Un ciclo lungo può ritardare i successivi.

Limite di banda in KiB/s per direzione (0 libero), partenza sfalsata per alias e un solo produttore per file password tramite lock di sistema. Una connessione SFTP per processo Restic. Il lock è locale, non una quota distribuita. Dimensionare i nodi per il limite del box, riservare connessioni a manutenzione e ripristini. Se necessario assegnare TMPDIR su filesystem con quota per i temporanei della CLI. Test con go test ./internal/shops ./internal/storagebox, inclusi finestra a cavallo della mezzanotte, persistenza, dati invalidi e lock.

## 4. Operazioni critiche

Con profilo attivo i comandi manuali, il pre-delete completo o solo database, il pre-transfer e le migrazioni usano lo stesso repository. La destinazione delle migrazioni passa al processo di gestione, mai al processo isolato del negozio. In caso di errore non si effettua una copia locale di emergenza. Il nome shop_…-boxfull-… identifica un punto remoto autenticato con SHOPS_KEY. La ripresa di una cancellazione controlla firma e rilettura. Il trasferimento conserva separatamente il proprio protocollo con staging temporaneo e sorgente trattenuta per rollback. Non dimensionare lo spazio per il solo backup durante un trasferimento.

Con Nessun backup la cancellazione esplicita rimuove i punti Restic con tag ID del negozio su ciascun nodo configurato. La liberazione dei blocchi richiede prune. Non elimina dati dal WAL, dagli snapshot del provider, dai precedenti backup di registro o dagli archivi storici privi del tag ID. Gestire la scadenza separatamente.

shop-release cerca vault/settings accanto a control, oppure le variabili del processo. Prima di migrare salva configuration.env, media e dump in complete.rp e sincronizza il riferimento nel log di attivazione. Controlla lock, assenza di altri client, registro migrazioni e originali. Senza profilo resta il comportamento storico. Per i nodi esistenti verificare configurazione dei servizi web e supervisore prima dell'attivazione. I vecchi backup non vengono spostati o eliminati.

Collaudo con bash scripts/test-storage-box.sh bash scripts/test-box-postgres.sh go test -p 1 -count=1 ./cmd/shop-release ./internal/shops -run 'RemoteDeployment|MigrationRemote|RemoteReference|LocalPreview' e test-transfer.sh per la compatibilità.

## 5. Pannello, allarmi e rotazione

In Negozi → Backup il titolare del centrale conferma con password la strategia. La propagazione avviene al prossimo status. Il pannello separa stato del nodo e deposito, data della sonda e spazio libero/totale comunicato da SFTP df in blocchi da 1 KiB. Non sommare dati di subaccount sullo stesso deposito. Un server senza statvfs può non rendere disponibile la quota. Il box di laboratorio mostra lo spazio del filesystem Docker. Soglia locale 85%, monitor HTTPS VPS_ALERT_URL per i nodi installati anche sotto il 10% libero e in caso di errori. Il pannello segnala completi mancanti oltre 26 ore anche con zero report.

Confermare la rotazione solo dopo aver verificato accesso e recupero. Di default è disabilitata. Ogni giorno nell'ora successiva alla finestra, lock, restic check, forget con prune solo su snapshot rp-v1 e verified dello stesso host. Raggruppamento per host e tag (ID, tipo). Mantiene l'ultima copia, le ultime 24 ore, i periodi configurati e il tag protected. Snapshot senza questi tag, legacy, pending e snapshot del provider sono fuori rotazione. I periodi Restic sono riferiti alla copia più recente di ogni gruppo. Non gestisce le quote Hetzner né i suoi snapshot dal pannello.

Controlli con npm run check, npm run types:check, npm run build, node --test tests/shop-network.test.mjs, scripts/test-shop-network.sh e bash scripts/test-storage-box.sh go test -count=1 ./internal/shops -run StorageBox.

## 6. Ripristino su destinazione vuota

Conservare fuori dal nodo le chiavi e i riferimenti firmati. In Negozi → Backup usare dominio originale e nome boxfull dello storico attività o della cancellazione. Ripristinare con la stessa identità SHOPS_KEY, accesso al repository originario, pacchetti compatibili e dominio libero. Non sostituire la chiave di un altro nodo popolato. Il primo passaggio controlla il flusso remoto, il secondo scrive media e dump direttamente nelle risorse nuove. Le immagini condivise sono verificate per digest e installate una alla volta. Riutilizzare un file esistente solo se l'originale coincide. Le sessioni vengono invalidate.

Sulla macchina di recupero isolata esportare SHOPS_RESTIC_REPOSITORY, SHOPS_RESTIC_PASSWORD_FILE e SHOPS_BACKUP_NODE del nodo perso. Usare l'ID esadecimale completo dello snapshot verified. Esempi con shop-recovery della release aggiornata:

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

1. Prima di attivare il servizio verificare su una destinazione di collaudo la versione di pgBackRest con libssh2, i permessi SFTP, il percorso assoluto esposto al subaccount e il numero di connessioni disponibili. Usare una directory distinta per cluster. Verificare chiavi host e impronte con il provider. Conservare separatamente chiavi e configurazioni di recupero cifrate.
2. Come postgres predisporre /var/lib/postgresql/rp-box privata con identity, identity.pub e known_hosts (host tra parentesi quadre e porta per SSH non standard). Generare il profilo una volta sola. Il generatore rifiuta sovrascritture. Per il recupero conservare **la stessa passphrase** e il profilo originale fuori dalla VPS e dallo Storage Box.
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
