# Configurazione di una VPS dal centrale

Per la configurazione isolata dei servizi vedere [Continuità dei nodi](continuita-24.md). Le istruzioni per la vecchia unità utente sono riservate alla migrazione del laboratorio.

## 1. Identità e verifica

In Negozi → Tutti i nodi → Configura nuova VPS il proprietario indica IPv4, porta e utente. Usare HTTPS o la preview locale. Il servizio separato `cmd/vps-installer` ascolta solo su `VPS_INSTALLER_SOCKET` in una directory privata e accetta le reti IPv4 di `VPS_TARGETS` separate da virgola. Limitare le reti alle VPS amministrate, preferibilmente /32. Nessun comando libero dal browser.

Prima di inserire la password SSH o la chiave privata senza passphrase confrontare l’impronta Ed25519 con `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` nella console indipendente del provider. Il controllo successivo ripete la verifica prima dell’autenticazione. Servono Ubuntu 24.04 con systemd e cgroup v2, root o sudo senza richiesta interattiva e una macchina vuota dedicata. L’analisi rifiuta servizi in conflitto e installazioni preesistenti. Non registrare mai i corpi HTTP sul proxy.

## 2. Processo e ripresa

La verifica lascia la credenziale SSH nel modulo fino all’avvio. Il servizio mantiene la connessione per il lavoro in background e salva identità macchina, utente, avanzamento, esito ed eventuali dati pubblici del profilo SFTP in `state/jobs.json` nella sua directory privata. Il pannello aggiorna lo stato ogni 3,5 secondi. Una sola installazione alla volta evita conflitti sul gateway. Se il processo si interrompe, riaprire il pannello e scegliere Riprendi installazione sulla stessa identità. Reinserire le credenziali. Il servizio riparte dal primo passo non completato. In caso di errore il messaggio del servizio indica identificativo e fase fallita. Per gli errori APT consultare /opt/retepromo/install.log sulla VPS. Su rete privata il passo WireGuard è considerato completato senza creare un tunnel.

## 3. Sistema e registro

Il servizio supporta Ubuntu Server 24.04 dedicato con accesso APT, systemd utente, Bubblewrap e PostgreSQL 17. Usa la chiave PGDG del pacchetto Ubuntu. Crea l’utente di servizio retepromo, ruoli rpweb e rpprov e database rpnode su loopback. I segreti nascono sulla VPS e restano separati dal coordinatore. La ripresa riusa i valori protetti in /opt/retepromo/secrets. Impostare VPS_ORIGIN sul servizio centrale con origine HTTPS o http://localhost:8000 per il laboratorio. Il profilo iniziale usa budget automatico e mail di log. Le configurazioni SMTP e backup esterne richiedono credenziali dedicate.

### Storage Box e spazio temporaneo

