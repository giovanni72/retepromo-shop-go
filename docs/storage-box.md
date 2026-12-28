# Deposito globale RetePromo

## 1. Profilo e laboratorio

L'installer legge da VPS_VAULTS/storage-box.conf una riga con host, porta (23 su Hetzner), ssh-ed25519, chiave pubblica host base64 verificata fuori banda e destinatario age. Per ciascun ID predisporre ID.target con il solo nome subaccount e ID.key privata, in directory privata esterna al repository. Ogni subaccount deve avere directory esclusiva scrivibile, con repository relativo data e ricevute recovery-*.age. Conservare la chiave privata age separatamente. Nessuna credenziale amministrativa del box sulle VPS. Senza file globale resta valido il precedente formato a cinque campi e /repo/data su porta 22.

Collaudo con bash scripts/test-storage-box.sh su Docker OrbStack. Il server temporaneo espone solo loopback, due chroot e autenticazione a chiave. Il test inizializza due repository, verifica le configurazioni e rifiuta chiave SSH e password Restic incrociate. È possibile passare un comando di test come argomento. Container e credenziali vengono rimossi al termine. Non simula quote o snapshot ZFS del provider.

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
