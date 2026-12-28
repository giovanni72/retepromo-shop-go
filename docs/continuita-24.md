# Continuità dei nodi dopo l'installazione

## 1. Ripresa della release

Se l'attivazione era già avvenuta prima della perdita della risposta SSH, il nodo consuma il flusso residuo e verifica il digest del solo feed attivo. Un'attivazione in sospeso o un feed diverso richiedono intervento. Test su OpenSSH isolato nella VM di collaudo con 0, 1, 8 e 150 MiB senza EOF. Test di regressione con 8 MiB e rifiuto di un digest presente solo nello storico.

## 2. Certificato del gateway

Per ogni installazione completata il servizio verifica ora il certificato servito dietro PROXY e mostra la sua scadenza separatamente da HTTPS pubblico. Entro 30 giorni dalla scadenza rinnova via una seconda chiave SSH limitata al comando bin/renew e all'IP del centrale. Il nodo genera la CSR, verifica la corrispondenza della chiave, sostituisce atomicamente il certificato ed esegue il reload con ripristino in caso di errore. Sotto 15 giorni la scadenza è evidenziata. La verifica automatica richiede un certificato ancora valido. In caso di scadenza usare, nella directory di lavoro e con l'ambiente del servizio, `vps-installer --renew ID`. Sui nodi precedenti installare renew.sh come bin/renew e autorizzare la sola chiave dedicata .renew.pub con from, restrict e comando fisso.

Collaudo del rinnovo forzato sul nodo pubblico con vetrina attiva, verifica del nuovo seriale TLS in rete e HTTP 200. La prova Linux usa flock reale. Il test locale del flusso simula solo il lock in assenza del comando su macOS.

## 3. Separazione dei privilegi

Usare scripts/rp-installer-system.service come servizio di sistema con account rpinstall senza login. Sostituire Group con il gruppo del web dedicato. Il web riceve scripts/rp-installer-system.conf come drop-in. Il processo di installazione conserva stato, chiavi, feed e distribuzione approvata in /var/lib/rp-installer (0700). Il file /etc/rp-installer.env è riservato a root. La directory app contiene la release attiva verificata con gli strumenti, la CA e i pacchetti. Aggiornare questa copia ad ogni promozione di release. Non copiare database del centrale o file di ambiente dei negozi.

Solo /run/rp-installer è condivisa. Per ogni nodo dinamico il processo apre un socket che inoltra il protocollo di shop-node usando il profilo fissato. Le chiavi SSH rimangono nel servizio. Le identità statiche preesistenti seguono il loro profilo originale. Verificare risposta status e accesso al gateway prima di ritirare la vecchia unità e i segreti duplicati. In produzione usare un utente web senza privilegi sudo e senza accesso alle unità di sistema. Un account di sviluppo OrbStack rimane un amministratore della propria VM.

Verificato sul centrale lo spegnimento del vecchio servizio e corretto il socket di controllo condiviso a 0660. Durante la migrazione mantenere la chiave operativa precedente fino al passaggio del web al bridge.

## 4. Custodia e copie protette

Sul laboratorio creare una VM isolata vps-keys con age e generare /root/rp-recovery.agekey con age-keygen. Installare age anche sul nodo. Eseguire bash scripts/public-lab/escrow.sh dopo la configurazione e dopo ogni rotazione. La procedura confronta l'archivio decifrato con l'originale senza scrivere il contenuto in chiaro sul Mac, spegne la VM delle chiavi e attiva rp-seal.timer giornaliero sul server di backup. Il servizio rifiuta repository con lock o file speciali. Copie versionate esterne alla chroot, inaccessibili al mittente SFTP anche se cancella il repository vivo. Test su OrbStack con copia da 125 MiB e controllo dei permessi di vault4. Rimosso forget dal nodo. Pianificare spazio e conservazione lato server. Nessuna protezione da root del deposito o dall'amministratore OrbStack, per quel rischio occorre storage WORM indipendente. La copia contiene anche lo storico precedente.

## 5. Nodo perso, annullamento e rientro

Il proprietario conferma password e ID. Annullamento solo in pausa prima della registrazione. Nodo perso per profili dinamici senza trasferimenti pendenti. Il gateway ritira in un solo reload tutte le rotte della VPS, conservando inventario e prenotazioni nel registro. Ripetere la segnalazione in caso di revoca incompleta. Recuperare separatamente i negozi, le assegnazioni non vengono riutilizzate. In pausa prima del gateway è possibile correggere l'IP nella stessa classe di rete con la medesima impronta ed endpoint autorizzato. Il servizio revoca il lato centrale anche senza SSH verso la macchina. Nessuna garanzia di spegnimento o cancellazione remota. Una VM persa va ricreata con una nuova identità SSH. Per i nodi già installati conservare la chiave pubblica WireGuard verificata in profiles/ID.peer prima di segnalare la perdita. Ricollega nodo riattiva invece un profilo disconnesso ancora integro con controllo di versione e inventario vuoto. Test Linux di revoca, stato errato, impronta e doppia richiesta. Nessuna dismissione della VPS con dati di collaudo.

