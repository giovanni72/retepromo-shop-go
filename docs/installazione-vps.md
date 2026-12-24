# Configurazione di una VPS dal centrale

Per la configurazione isolata dei servizi vedere [Continuità dei nodi](continuita-24.md). Le istruzioni per la vecchia unità utente sono riservate alla migrazione del laboratorio.

## 1. Identità e verifica

In Negozi → Tutti i nodi → Configura nuova VPS il proprietario indica IPv4, porta e utente. Usare HTTPS o la preview locale. Il servizio separato `cmd/vps-installer` ascolta solo su `VPS_INSTALLER_SOCKET` in una directory privata e accetta le reti IPv4 di `VPS_TARGETS` separate da virgola. Limitare le reti alle VPS amministrate, preferibilmente /32. Nessun comando libero dal browser.

Prima di inserire la password SSH o la chiave privata senza passphrase confrontare l’impronta Ed25519 con `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` nella console indipendente del provider. Il controllo successivo ripete la verifica prima dell’autenticazione. Servono Ubuntu 24.04 con systemd e cgroup v2, root o sudo senza richiesta interattiva e una macchina vuota dedicata. L’analisi rifiuta servizi in conflitto e installazioni preesistenti. Non registrare mai i corpi HTTP sul proxy.

## 2. Processo e ripresa

La verifica lascia la credenziale SSH nel modulo fino all’avvio. Il servizio mantiene la connessione per il lavoro in background e salva solo identità macchina, utente, avanzamento ed esito in `state/jobs.json` nella sua directory privata. Il pannello aggiorna lo stato ogni 3,5 secondi. Una sola installazione alla volta evita conflitti sul gateway. Se il processo si interrompe, riaprire il pannello e scegliere Riprendi installazione sulla stessa identità. Reinserire le credenziali. Il servizio riparte dal primo passo non completato. In caso di errore il messaggio del servizio indica identificativo e fase fallita. Per gli errori APT consultare /opt/retepromo/install.log sulla VPS. Su rete privata il passo WireGuard è considerato completato senza creare un tunnel.

## 3. Sistema e registro

Il servizio supporta Ubuntu Server 24.04 dedicato con accesso APT, systemd utente, Bubblewrap e PostgreSQL 17. Usa la chiave PGDG del pacchetto Ubuntu. Crea l’utente di servizio retepromo, ruoli rpweb e rpprov e database rpnode su loopback. I segreti nascono sulla VPS e restano separati dal coordinatore. La ripresa riusa i valori protetti in /opt/retepromo/secrets. Impostare VPS_ORIGIN sul servizio centrale con origine HTTPS o http://localhost:8000 per il laboratorio. Il profilo iniziale usa budget automatico e mail di log. Le configurazioni SMTP e backup esterne richiedono credenziali dedicate.

## 4. Distribuzione

`VPS_HOME` indica la directory del centrale con control, release.pub.pem, distribution-N.json e bin (shop-release, shop-module, shop-node e node-22.24.0). I due host devono avere la stessa architettura. Il servizio blocca release in aggiornamento, controlla il registro dei moduli e trasferisce via SSH la directory attiva con feed e firma. La VPS verifica la firma prima della migrazione del database vuoto e registra la versione tramite shop-release adopt. Non vengono copiati database, configurazioni, token o credenziali dei negozi. I soli moduli ammessi sono configuratore, catalogo centrale, Stripe e PayPal. I worker dei moduli abilitati, il server, la coda, lo scheduler e SSR sono servizi systemd dell’utente. Il nodo è pronto a livello applicativo solo dopo le sonde HTTP e la verifica del socket.

## 5. Rete e TLS

Su rete privata impostare VPS_PRIVATE_IP sull’installatore con l’IP del centrale. Per una destinazione pubblica servono WireGuard e un hub dedicato wg-rp su 10.50.0.1/24, VPS_WG_PUBLIC e VPS_WG_ENDPOINT (IPv4:porta), chiave e porta UDP dell’hub. Predisporre /usr/local/sbin/rp-wg-peer da scripts/rp-wg-peer con proprietario root, permessi 0755 e sudo non interattivo limitato a questo comando. Riservare il segmento al gestore. La VPS usa solo la rotta per l’hub. Il pannello non modifica il default gateway.

Il nodo genera la chiave TLS in locale. Il centrale usa edge/tls/{ca.pem,issuer.key,node.ext} per il certificato della rete privata. Le estensioni devono includere i SAN previsti e CA:FALSE. L’accesso applicativo su 18444 richiede PROXY, TLS e IP del coordinatore. La CA di laboratorio vale per i domini di preview. Prima di servire domini pubblici predisporre certificati pubblicamente attendibili, DNS e rinnovo. La configurazione Nginx del centrale deve includere anche i nuovi indirizzi nel controllo dei domini ammessi.

## 6. Registrazione e monitoraggio

