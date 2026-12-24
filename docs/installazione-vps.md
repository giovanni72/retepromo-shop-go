# Configurazione di una VPS dal centrale

## 1. Identità e verifica

In Negozi → Tutti i nodi → Configura nuova VPS il proprietario indica IPv4, porta e utente. Usare HTTPS o la preview locale. Il servizio separato `cmd/vps-installer` ascolta solo su `VPS_INSTALLER_SOCKET` in una directory privata e accetta le reti IPv4 di `VPS_TARGETS` separate da virgola. Limitare le reti alle VPS amministrate, preferibilmente /32. Nessun comando libero dal browser.

Prima di inserire la password SSH o la chiave privata senza passphrase confrontare l’impronta Ed25519 con `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` nella console indipendente del provider. Il controllo successivo ripete la verifica prima dell’autenticazione. Servono Ubuntu 24.04 con systemd e cgroup v2, root o sudo senza richiesta interattiva e una macchina vuota dedicata. L’analisi rifiuta servizi in conflitto e installazioni preesistenti. Non registrare mai i corpi HTTP sul proxy.

## 2. Processo e ripresa

La verifica lascia la credenziale SSH nel modulo fino all’avvio. Il servizio mantiene la connessione per il lavoro in background e salva solo identità macchina, utente, avanzamento ed esito in `state/jobs.json` nella sua directory privata. Il pannello aggiorna lo stato ogni 3,5 secondi. Una sola installazione alla volta evita conflitti sul gateway. Se il processo si interrompe, riaprire il pannello e scegliere Riprendi installazione sulla stessa identità. Reinserire le credenziali. Il servizio riparte dal primo passo non completato. Il log systemd contiene soltanto identificativo e fase fallita. In questa fase il piano esegue la verifica SSH, le successive aggiungono le operazioni di installazione.

## 3. Sistema e registro

Il servizio supporta Ubuntu Server 24.04 dedicato con accesso APT, systemd utente, Bubblewrap e PostgreSQL 17. Usa la chiave PGDG del pacchetto Ubuntu. Crea l’utente di servizio retepromo, ruoli rpweb e rpprov e database rpnode su loopback. I segreti nascono sulla VPS e restano separati dal coordinatore. La ripresa riusa i valori protetti in /opt/retepromo/secrets. Impostare VPS_ORIGIN sul servizio centrale con origine HTTPS o http://localhost:8000 per il laboratorio. Il profilo iniziale usa budget automatico e mail di log. Le configurazioni SMTP e backup esterne richiedono credenziali dedicate.

## 4. Distribuzione

`VPS_HOME` indica la directory del centrale con control, release.pub.pem, distribution-N.json e bin (shop-release, shop-module, shop-node e node-22.24.0). I due host devono avere la stessa architettura. Il servizio blocca release in aggiornamento, controlla il registro dei moduli e trasferisce via SSH la directory attiva con feed e firma. La VPS verifica la firma prima della migrazione del database vuoto e registra la versione tramite shop-release adopt. Non vengono copiati database, configurazioni, token o credenziali dei negozi. I soli moduli ammessi sono configuratore, catalogo centrale, Stripe e PayPal. I worker dei moduli abilitati, il server, la coda, lo scheduler e SSR sono servizi systemd dell’utente. Il nodo è pronto a livello applicativo solo dopo le sonde HTTP e la verifica del socket.