## 6. Firewall del centrale WireGuard

Installare rp-wg-firewall e rp-wg-peer come root in /usr/local/sbin. Nel laboratorio guard.sh imposta il controllo prima dell'avvio di wg-rp e autorizza rpinstall a eseguire il solo helper validato. L'aggiunta del peer richiede creazione e rilettura della tabella rp_guard, con blocco dei nuovi ingressi dal tunnel e dell'inoltro in entrambe le direzioni. Se nft fallisce la procedura si ferma prima di wg set. La rimozione rimane disponibile. Non sostituisce le regole sulle interfacce pubbliche. Test OrbStack con handshake, TCP verso 18444 dal centrale e connessione inversa alla 22 respinta. Riavviare rp-installer per rileggere endpoint e chiave pubblica.

## 7. Aggiornamenti dal centrale

Impostare VPS_RELEASE_FEED con l'URL HTTPS della distribuzione firmata prima di installare un nodo. In fase Systemd il servizio configura supervisore, socket, chiave pubblica, canale della release adottata, web, SSR, processi di scrittura e moduli gestiti. Nessuna approvazione automatica. Da Infrastruttura controllare la proposta e confermare la singola versione. Senza feed l'installazione mantiene disabilitati gli aggiornamenti. Per il laboratorio supervisor.sh offre solo su loopback il feed locale con certificato dedicato valido 90 giorni. Per cambiare versione copiare prima il pacchetto in dist/www e poi sostituire atomicamente distribution.json. Verificati su OrbStack supervisore, socket e richiesta update tramite bridge con feed già aggiornato. In dismissione fermare anche il supervisore.

## 8. Deposito e allarmi

Con `VPS_VAULTS` configurato, prima dei servizi predisporre per ciascun nodo un account confinato, una chiave privata SFTP `ID.key` e il file `ID.target`. Con `storage-box.conf` indicare in `ID.target` il dominio e l'utente del subaccount sulla stessa riga, oppure solo l'utente per ereditare l'host globale. In assenza del profilo globale usare i cinque campi storici descritti nella [guida Storage Box](storage-box.md#un-hostname-per-nodo).

L'installer fissa la chiave host, genera la password Restic, verifica il repository, attiva prima copia completa e controllo giornaliero e invia il file cifrato recovery-DIGEST.age via SFTP, lo rilegge e ne confronta i byte. Il pannello mostra la data della ricevuta ID.age conservata nei profili. La verifica del trasporto non prova la decifratura. Conservarne una copia protetta fuori dalla chroot e aggiornarla dopo ogni rotazione. Senza profilo globale il registro mancante rimane rosso nel pannello. Il monitor del centrale segnala su VPS_ALERT_URL (HTTPS) i cambi di stato offline, backup oltre due ore o assente, TLS e rientro. Riprova gli errori senza inviare password o domini. Prova con ricevitore TLS locale su OrbStack, nessun invio a terzi. Controllo Restic reale completato, timer attivo. Il laboratorio usa l'account vault4 già confinato.

