# Report di audit del sistema multi-VPS

Data: 24 dicembre 2026. Commit esaminato: `31f032a`. Audit svolto in sola lettura, senza modifiche al codice e senza accesso alle VM in funzione.

## Esito

Il sistema regge bene in laboratorio. Non è ancora pronto per la produzione con clienti reali. Trasferimenti, identità SSH e assegnazioni sono ben protetti. I problemi principali riguardano la vita del nodo dopo l'installazione: guasto, rinnovo dei certificati e aggiornamento.

| N. | Rilievo | Priorità | Verifica |
| --- | --- | --- | --- |
| 1 | Una VPS persa blocca il centrale | Alta | Lettura del codice |
| 2 | I backup automatici non bastano a ricostruire un nodo | Alta | Lettura del codice |
| 3 | Certificato TLS interno senza rinnovo | Alta | Lettura del codice |
| 4 | Nodi installati dal pannello non aggiornabili dal pannello | Alta | Lettura del codice |
| 5 | Ripresa del passo Release che può fallire sempre | Media | Riprodotto |
| 6 | Stati senza uscita per nodi e installazioni | Media | Lettura del codice |
| 7 | Nuovi nodi senza backup esterno né monitoraggio | Media | Lettura del codice |
| 8 | Catalogo centrale incompleto sui nuovi nodi | Media | Lettura del codice |
| 9 | Firewall dell'hub WireGuard solo in laboratorio | Media | Lettura del codice |
| 10 | Web e installer con lo stesso utente | Media | Lettura del codice |
| 11 | Un nodo può cancellare i propri backup | Media | Lettura del codice |

## Perimetro

- Servizio di installazione: `cmd/vps-installer`, `internal/vps`, `scripts/rp-*`.
- Registro, agenti, trasferimenti, gateway e backup: `internal/shops`, `network.go`.
- Pannello: `handlers/admin/shops`, `VpsInstaller.vue`, `NetworkNodes.vue`.
- Laboratorio pubblico: `scripts/public-lab`.
- Guide: `gestione-multi-vps.md`, `installazione-vps.md`, `laboratorio-pubblico.md`, `collaudi-multi-vps.md`, `rete-operativa.md`.

## Priorità alta

### 1. Una VPS persa blocca il centrale

`changeMembership` interroga l'agente anche per la rimozione e si ferma se non risponde (`internal/shops/membership.go:117-118`). Una VPS distrutta o irraggiungibile non si può quindi togliere dal pannello. Richiede anche che la release del nodo coincida con quella del centrale.

Finché il nodo resta registrato falliscono:

- la creazione di negozi su qualsiasi nodo, perché `Place` interroga tutti gli agenti attivi (`internal/shops/fleet.go:366`)
- l'eliminazione di un negozio senza backup (`internal/shops/erase.go:16-25`)
- la verifica di un'assegnazione (`internal/shops/placement.go:104-117`)
- il collegamento di conti Stripe e PayPal (`internal/shops/payment_queue.go:261-275`)

Lo stato di svuotamento non aiuta, perché il nodo rimane fra quelli interrogati. La guida richiede agenti raggiungibili, ma non descrive il caso di un nodo perso.

**Correzione proposta.** Aggiungere una dichiarazione di nodo perso con password del proprietario e conferma dell'ID. Deve escludere il nodo dagli agenti attivi, revocare profilo e peer WireGuard, conservare l'elenco dei negozi coinvolti e impedire che il vecchio nodo torni a servire gli stessi domini.

**Verifica attesa.** Con un nodo spento e dichiarato perso si crea un negozio su un altro nodo. Se il vecchio nodo si riaccende non riceve traffico.

### 2. I backup automatici non bastano a ricostruire un nodo

Il servizio salva tabelle del registro, database e copie complete (`internal/shops/vault.go:105`, `internal/shops/backup.go:39`). Non salva `SHOPS_KEY`, generata sulla VPS da `cmd/vps-installer/database.sh` e conservata solo lì. La stessa osservazione vale per `store.env`, `shops.env` e la password Restic, salvo copia separata.

Senza `SHOPS_KEY`:

- il ripristino rifiuta gli archivi completi, perché ne verifica la firma con quella chiave (`internal/shops/snapshot.go:102`)
- le credenziali cifrate dei negozi non sono recuperabili

I dump PostgreSQL restano leggibili a mano. Un altro nodo ha una chiave diversa e non può ripristinare direttamente l'archivio. Lo script `scripts/public-lab/snapshot.sh` include le configurazioni, ma è un'operazione manuale di laboratorio. Le guide segnalano la necessità di conservare le chiavi a parte, senza un controllo che lo confermi.

**Correzione proposta.** Consegnare una copia cifrata delle chiavi a un deposito separato al termine dell'installazione. Mostrare nel pannello se la copia è stata confermata. Aggiungere un ripristino su un nodo diverso che ricifri le credenziali, come avviene nei trasferimenti.

