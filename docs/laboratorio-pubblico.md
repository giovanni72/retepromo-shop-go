# Laboratorio VPS pubblica su OrbStack

## 1. Macchine isolate

Dalla radice del progetto caricare `source scripts/public-lab/orb.sh` in Bash. Per ciascuno dei nomi `$router`, `$backup` e `$node` eseguire `create_lab_vm "$nome"` una sola volta e `check_lab_vm "$nome"` per verificare Ubuntu Noble, systemd, assenza della condivisione Mac e disponibilità del driver WireGuard. La funzione di creazione accetta solo nomi di laboratorio e non sostituisce VM esistenti. Riservare `$standby` al ripristino.

Collaudo del 24 dicembre 2026 superato su vps-internet, vps-backup e vps-node-4-public. Il nodo dismesso nel collaudo precedente rimane separato. Tutte le VM dipendono dallo stesso computer fisico.

## 2. Rete di prova

Installare nftables e dnsmasq-base sul router, nftables e openssh-server sul nodo, dnsutils sul centrale. Lanciare `bash scripts/public-lab/network.sh` dopo la creazione e dopo ogni riavvio del router o del centrale. Il DNS è consultato esplicitamente, senza cambiare il resolver del Mac. La sola rotta 192.0.2.10/32 sul centrale punta al router. Per rimuoverla usare `sudo ip route del 192.0.2.10/32 via IP_ROUTER` su quel centrale. L'indirizzo di documentazione non viene pubblicato su Internet.

Il router traduce le richieste del centrale su 22, 80 e 443 e blocca altri inoltri. Sul nodo il filtro di ingresso persistente accetta il router su tali porte, l'hub tramite rp-node su 22 e 18444 e le risposte a connessioni avviate dal nodo. Il test eseguito due volte ha verificato DNS, banner SSH via NAT e blocco della connessione SSH diretta. Il controllo finale delle regole ha rilevato una sola traduzione di destinazione.

## 3. WireGuard

Riservare 10.50.0.0/24 e UDP 51820 al laboratorio. Installare wireguard-tools e nftables sul centrale. Eseguire `bash scripts/public-lab/hub.sh` anche dopo ogni riavvio del centrale, con le VM di laboratorio accese. Il filtro consente l'ingresso UDP al solo nodo pubblico e blocca connessioni originate dal tunnel verso il centrale. Non usare l'hub su una macchina con una configurazione wg-rp preesistente.

Per il primo nodo su hub vuoto, con servizio installatore inattivo fra i lavori, eseguire `bash scripts/public-lab/bootstrap.sh`. Verificare l'impronta da OrbStack. Usare 192.0.2.10, porta 22, giovanni e @profile. Il profilo è temporaneo e sostituisce le destinazioni durante la prova. Consente solo gli script esatti della release corrente da un solo indirizzo per due ore. Dopo 8/8 eseguire `bash scripts/public-lab/end-bootstrap.sh`. La chiave applicativa opera solo tramite tunnel.

Sul laboratorio il servizio ha completato il lavoro dopo una ripresa al gateway. Il peer attende ora un handshake prima di confermare l'aggiunta. Dopo il riavvio del nodo verificare la disponibilità asincrona con `bash scripts/public-lab/test-tunnel.sh`. Test riuscito con risposta TLS via 10.50.0.2, timeout durante l'interruzione e risposta valida dopo il ripristino. Le credenziali iniziali sono state revocate.

## 4. HTTPS e ACME

Compilare per Linux arm64 il comando github.com/letsencrypt/pebble/v2/cmd/pebble@v2.10.3 in una directory Go temporanea. Installarlo in /usr/local/bin/pebble sul router e installare certbot sul nodo. Eseguire in ordine con Bash ca.sh, cert.sh e test-cert.sh dalla directory radice usando i percorsi scripts/public-lab/. La CA di test ha stato in memoria. Dopo il riavvio di Pebble occorre ridistribuire la radice e registrare nuovamente il client con una configurazione dedicata. Non importare la CA nel portachiavi di sistema.