Per le nuove installazioni il profilo [temporanei in RAM](storage-box.md#temporanei-in-ram-nelle-nuove-installazioni) limita il tmpfs a 128 MiB per nodo e usa pacchetti Restic da 4 MiB. Verificare anche la memoria dei processi e lo spazio WAL. Prima di attivare pgBackRest controllare il file `known_hosts` preparato dall'installer e completare il profilo PostgreSQL. Il recupero del database a un istante preciso richiede un backup fisico e una sequenza WAL completa.

## 9. Catalogo dal centrale

Attivare SHOPS_CATALOG_FEED e riservare /run/rp-catalog al web con gruppo condiviso col servizio. Indicare il medesimo percorso assoluto in SHOPS_CATALOG_FEED_SOCKET sul web e VPS_CATALOG_SOCKET su rpinstall. Sul nodo l'installazione configura un socket systemd privato e SHOPS_CATALOG_UPSTREAM. L'identità .catalog ha comando forzato senza shell, origine del centrale e ascolto remoto limitato a 127.0.0.1:18448. nftables consente connessioni soltanto a retepromo. Il centrale riapre il tunnel se cade. Il feed non espone operazioni di amministrazione. Sul laboratorio usare catalog.sh per adeguare il nodo esistente. Provati su OrbStack ascolto sul solo loopback e filtro per utente dopo il rifiuto dell'inoltro Unix diretto da parte di OpenSSH.

## 10. Recupero da una copia automatica

Laboratorio con una sola attività sintetica. Su vps-node-4-public installare automatic-timer.sh dopo la custodia. Il timer esegue un primo ciclo dopo 5 secondi, poi alle 02:45 locali. Ferma brevemente i processi di scrittura del negozio, esporta PostgreSQL 17, cifra ruoli e configurazioni con la chiave pubblica age e include media, moduli e release nel tag automatic-node. Mantiene i precedenti backup applicativi. Evitare la sovrapposizione con aggiornamenti e trasferimenti. Questo timer specifico per il laboratorio comporta una breve indisponibilità giornaliera.

Creare vps-node-6-auto isolata, eseguire system.sh come root con node=recovery, quindi bash scripts/public-lab/automatic-restore.sh. Il ripristino seleziona solo automatic-node dalla copia protetta, verifica i file, usa la VM separata per la decifratura, confronta la chiave di distribuzione con quella fidata e avvia web e SSR su loopback senza code, scheduler o instradamento. Usare solo copie fidate, il ripristino importa ruoli SQL ed eseguibili. Non costituisce promozione automatica o failover.

Esito OrbStack 24 dicembre. Snapshot 187dfdf8, 975 file verificati, 384 MiB ripristinati. Stesso prodotto RP-LAB-01, prezzo e ordine di 1250 centesimi, cliente di prova, riferimento ORD-2026-1 e SHA-256 immagine 431ced6916a2a21a156e38701afe55bbd7f88969fbbfc56d7fe099d47f265460. Vetrina HTTP riuscita. Nessun uso del tag manuale lab-recovery.

## Audit dopo l'attivazione

La prima richiesta dal browser per la preview 333 si è fermata sullo stop di due unità non installate. L'installer ora crea anche le unità dei moduli disabilitati senza avviarle. Dopo aver verificato lo stato di attivazione, riconciliato il supervisore e ripetuto l'approvazione nel browser, la VPS ha registrato succeeded. Sei servizi attivi, Stripe e PayPal inattivi. Il canale dedicato ha restituito due articoli e un marchio del catalogo. Test automatici aggiunti per conservazione delle assegnazioni, ripristino della mappa e cambio IP con impronta fissata.

## Collaudo finale del 24 dicembre 2026

Preview 0.4.0-dev.334 dal commit 7250cf8. Chrome sulla porta 8000 ha presentato per la VPS pubblica simulata lo stesso digest del feed firmato c644d137ad978398daf1002dd1480eb16b567dc4702580c06459770fe81f6fb5. Dopo l'approvazione il supervisore ha concluso con succeeded. Processi su centrale, nodo statico e nodo dinamico verificati con SHA-256. Tre nodi su tre alla stessa versione, zero errori e avvisi, verifica rete senza anomalie. Nella scheda VPS sono presenti le due scadenze TLS, WireGuard raggiungibile, registro verificato e copia chiavi verificata. La sezione Backup conferma registro, database e completo. Vetrina di laboratorio HTTP 200 e dati sintetici invariati.

Non segnalare come persa la VPS di collaudo attiva. In Chrome la compilazione automatica può proporre la mail nel campo di conferma. Solo l'ID esatto viene accettato. Verifiche di isolamento su mappa temporanea e PostgreSQL di prova con agente offline. Non è stato eseguito un failover dei domini della VPS attiva. Il test catalogo riguarda la lettura del feed privato, senza trasferire un negozio cliente. L'installazione di tutte le integrazioni su una singola VPS appena creata non è stata ripetuta dall'inizio. Il recupero su macchina vuota ha usato il backup automatico della versione 332, precedente agli aggiornamenti dal pannello. Feed di aggiornamento di laboratorio locale al nodo, destinazione di notifica simulata. Per altri nodi predisporre preventivamente la distribuzione HTTPS, gli account del deposito e la destinazione degli avvisi.

Suite eseguite con esito positivo su questa revisione applicativa

- go test ./... e go vet ./...
- go test -race ./cmd/vps-installer
- npm run types:check e npm run check
- bash scripts/test-transfer.sh con PostgreSQL 17 temporaneo e TestLostReservation
- test Linux arm64 dell'installer e della rimozione delle rotte su OrbStack