**Verifica attesa.** Ricostruire un negozio su una VM vuota usando solo deposito Restic e copia delle chiavi.

### 3. Certificato TLS interno senza rinnovo

L'installer firma il certificato del nodo per 90 giorni (`cmd/vps-installer/network.go:71`). Non esiste un rinnovo e il passo TLS non si può ripetere su un'installazione completata. Un nodo installato il 24 dicembre 2026 scade il 24 marzo 2027.

Alla scadenza fallisce la verifica del gateway, usata almeno per creazioni, trasferimenti verso il nodo e controllo del tunnel. L'effetto sulle visite dipende dalla verifica TLS nella configurazione Nginx del centrale, che non è nel repository.

Il timer Certbot del laboratorio rinnova soltanto il certificato pubblico. Anche la scadenza mostrata nel pannello è quella pubblica. Per i nodi su rete privata il controllo dell'installer non viene eseguito (`cmd/vps-installer/monitor.go:19`).

**Correzione proposta.** Rinnovare in automatico quando mancano 30 giorni, con sostituzione atomica e reload di Nginx. Mostrare la scadenza interna per tutti i nodi e avvisare a 15 giorni.

**Verifica attesa.** Forzare un rinnovo su un nodo con negozi attivi e confrontare il numero di serie servito, senza interruzioni.

### 4. Nodi installati dal pannello non aggiornabili dal pannello

L'aggiornamento remoto richiede `SHOPS_NODE_UPDATES=true` (`network.go:66`) e il supervisore. L'installer non imposta la variabile e non installa il supervisore. Sull'agente il comando viene quindi rifiutato (`internal/shops/agent.go:155`).

Dopo un aggiornamento del solo centrale, i nodi con release diversa perdono:

- la gestione remota dei negozi (`internal/shops/remote_admin.go:67`)
- i trasferimenti (`internal/shops/rebalance.go:75`)
- la possibilità di ricevere nuovi negozi (`internal/shops/fleet.go:324`)
- la rimozione dal pannello (`internal/shops/membership.go:118`)

L'unico script disponibile, `scripts/public-lab/release.sh`, è legato alla macchina di laboratorio.

**Correzione proposta.** Installare e configurare supervisore e feed firmato insieme al nodo. Mostrare nel pannello i nodi rimasti indietro.

**Verifica attesa.** Aggiornare un nodo pilota dal pannello, poi provare il rifiuto di una release non valida.

## Priorità media

### 5. Ripresa del passo Release che può fallire sempre

Se la connessione cade dopo l'attivazione remota ma prima della conferma, il passo viene ripetuto. `cmd/vps-installer/release.sh:4-7` riconosce la release attiva ed esce senza leggere il pacchetto in arrivo. Il client SSH di Go segnala `EOF` e il passo risulta fallito a ogni ripresa.

Prova con `golang.org/x/crypto` 0.59.0, un server OpenSSH reale in ambiente isolato e una copia equivalente della funzione `run`:

| Dimensione | Uscita anticipata | Pacchetto letto prima di uscire |
| --- | --- | --- |
| 0 MiB | Riuscito | Riuscito |
| 1 MiB | Riuscito | Riuscito |
| 8 MiB | `EOF` | Riuscito |
| 150 MiB | `EOF` | Riuscito |

La prova ha usato uno script ridotto con la stessa uscita anticipata, non l'intera installazione.

**Correzione proposta.** Aggiungere `cat >/dev/null` prima di `exit 0` e un test di ripresa con un pacchetto di almeno 8 MiB.

### 6. Stati senza uscita per nodi e installazioni

- **Nodo rimosso.** Un nodo installato dal pannello e poi rimosso diventa `disabled` e viene ignorato (`internal/shops/installed.go:78`). La nuova registrazione cerca solo i profili statici (`internal/shops/membership.go:96`). La guida indica invece che si può registrare di nuovo (`docs/rete-operativa.md:289`). Vale solo per gli alias configurati a mano.
- **Installazione fallita.** Un lavoro sospeso si può soltanto riprendere. La dismissione è ammessa per installazioni completate (`cmd/vps-installer/retire.go:41`). Se la VPS non esiste più, il lavoro rimane in elenco e il suo indirizzo WireGuard resta occupato.
- **Indirizzo cambiato.** Se cambia l'IP della VPS la ripresa viene rifiutata (`cmd/vps-installer/jobs.go:120`).

**Correzione proposta.** Aggiungere una nuova registrazione per i nodi installati e un annullamento delle installazioni incomplete che liberi tunnel e profilo.

### 7. Nuovi nodi senza backup esterno né monitoraggio

L'installer non configura il deposito Restic e non installa `rp-monitor`. La guida lo dichiara per i backup, ma il nodo risulta operativo anche senza. Per i nodi su rete privata il riquadro dello stato delle copie non compare.