Il validatore DNS interno a Pebble raggiunge direttamente il nodo per HTTP-01. Il centrale usa il NAT e verifica la radice dedicata con curl. Il virtual host negozio.retepromo.test espone solo /health/ready. Il gateway interno continua a usare la sua CA separata. Il timer rp-renew controlla due volte al giorno il rinnovo e ricarica Nginx alla sostituzione. Per gli errori consultare journalctl -u rp-renew e /var/log/rp-certbot.

Verificati emissione, cambio di seriale servito via HTTPS, revoca del precedente, rifiuto del nome errato e scadenza simulata con openssl -attime. Forzando un rinnovo verso una directory ACME irraggiungibile Certbot ha segnalato un errore e il certificato in uso è rimasto valido con HTTP 200. La prova non utilizza una CA pubblica.

## 5. Backup SFTP

Installare Restic sul nodo e openssh-server su vps-backup. Su queste VM dedicate appena create lanciare `bash scripts/public-lab/vault.sh` una volta. Lo script prepara il profilo SSH dell'utente di servizio, un account vincolato a SFTP in chroot e un deposito cifrato per il solo nodo 4. La chiave host viene letta da OrbStack. Conservare separatamente il file vault/password e le chiavi necessarie al recupero. Il servizio web carica le impostazioni del deposito, verifica ogni minuto la disponibilità e programma le copie del registro ogni ora, del database ogni sei ore e il completo nella finestra delle 02 UTC. Il primo completo è abilitato anche fuori orario per il solo laboratorio.

Il timer rp-check esegue il controllo giornaliero e la selezione delle copie da conservare per macchina e tag (ultime 3, 7 giornaliere, 4 settimanali, 3 mensili). Non avvia prune. Il test `bash scripts/public-lab/test-vault.sh` sospende brevemente SFTP. Usarlo solo sul deposito di prova. Verificati deduplicazione incrementale, ripristino confrontato byte per byte, lettura completa degli archivi, blocco con SFTP spento e controllo riuscito dopo la riaccensione. Su depositi temporanei separati sono stati rilevati un pacchetto corrotto e il volume pieno. L'applicazione ha salvato e verificato anche il registro PostgreSQL.

## 6. Monitoraggio dal centrale

Per ciascun nodo pubblico completato, il servizio installatore verifica il gateway TLS sull'indirizzo del tunnel e legge tramite shop-node lo stato delle copie. La voce WireGuard indica la raggiungibilità del servizio attraverso il tunnel. La scadenza esterna è indipendente. Per indirizzo 192.0.2.10 impostare VPS_PUBLIC_TLS_192_0_2_10=negozio.retepromo.test in installer.env e VPS_PUBLIC_CA al percorso assoluto di installer/pebble-root.pem. Omettere il file CA per usare la fiducia di sistema. Riavviare rp-vps-installer a lavori conclusi.

In Negozi → Tutti i nodi → Configura nuova VPS si vedono l'ora di controllo, la raggiungibilità, la scadenza del certificato e l'ultima verifica del registro. Dopo due minuti senza aggiornamenti i dati sono indicati come obsoleti. Per i singoli negozi usare Backup. Verificato con `bash scripts/public-lab/test-monitor.sh` che a tunnel interrotto rimane disponibile la scadenza esterna mentre il servizio privato risulta irraggiungibile. Ripristinando il tunnel torna visibile la data della copia del registro.

## 7. Ripristino su una VM vuota

Solo laboratorio dedicato. Le operazioni fermano i servizi e cambiano il peer. Durante la prova impedire modifiche al negozio. Non riattivare mai due copie contemporaneamente. Questa procedura ripristina la vetrina e il database. Non sostituisce un passaggio permanente di produzione con rotazione chiavi, riattivazione delle code e sincronizzazione delle eventuali scritture.

