# Deposito globale RetePromo

## 1. Profilo e laboratorio

L'installer legge da VPS_VAULTS/storage-box.conf una riga con host, porta (23 su Hetzner), ssh-ed25519, chiave pubblica host base64 verificata fuori banda e destinatario age. Per ciascun ID predisporre ID.target con il solo nome subaccount e ID.key privata, in directory privata esterna al repository. Ogni subaccount deve avere directory esclusiva scrivibile, con repository relativo data e ricevute recovery-*.age. Conservare la chiave privata age separatamente. Nessuna credenziale amministrativa del box sulle VPS. Senza file globale resta valido il precedente formato a cinque campi e /repo/data su porta 22.

Collaudo con bash scripts/test-storage-box.sh su Docker OrbStack. Il server temporaneo espone solo loopback, due chroot e autenticazione a chiave. Il test inizializza due repository, verifica le configurazioni e rifiuta chiave SSH e password Restic incrociate. È possibile passare un comando di test come argomento. Container e credenziali vengono rimossi al termine. Non simula quote o snapshot ZFS del provider.

## 2. Streaming e verifica

Il monitor usa Restic senza cache e con una connessione SFTP per processo. Verificato con Restic 0.19.1. Richiedere CLI con snapshot_id completo, dump e tag JSON. database.dump è pg_dump custom. files.tar contiene alberi ordinati senza link e complete.rp contiene un tar (shop.json, media e solo immagini condivise autorizzate) seguito direttamente dal dump custom. Leggere con archive/tar fino a EOF, poi passare lo stesso reader a pg_restore. I blocchi vengono deduplicati da Restic, il produttore rilegge comunque i file. Il completo sospende il negozio durante la produzione, lo riapre prima della rilettura.

Nessun archivio temporaneo integrale. Restano buffer del processo, file privato effimero per PostgreSQL e temporanei interni della CLI. Per i nuovi flussi considerare soltanto snapshot verified. Un esito positivo richiede produttore e Restic riusciti, rilettura remota con SHA-256 corrispondente e pg_restore su destinazione nulla per i dump. Un errore può lasciare pending, mai utilizzabile come punto valido. Il controllo non equivale a una prova di avvio.

Test con bash scripts/test-storage-box.sh bash scripts/test-box-postgres.sh go test -count=1 ./internal/storagebox e bash scripts/test-transfer.sh. Il primo copre anche dump troncato e sorgente interrotta. Il secondo ripristina il registro in un database di prova.