Impostare VPS_PROFILES sul web e sull’installatore alla stessa directory privata assoluta, ad esempio `$VPS_HOME/installer/profiles`. Configurare il gateway con almeno local e impostare VPS_TLS_NAME e SSL_CERT_FILE sull’installatore per la verifica TLS. Nella preview si usa retepromo.localhost. La chiave SSH operativa nuova è limitata all’IP del centrale e al comando shop-node. Il profilo viene pubblicato solo dopo le sonde TLS e SSH. Il centrale acquisisce i profili ogni quattro secondi, verifica release, inventario e registro, poi conferma al servizio e attiva le sonde periodiche. Non serve riavviare il web per aggiungere una VPS. Nome iniziale e alias derivano dall’impronta, canone iniziale zero modificabile nelle impostazioni.

Nel laboratorio il reload Nginx genera allowed.next eseguendo scripts/rp-gateway-allowed dalla directory edge, prima del controllo e del reload già presenti. Il file legge gli indirizzi statici e quelli installati senza aggiungere domini finché non esiste la relativa assegnazione.

## 7. Sospensione, errori e dismissione

Il pulsante di sospensione interrompe la sequenza dopo l’operazione corrente. Il registro mostra passaggi, orari UTC e fallimenti. In caso di errore correggere la causa sulla VPS, poi riprendere dallo stesso pannello. Un’interruzione conserva i dati già installati. La dismissione è disponibile per installazioni completate. Svuotare e scollegare il nodo con Rimuovi nodo prima di scegliere Disinstalla servizi VPS. Servono ID esatto, accesso SSH iniziale e conferma del proprietario. Il registro centrale deve confermare lo scollegamento e il database remoto deve essere privo di negozi e trasferimenti da completare. Vengono disabilitate e ritirate le unità dell’applicazione e revocati profilo, chiavi operative e peer del tunnel. Database, archivi, binari e pacchetti di sistema rimangono sulla VPS per un eventuale recupero. Nessuna eliminazione presso il provider.

## 8. Attivazione del centrale e collaudo

Nella vecchia preview il servizio usava lo stesso utente del web. Per nuove installazioni utilizzare la unità di sistema isolata. Compilare i comandi Go per il sistema e l’architettura Linux della macchina. Installare vps-installer e shop-node in ~/.local/share/rp-shop/bin con permessi 0700. Il servizio di installazione è distribuito separatamente dalla release web. Copiare scripts/rp-vps-installer.service in ~/.config/systemd/user e scripts/rp-installer-web.conf in ~/.config/systemd/user/rp-shop-web.service.d/installer.conf. Creare la directory installer sotto VPS_HOME con permessi 0700 e il suo installer.env con permessi 0600. Esempio per rete privata, da adattare con i propri indirizzi e percorsi assoluti.

```ini
VPS_TARGETS=192.168.10.3/32
VPS_PRIVATE_IP=192.168.10.1
VPS_TLS_NAME=retepromo.localhost
VPS_ORIGIN=http://localhost:8000
SSL_CERT_FILE=/home/operatore/.local/share/rp-shop/edge/tls/preview-trust.pem
```

Dopo aver predisposto gateway, certificati e strumenti descritti sopra, eseguire sul centrale

```sh
systemctl --user daemon-reload
systemctl --user enable --now rp-vps-installer
systemctl --user restart rp-shop-web
systemctl --user is-active rp-vps-installer rp-shop-web
```

Per una nuova destinazione fuori dalle reti già consentite, aggiornare VPS_TARGETS e riavviare rp-vps-installer senza lavori in corso. Nel pannello usare normalmente la password SSH o la chiave privata. È disponibile anche un profilo opzionale per una singola macchina. Impostare VPS_BOOTSTRAP_KEY sul percorso privato della chiave temporanea, VPS_BOOTSTRAP_TARGET su utente@IPv4:porta e VPS_BOOTSTRAP_PIN sull’impronta Ed25519 completa con prefisso SHA256. Usare il valore riservato `@profile` nel campo password SSH. Un profilo assente o diverso viene rifiutato. A fine prova revocare la chiave sulla VPS, rimuovere chiave locale e tre variabili e riavviare il servizio. Il profilo operativo shop-node rimane indipendente.

### Esito OrbStack del 24 dicembre 2026

Preview firmata 0.4.0-dev.331, Ubuntu 24.04 arm64, rete privata. In Chrome sulla 8000 è stata verificata l’impronta tramite console indipendente. La chiave temporanea era limitata per origine, scadenza e comandi ammessi. La pausa indotta a 1/8 e il rifiuto del comando di trasferimento a 3/8 per una differenza nella quotatura del banco di prova hanno permesso di verificare la ripresa. Dopo aver allineato il comando ammesso, installazione conclusa a 8/8, tre nodi su tre raggiungibili. Sette servizi attivi, due moduli, risposta 200 con identità nodo via TLS e protocollo PROXY.

La dismissione a nodo collegato è stata rifiutata. Dopo la rimozione dal registro attivo, dismissione conclusa a 2/2, sette unità ritirate, chiavi revocate, database conservato con 152 tabelle e zero negozi. Dopo il riavvio del servizio lo storico è rimasto disponibile e i due nodi originari sono risultati raggiungibili. La VM ritirata non è più una destinazione vuota. Nessuna prova sulla rete pubblica, nessuna assegnazione di negozi reali. Password e chiave incollata sono coperte dai test Go con server SSH locale. La prova browser usa il profilo temporaneo.