Per il percorso guidato lasciare `VPS_VAULTS` assente e installare `age` anche sul centrale che esegue `rp-installer`. Dopo **Verifica VPS** selezionare **Configura lo Storage Box per questa VPS**. L’utente SSH di installazione e il subaccount SFTP hanno funzioni distinte. Inserire utente e password del subaccount. Se manca il destinatario comune, [scaricare e verificare localmente il kit](storage-box.md#configurazione-dal-centrale). Scegliere **Avvia installazione**.

La password del proprietario inserita alla lettura dell’impronta vale per il percorso guidato sulla singola VPS. Il centrale emette un permesso monouso per ciascun passaggio successivo, valido dieci minuti, vincolato a sessione, proprietario, IP, porta, utente, impronta e operazione. Mantenere il controllo indipendente dell’impronta. In caso di scadenza, riavvio del centrale o nuova operazione confermare di nuovo.

L’installer riceve la password Hetzner in memoria dal socket privato. Dopo aver registrato la chiave pubblica del nodo, esegue [l’autorizzazione SSH](storage-box.md#autorizzazione-ssh-dal-pannello) dalla macchina centrale. Il nodo verifica SFTP, deposito Restic, ricevuta cifrata e prima copia della configurazione prima di avviare i servizi. Controllare il primo ciclo della strategia globale dopo la registrazione.

In caso di errore o scegliendo **Impostazioni avanzate** il lavoro può fermarsi a **Storage Box**. Se necessario scegliere **Autorizza SSH su Hetzner** nel lavoro sospeso o autorizzare manualmente la chiave pubblica. Usare **Riprendi installazione** con l’identità SSH originale della VPS. Il giornale conserva soltanto i dati pubblici del profilo e la ripresa richiede una nuova conferma.

Se il collegamento è rinviato, l’installer predispone comunque il mount privato, il servizio web e il controllo giornaliero. Terminare da **Negozi → Backup → Storage Box** con la [procedura del centrale](storage-box.md#configurazione-dal-centrale). Controllare anche la strategia e il primo ciclo dopo la registrazione.

Per le installazioni che continuano a usare profili su file impostare invece sul servizio installer, ad esempio in `/etc/rp-installer.env`, le variabili seguenti.

```ini
VPS_VAULTS=/var/lib/rp-installer/vaults
VPS_VAULT_TMP_MIB=128
VPS_VAULT_ALLOW_SWAP=false
```

La directory deve essere privata e leggibile da `rpinstall`. Predisporre il profilo globale, la destinazione e la chiave di ogni nodo prima della fase Systemd seguendo la [guida Storage Box](storage-box.md#un-hostname-per-nodo). La fase crea il mount `/run/rpbackup`, configura Restic e prepara le chiavi host per pgBackRest. Verificare [supporto del kernel e quota del tmpfs](storage-box.md#temporanei-in-ram-nelle-nuove-installazioni) prima dell'installazione. L'attivazione dei backup fisici e dei WAL richiede la procedura PostgreSQL della stessa guida. Il servizio rifiuta la combinazione di un profilo fornito dal pannello con `VPS_VAULTS` attivo.

## 4. Distribuzione

`VPS_HOME` indica la directory del centrale con control, release.pub.pem, distribution-N.json e bin (shop-release, shop-module, shop-node e node-22.24.0). I due host devono avere la stessa architettura. Il servizio blocca release in aggiornamento, controlla il registro dei moduli e trasferisce via SSH la directory attiva con feed e firma. La VPS verifica la firma prima della migrazione del database vuoto e registra la versione tramite shop-release adopt. Non vengono copiati database, configurazioni, token o credenziali dei negozi. I soli moduli ammessi sono configuratore, catalogo centrale, Stripe e PayPal. I worker dei moduli abilitati, il server, la coda, lo scheduler e SSR sono servizi systemd dell’utente. Il nodo è pronto a livello applicativo solo dopo le sonde HTTP e la verifica del socket.

## 5. Rete e TLS

Su rete privata impostare VPS_PRIVATE_IP sull’installatore con l’IP del centrale. Per una destinazione pubblica servono WireGuard e un hub dedicato wg-rp su 10.50.0.1/24, VPS_WG_PUBLIC e VPS_WG_ENDPOINT (IPv4:porta), chiave e porta UDP dell’hub. Predisporre /usr/local/sbin/rp-wg-peer da scripts/rp-wg-peer con proprietario root, permessi 0755 e sudo non interattivo limitato a questo comando. Riservare il segmento al gestore. La VPS usa solo la rotta per l’hub. Il pannello non modifica il default gateway.

Il nodo genera la chiave TLS in locale. Il centrale usa edge/tls/{ca.pem,issuer.key,node.ext} per il certificato della rete privata. Le estensioni devono includere i SAN previsti e CA:FALSE. L’accesso applicativo su 18444 richiede PROXY, TLS e IP del coordinatore. La CA di laboratorio vale per i domini di preview. Prima di servire domini pubblici predisporre certificati pubblicamente attendibili, DNS e rinnovo. La configurazione Nginx del centrale deve includere anche i nuovi indirizzi nel controllo dei domini ammessi.

## 6. Registrazione e monitoraggio

Usare VPS_PROFILES=/var/lib/rp-installer/profiles nell’installatore e VPS_PROFILES=/run/rp-installer nel processo web. Il servizio pubblica qui i socket tramite VPS_BRIDGES. Configurare il gateway con almeno local e impostare VPS_TLS_NAME e SSL_CERT_FILE sull’installatore per la verifica TLS. Nella preview si usa retepromo.localhost. La chiave SSH operativa nuova è limitata all’IP del centrale e al comando shop-node. Il profilo viene pubblicato solo dopo le sonde TLS e SSH. Il centrale acquisisce i profili ogni quattro secondi, verifica release, inventario e registro, poi conferma al servizio e attiva le sonde periodiche. Non serve riavviare il web per aggiungere una VPS. Nome iniziale e alias derivano dall’impronta, canone iniziale zero modificabile nelle impostazioni.

Nel laboratorio il reload Nginx genera allowed.next eseguendo scripts/rp-gateway-allowed dalla directory edge, prima del controllo e del reload già presenti. Il file legge gli indirizzi statici e quelli installati senza aggiungere domini finché non esiste la relativa assegnazione.

## 7. Sospensione, errori e dismissione

Il pulsante di sospensione interrompe la sequenza dopo l’operazione corrente. Il registro mostra passaggi, orari UTC e fallimenti. In caso di errore correggere la causa sulla VPS, poi riprendere dallo stesso pannello. Un’interruzione conserva i dati già installati. La dismissione è disponibile per installazioni completate. Svuotare e scollegare il nodo con Rimuovi nodo prima di scegliere Disinstalla servizi VPS. Servono ID esatto, accesso SSH iniziale e conferma del proprietario. Il registro centrale deve confermare lo scollegamento e il database remoto deve essere privo di negozi e trasferimenti da completare. Vengono disabilitate e ritirate le unità dell’applicazione e revocati profilo, chiavi operative e peer del tunnel. Database, archivi, binari e pacchetti di sistema rimangono sulla VPS per un eventuale recupero. Nessuna eliminazione presso il provider.

## 8. Attivazione del centrale e collaudo

Predisporre account e directory secondo la [procedura isolata](continuita-24.md). Installare il binario Linux vps-installer in /usr/local/libexec/rp-installer, la unità scripts/rp-installer-system.service come /etc/systemd/system/rp-installer.service e il drop-in scripts/rp-installer-system.conf sul web. Per il catalogo predisporre anche /run/rp-catalog con tmpfiles. Esempio di /etc/rp-installer.env riservato a root per laboratorio privato

```ini
VPS_TARGETS=192.168.10.3/32
VPS_PRIVATE_IP=192.168.10.1
VPS_TLS_NAME=retepromo.localhost
VPS_ORIGIN=http://localhost:8000
SSL_CERT_FILE=/var/lib/rp-installer/app/edge/tls/preview-trust.pem
```

Dopo aver predisposto gateway, certificati e strumenti descritti sopra, eseguire sul centrale

```sh
systemctl --user daemon-reload
sudo systemctl daemon-reload
sudo systemctl enable --now rp-installer
systemctl --user restart rp-shop-web
systemctl is-active rp-installer
systemctl --user is-active rp-shop-web
```

Per una nuova destinazione fuori dalle reti già consentite, aggiornare VPS_TARGETS e riavviare rp-installer senza lavori in corso. Nel pannello usare normalmente la password SSH o la chiave privata. È disponibile anche un profilo opzionale per una singola macchina. Impostare VPS_BOOTSTRAP_KEY sul percorso privato della chiave temporanea, VPS_BOOTSTRAP_TARGET su utente@IPv4:porta e VPS_BOOTSTRAP_PIN sull’impronta Ed25519 completa con prefisso SHA256. Usare il valore riservato `@profile` nel campo password SSH. Un profilo assente o diverso viene rifiutato. A fine prova revocare la chiave sulla VPS, rimuovere chiave locale e tre variabili e riavviare il servizio. Il profilo operativo shop-node rimane indipendente.

### Esito OrbStack del 24 dicembre 2026

Preview firmata 0.4.0-dev.331, Ubuntu 24.04 arm64, rete privata. In Chrome sulla 8000 è stata verificata l’impronta tramite console indipendente. La chiave temporanea era limitata per origine, scadenza e comandi ammessi. La pausa indotta a 1/8 e il rifiuto del comando di trasferimento a 3/8 per una differenza nella quotatura del banco di prova hanno permesso di verificare la ripresa. Dopo aver allineato il comando ammesso, installazione conclusa a 8/8, tre nodi su tre raggiungibili. Sette servizi attivi, due moduli, risposta 200 con identità nodo via TLS e protocollo PROXY.

La dismissione a nodo collegato è stata rifiutata. Dopo la rimozione dal registro attivo, dismissione conclusa a 2/2, sette unità ritirate, chiavi revocate, database conservato con 152 tabelle e zero negozi. Dopo il riavvio del servizio lo storico è rimasto disponibile e i due nodi originari sono risultati raggiungibili. La VM ritirata non è più una destinazione vuota. Nessuna prova sulla rete pubblica, nessuna assegnazione di negozi reali. Password e chiave incollata sono coperte dai test Go con server SSH locale. La prova browser usa il profilo temporaneo.
