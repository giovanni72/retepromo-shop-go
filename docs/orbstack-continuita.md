# Continuità del laboratorio OrbStack

## Profilo iniziale con una VPS

Una sola macchina può eseguire centrale, negozi locali, PostgreSQL, gateway,
timer e client Restic. Il numero di negozi può crescere sullo stesso nodo.
Non registrare un secondo nodo fittizio. Lasciare assenti i peer, le regole
di emergenza remote e le loro sonde. Un guasto totale dell'unica macchina
richiede un ripristino. La continuità fra macchine è un'estensione opzionale.

Con il SaaS già configurato, lasciare vuote SHOPS_NODE_ALIASES,
SHOPS_GATEWAY_MAP, SHOPS_GATEWAY_RELOAD e SHOPS_GATEWAY_ADDRESSES.
Per monitorare la macchina con scripts/monitor_fleet.py impostare
SHOPS_NODE_AGENT=true nel processo web. Il socket privato in SHOPS_ROOT
è sufficiente, senza SSH verso altri server. Configurare in monitor.json
solo le sonde locali e abilitare vault dopo la prima copia. Nel profilo
singolo il pannello usa l'elenco dei negozi locali. Aggiungere i peer e
il routing di rete soltanto all'ingresso del secondo VPS. Il comando
`bash scripts/test-orbstack-edge.sh single` controlla la preview base con
negozio1.localhost e non contatta il secondo nodo.

## 1. Copie indipendenti dalla VM

Sul Mac il deposito dedicato è ~/.local/share/rp-orbstack-vault/NODO.
Ogni VM usa il proprio file vault/password 0600. Prima di dismettere una VM
conservare separatamente password, chiavi applicative, configurazioni e
pacchetti. Senza queste informazioni il deposito da solo è insufficiente.
Il montaggio Mac è condiviso e scrivibile. Non protegge da perdita del Mac
o cancellazione del deposito. In produzione basta uno storage separato,
anche con un solo server applicativo.

Eseguire come utente del servizio su ciascuna VM Ubuntu con Restic installato

```sh
bash scripts/orbstack-vault.sh ubuntu /Users/giovanni/.local/share/rp-orbstack-vault
```

Sostituire ubuntu con l'identificativo locale. Caricare il file
~/.local/share/rp-shop/vault/settings tramite EnvironmentFile nell'unità
web SaaS. SHOPS_BACKUP_INITIAL_FULL=true abilita il primo completo fuori
orario per i domini senza completi verificati. Usarlo durante la messa
in servizio con fermo autorizzato, poi rimuoverlo. Il completo ferma
il singolo negozio durante la produzione. La finestra è configurabile dal centrale.
I fallimenti con esito registrato ritentano dopo 5 minuti nella finestra
consentita. Le copie riuscite rispettano gli intervalli ordinari.

Installare scripts/check-vault.sh in bin della radice rp-shop e le unità
rp-vault-check.* tra quelle utente. Abilitare rp-vault-check.timer.
La domenica dalle 06:15 UTC vengono letti i dati dell'intero archivio,
riletta in streaming l’ultima copia per gruppo e controllato ogni dump con pg_restore.
Per il nuovo laboratorio SFTP vedere [Storage Box](storage-box.md).
Per una prova applicativa su dati sintetici eseguire scripts/test-network-recovery.sh.

Audit della fase 1. Restic 0.16.4 Ubuntu verificato su entrambi i nodi.
Superati test e vet mirati, test con due cluster temporanei, controllo
del primo completo, recupero isolato dell'ordine e dei media e rifiuto
di destinazione occupata o impronta errata. Nessun dato inviato fuori dal Mac.

### Attivazione del 20 dicembre

Preview 221 firmata b9a1090 su entrambi i nodi, senza nuove migrazioni.
Primo ciclo con registro, DB e completo verificati per ciascuna VM.
Dimensioni logiche dei completi 63.223.783 e 985.555 byte. Attivati
rp-vault-check.timer e controllo delle scadenze in monitor.json. Il
controllo settimanale ha intercettato pg_restore 16 sul secondo nodo
per un dump 17. Corretto PATH, ripetuta l'estrazione con successo per
tutti e tre i gruppi per nodo. Disabilitata l'opzione di primo completo
nel file di ambiente dopo la prima copia. Non applicata alcuna cancellazione
automatica degli snapshot.

## 2. Ingresso alternativo facoltativo

Con una VPS si conserva la 8000 e si omette completamente rp-edge-test.
In laboratorio il gateway Ubuntu espone anche 127.0.0.1:18081 duplicando
le due direttive listen 8000, rispettivamente con e senza default_server.
Configurazione iniziale salvata in fleet/nginx.pre-edge. Validazione e
ricarica tramite fleet/reload. La configurazione duale è in fleet/nginx.dual.