Il centrale registra un nodo irraggiungibile nel pannello e nello storico (`internal/shops/alerts.go`), senza inviare notifiche. Un nodo spento non può avvisare da solo. Con password Restic non valida il servizio di backup si ferma con una sola riga nei log (`internal/shops/vault.go:208`).

**Correzione proposta.** Inviare dal centrale una notifica esterna per nodo irraggiungibile e copia in ritardo. Segnalare come incompleto un nodo senza backup, prima di assegnargli negozi.

### 8. Catalogo centrale incompleto sui nuovi nodi

L'installer distribuisce il modulo `central-catalog` (`cmd/vps-installer/release.go:40`), ma non configura `SHOPS_CATALOG_UPSTREAM` (`network.go:335`) né il tunnel dedicato descritto in `docs/catalogo-condiviso.md`. In questa condizione il nodo usa come sorgente il proprio registro e non il catalogo del centrale. Il controllo dei trasferimenti confronta i pacchetti, non questa configurazione.

**Correzione proposta.** Configurare il collegamento durante l'installazione oppure escludere il modulo e rifiutare i negozi che lo usano.

**Verifica attesa.** Trasferire su un nuovo nodo un negozio con catalogo centrale e controllare articoli e aggiornamenti. Questo comportamento non è stato provato.

## Sicurezza

### 9. Firewall dell'hub WireGuard solo in laboratorio

Il blocco delle connessioni originate dai nodi verso il centrale è in `scripts/public-lab/hub.sh`. La guida di installazione non lo richiede. Senza quel filtro un nodo compromesso può raggiungere i servizi del centrale in ascolto sull'indirizzo del tunnel o su tutte le interfacce.

**Correzione proposta.** Rendere il filtro un requisito dell'hub e far fallire il passo WireGuard se manca.

### 10. Web e installer con lo stesso utente

Il servizio di installazione è separato come processo, ma la guida prevede lo stesso utente del web. Chi compromette il processo web può leggere la chiave della CA interna e le chiavi SSH operative dei nodi, e modificare `VPS_TARGETS`.

**Correzione proposta.** Usare un utente dedicato per l'installer, con chiave della CA non leggibile dal web e accesso al solo socket. Le chiavi operative richiedono una soluzione distinta, perché oggi il web le usa per interrogare gli agenti.

### 11. Un nodo può cancellare i propri backup

L'account SFTP di laboratorio può scrivere nel deposito e lo stesso nodo esegue `restic forget` (`scripts/public-lab/vault.sh:10-16,68`). Un nodo compromesso può quindi eliminare le proprie copie.

**Correzione proposta.** Usare un deposito in sola aggiunta o con snapshot immutabili. Eseguire la conservazione da una macchina diversa.

## Aspetti solidi

- L'impronta Ed25519 viene verificata prima di inviare la credenziale SSH, con test dedicato.
- Le destinazioni sono limitate a `VPS_TARGETS` e dal browser non arrivano comandi liberi.
- Password e chiavi SSH iniziali non vengono scritte nel registro dei lavori.
- La chiave operativa è limitata per indirizzo e al solo comando `shop-node`.
- Le operazioni sensibili richiedono la password del proprietario e hanno un limite di frequenza.
- I trasferimenti escludono l'origine prima di attivare la destinazione, si possono riprendere e verificano l'impronta dell'archivio.
- I backup vengono riletti e confrontati dopo l'invio.
- PostgreSQL ascolta in locale e il gateway del nodo accetta solo l'indirizzo del centrale.

## Verifiche eseguite

| Controllo | Esito |
| --- | --- |
| 18 file di test JavaScript in `tests` | Superati |
| 2 test Python di `monitor_fleet` | Superati |
| Sintassi Bash degli script esaminati | Corretta |
| Regole di conflitto di `rp-wg-peer`, 4 casi simulati | Come attese |
| Ripresa del passo Release su OpenSSH | Difetto riprodotto |

## Limiti

- I test Go e quelli con PostgreSQL non sono stati eseguiti, perché le dipendenze non erano scaricabili nell'ambiente di prova.
- Le VM OrbStack e la configurazione attiva del centrale non sono state controllate.
- Il file `.env` non è stato aperto.
- A parte il punto 5, i rilievi derivano dalla lettura del codice e vanno confermati con una prova mirata.

## Ordine di intervento proposto

1. Correzione della ripresa del passo Release (punto 5), piccola e circoscritta.
2. Rinnovo del certificato interno (punto 3), entro il 24 marzo 2027 per i nodi installati il 24 dicembre 2026.
3. Dichiarazione di nodo perso e uscita dagli stati bloccati (punti 1 e 6).
4. Copia delle chiavi e ripristino su un nodo diverso (punto 2).
5. Aggiornamento remoto dei nodi (punto 4).
6. Notifiche, backup e catalogo sui nuovi nodi (punti 7 e 8).
7. Isolamento di hub, installer e deposito (punti 9, 10 e 11), prima di esporre nodi su Internet.