1. Creare sul nodo pubblico dal centrale il solo negozio ripristino-lab.localhost, senza invito. Eseguire con Bash scripts/public-lab/seed.sh una volta. Contiene dati sintetici con prodotto in bozza, cliente, ordine e PNG. Salvare l'output di verify-data.sh vps-node-4-public.
2. snapshot.sh conserva una copia della password del deposito sotto installer sul centrale e sospende gli scrittori mentre crea i dump PostgreSQL e salva configurazioni, media, release e unità con Restic. Il backup include dati riservati. Custodire separatamente la password. Verifica tutti i pacchetti prima di riattivare i servizi.
3. recovery-vm.sh arresta la macchina originale e crea vps-node-5-recovery da Ubuntu vuota. restore.sh trasferisce dal server di backup il deposito cifrato attraverso la console OrbStack, verifica lo snapshot e ripristina ruoli, database e file. Ricrea il lock di attivazione, verifica la firma e avvia i servizi per la vetrina. Su una VM priva di ruoli o database preesistenti eseguire il ripristino una sola volta.
4. failover.sh scambia il peer a sorgente spenta mantenendo 10.50.0.2 per il gateway e firma un certificato interno temporaneo. Il canale SSH di amministrazione, ACME e i processi in background non vengono trasferiti. Verificare http://ripristino-lab.localhost:8000/ e confrontare verify-data.sh vps-node-5-recovery con il risultato originale.
5. failback.sh disabilita il tunnel di recupero, ferma la VM di riserva, riattiva la sorgente e ripristina il peer iniziale. Verificare di nuovo il sito e il profilo HTTPS. La VM di riserva conserva dati riservati e rimane spenta.

Collaudo del 24 dicembre. Snapshot 89dacc36 con 510 file e circa 290 MiB. HTTP 502 a sorgente spenta e poi 200 sulla VM nuova. Tempo osservato dal comando di arresto completato alla risposta via gateway 99 secondi, incluso il primo tentativo senza lock. Chrome ha mostrato Laboratorio Ripristino. Il confronto dopo il ritorno alla sorgente è identico per modello, prezzo, cliente, riferimento ordine, totale e SHA-256 del PNG. Confermato 200 anche via HTTPS simulato. Il tempo osservato dipende dall'ambiente e dalle dimensioni dei dati.

## 8. Aggiornamento e collaudo finale

Per il nodo isolato eseguire `bash scripts/public-lab/release.sh DIRECTORY SEQUENZA DIGEST_FEED` con preview.tar.gz e distribution-N.json già firmati. Lo script controlla feed e release, rifiuta sequenze già attive e usa la procedura di attivazione con backup. L'installatore e il ripristino predispongono control/backups con permessi 0700. Il servizio installatore rimane un eseguibile separato sul centrale. Dopo la revoca del profilo iniziale la destinazione 192.0.2.10/32 resta ammessa. Per una futura dismissione occorre predisporre di nuovo un accesso SSH temporaneo autorizzato.

Collaudo del 24 dicembre 2026. La preview 0.4.0-dev.332 è attiva su centrale, nodo 2 e nodo pubblico. Confrontato lo SHA-256 dei binari. Un secondo tentativo con la medesima sequenza è stato rifiutato prima del fermo. Test Go, vet, race dell'installatore, trasferimenti con PostgreSQL, TypeScript, traduzioni e lint superati. Rilettura Restic senza errori.

In Chrome sulla 8000 controllati i tre nodi operativi, la nuova scheda con aggiornamento periodico, il registro verificato e le copie database e completa del negozio. Verifica integrità senza anomalie. La vetrina è tornata sul nodo pubblico, il negozio demo è rimasto sul centrale. La riserva è spenta. I servizi DNS e CA del router sono di laboratorio. Il rinnovo e il backup esterno sono attivati dagli script dedicati e non sono una configurazione universale del pannello per nuovi provider.