Su Mac avviare una sola volta `bash scripts/orbstack-edge.sh`. Il container
OrbStack rp-edge-test è limitato a 127.0.0.1:18080 senza riavvio automatico.
Per mantenere l'origine applicativa usare per esempio

```sh
curl --connect-to collaudo-vps.localhost:8000:127.0.0.1:18080 http://collaudo-vps.localhost:8000/health/ready
bash scripts/test-orbstack-edge.sh dual
```

Il proxy usa prima 18081. Se fallisce la connessione per una vetrina,
prova il backend secondario 18102 che valida il dominio. localhost resta
sul primario, rp-node2.localhost è escluso. Nessun replay esplicito di
richieste non idempotenti già inviate. Il passaggio diretto a 18102 in
HTTP è limitato al laboratorio. Non si promuovono copie archiviate.

Audit. Disabilitata temporaneamente la sola 18081 e ricaricato Nginx.
Confermati 502 per il centrale, 421 per negozio1 e 200 per collaudo-vps
sulla 18080. Ripristinata la configurazione duale, entrambi i negozi e il
centrale tornano 200. Un dominio inesistente riceve 502 dal gateway
primario senza contenuto applicativo. Verificati nginx -t e script dual.
La revisione automatica ha rifiutato il cambio persistente sulla 8000
per rischio di interruzione. Il percorso di prova è separato e non
protegge automaticamente le visite normali sulla 8000. Il gateway aggiuntivo
non risolve un guasto di Docker, del Mac o dei dati del negozio locale.

## 3. Casella di laboratorio fuori dalle VM

Facoltativa anche con una sola VPS. Eseguire dal Mac
`bash scripts/orbstack-mail.sh` una sola volta, poi `docker start rp-alerts`
dopo un arresto. Interfaccia http://localhost:18025, SMTP implicito TLS
sulla porta 11025, entrambi pubblicati solo sul loopback. Volume
rp-alerts-data. Nessun relay. Usare solo con dati di sviluppo.
Il certificato di host.orb.internal dura 365 giorni. Copiare esclusivamente
mail.crt dalla cartella ~/.local/share/rp-orbstack-mail del Mac nella VM
come monitor.crt accanto a monitor.json. Aggiornare bin/monitor_fleet.py.
In monitor.env 0600 per il timer impostare ad esempio

```dotenv
SMTP_HOST=host.orb.internal
SMTP_PORT=11025
SMTP_CA_FILE=/home/giovanni/.local/share/rp-shop/monitor.crt
MAIL_TO=operations@orbstack.invalid
MAIL_FROM=ubuntu@orbstack.invalid
```

Per il servizio reale utilizzare credenziali dedicate e un destinatario
autorizzato. Il certificato del laboratorio resta limitato a questo client.
Con notifica fallita si conservano le ultime 32 transizioni per il retry.
Un nodo totalmente spento non può generare allarmi da solo.

Audit. Entrambe le VM hanno verificato il certificato. Limitati gli Host
accettati dalla casella dopo l'avviso di Mailpit, Host estraneo respinto
con 403. Simulata una sonda su porta chiusa due volte per VM, poi
ripristinate le sonde corrette usando stato di prova separato. Ricevuti
esattamente quattro messaggi, un allarme e un rientro per nodo. Superati
i test Python di deduplicazione e rientro dopo errore di invio.

## 4. Carico durante il trasferimento

Eseguire `bash scripts/test-orbstack-load.sh`. Il comando esegue cinque
test applicativi di checkout, pagamenti online, eventi e importazione,
poi avvia i cluster PostgreSQL 17 temporanei e il collaudo del trasporto SSH.

Il primo nodo applicativo viene avviato senza gateway di rete e peer.
Si verificano creazione, elenco, disponibilità HTTP, statistiche, assenza
di proposte e risposta dell'agente locale prima di aprire il secondo nodo.
Seguono andata con interruzione e ripresa, poi ritorno sotto carico.

Durante il ritorno si trattengono dodici richieste concorrenti ammesse
dal dispatcher reale sul negozio di origine. Un handler esclusivo dei
test esegue transazioni SQL sintetiche su ordini, tentativi e eventi di
pagamento e prodotti. Le operazioni usano il pool di gestione del negozio
con una connessione. Il test non misura dodici scritture SQL parallele.
Il blocco del negozio respinge una nuova POST con 503, attende il termine
delle richieste già accettate e solo allora esporta il negozio.
La prova verifica i dati prima e dopo aver ripetuto le stesse richieste
sulla destinazione. Il carico concorrente simula la persistenza e i
vincoli del database. I percorsi di checkout e pagamento del prodotto
sono esercitati separatamente con provider di test.

Risultato del 20 dicembre. Dodici ordini, dodici eventi e dodici prodotti
aggiuntivi senza duplicati. Il ritorno ha impiegato circa 1,18 secondi
incluso il polling. Tutti gli 11 controlli del negozio vicino hanno dato
200. La durata riguarda il dataset sintetico locale, senza stime di
capacità Aruba o transazioni reali.
