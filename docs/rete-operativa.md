# Gestire più reti e ripristinare un nodo

Per il coordinamento da un unico pannello parti dal
[registro VPS](#registro-dei-vps-nel-pannello-negozi), poi configura
[agenti SSH](#agente-su-ssh-opzionale), [gateway](#gateway-condiviso) e
[operazioni](#operazioni-dal-centrale). Il seguente piano statico resta
disponibile per reti indipendenti e per inizializzare la mappa del gateway.

I due strumenti si eseguono dalla radice del progetto. Per distribuirli
compilare con `go build -o /percorso/bin/ ./cmd/network-plan ./cmd/network-recovery`.
Non avviano servizi e non modificano la configurazione in uso.

## Distribuzione dei domini

Ogni nodo ospita un centrale autonomo e i negozi del suo registro. Usare
database, chiavi, percorsi e supervisori distinti. Anche il catalogo centrale
e la gestione amministrativa restano locali al nodo. Per espandere la capacità
aprire i nuovi negozi sul centrale prescelto e aggiungere i loro domini al piano.
Cambiare un indirizzo nella mappa non trasferisce dati o credenziali.
Per un singolo centrale continua a valere la [configurazione ordinaria](negozi.md).

Esempio di `nodi.json` per due reti indipendenti.

```json
[
  {
    "central": "centrale-a.example.it",
    "address": "10.10.0.11:8443",
    "shops": ["uno.example.it", "due.example.it"],
    "central_cost": 24,
    "budget": 70,
    "runtime": {"*": {"pool": 6, "background_pool": 2}}
  },
  {
    "central": "centrale-b.example.it",
    "address": "10.10.0.12:8443",
    "shops": ["tre.example.it"],
    "central_cost": 24,
    "budget": 70
  }
]
```

Inserire tutti i domini, inclusi quelli momentaneamente indisponibili.
Usare indirizzi IP privati con porta e nomi DNS minuscoli esatti. Indicare
in `central_cost` il massimo complessivo dei pool del centrale, in `budget`
il numero effettivo di connessioni assegnate ai pool e in `runtime` lo stesso
oggetto JSON di `SHOPS_RUNTIME`. Se il budget è automatico ricavare il valore
numerico dal journal. Riservare a parte le connessioni di servizio indicate
nella [guida ai pool](negozi.md#prestazioni-per-dominio).

```sh
go run ./cmd/network-plan nodi.json > nodi.candidato.conf
```

Il comando applica il calcolo del provisioning. Nell’esempio la prima rete
impegna al massimo 46 connessioni e la seconda 37. Dominio o indirizzo
duplicato, parametri non validi e budget superato interrompono la generazione.
Il piano è statico. Rigenerarlo dopo ogni variazione e conservare la versione
precedente per il rientro.

1. Sul bilanciatore predisporre Nginx con `stream` e `ssl_preread` e una porta
   443 libera. Includere il file generato dentro `stream {}`. La direttiva
   `map_hash_bucket_size` deve apparire una sola volta nel blocco. Evitare
   qualsiasi indirizzo che riporti al listener del bilanciatore. Un nome SNI
   sconosciuto o assente chiude la connessione. Non è previsto il passaggio
   automatico a un altro registro in caso di guasto.
2. Sui nodi predisporre un listener Nginx **privato** con, per esempio,
   `listen 10.10.0.11:8443 ssl proxy_protocol;`, `real_ip_header proxy_protocol;`
   e `set_real_ip_from` limitato all’IP del bilanciatore. Limitare anche
   l’accesso di rete a quell’IP. Il bilanciatore inoltra TLS e invia PROXY
   protocol. I certificati e i controlli HTTP restano sui nodi. Conservare
   separato il listener locale usato dalle sonde di aggiornamento.
3. Configurare certificati e `server_name` per i soli domini del nodo.
   Rifiutare richieste con Host diverso dal nome TLS e configurare
   `APP_URL` con l’origine pubblica HTTPS, senza la porta privata.
   Mantenere i frammenti di release del nodo. Verificare anche la gestione
   della porta 80 e il rinnovo dei certificati secondo la propria installazione.
4. Verificare con `nginx -t` e collaudare un dominio per ogni nodo, il rifiuto
   di un nome sconosciuto e l’IP client prima di cambiare il DNS pubblico.

Per il collaudo isolato usare `bash scripts/test-network-plan.sh`. Per misurare
il solo instradamento Go, eseguire il comando seguente. Il P99 considera fino
alle ultime 65.536 misure per scenario. Il test seriale usa risposte sintetiche
e lascia fuori rete, rendering, processi figli e PostgreSQL. Per dimensionare
i server misurare anche le pagine reali, i tempi di attesa e le risorse dei nodi.

```sh
go test ./internal/shops -run '^$' -bench BenchmarkDomainRouting -benchtime=100000x -benchmem
```

## Backup coordinato a freddo

Questa procedura copia **l’intero cluster PostgreSQL dedicato** del nodo,
compresi ruoli, registro e database. Richiede la stessa versione principale
e un sistema compatibile per il ripristino fisico. Per un singolo negozio
vedi [shop-recovery](../README.md#backup-e-ripristino).

- Programmare una finestra di manutenzione. Fermare applicazioni, scheduler,
  worker, moduli, supervisori e altri scrittori. Arrestare regolarmente PostgreSQL
  e impedirne il riavvio per tutta la copia. Rendere disponibile `pg_controldata`
  della stessa versione nel PATH. Il comando controlla lo stato del cluster,
  ma non gestisce i servizi.
- Usare cinque directory assolute separate. `postgres` è PGDATA, `shops` è
  SHOPS_ROOT inclusi media e archivio comune, `media` è CATALOG_MEDIA_ROOT del
  centrale, `modules` è la radice dei pacchetti installati (vuota se assenti).
  In `private` raccogliere il file `.env` completo, le chiavi, le configurazioni
  esterne di PostgreSQL, i segreti dei moduli e i riferimenti alla release.
  La verifica del file `.env` controlla solo presenza e dimensione.
- Verificare la disponibilità degli artefatti della release e delle estensioni
  PostgreSQL. Sono esclusi percorsi esterni alle cinque directory. Link simbolici,
  tablespace esterni collegati e file speciali, inclusi socket residui, bloccano
  la copia. Usare directory stabili sotto controllo dell’amministratore.
- Preparare una destinazione nuova su un volume privato cifrato, con spazio
  per l’intera copia. **I dati e le chiavi sono in chiaro nella directory.**
  Conservare l’impronta SHA-256 separatamente in un archivio fidato.

```sh
network-recovery backup --postgres /srv/postgres/data --shops /srv/saas/shops \
  --media /srv/saas/media --modules /srv/saas/modules --private /srv/saas/private \
  --output /backup/rete-a-001
```

Il comando rilegge l’origine e la copia, sincronizza i dati e pubblica la
directory senza sovrascrivere una destinazione esistente. Conservare l’impronta
stampata e una copia cifrata fuori dal nodo. Pianificare conservazione e prove
periodiche su un host isolato. Impostare `SHA256` con l’impronta conservata.

```sh
network-recovery verify --input /backup/rete-a-001 --sha256 "$SHA256"
network-recovery restore --input /backup/rete-a-001 --sha256 "$SHA256" \
  --output /recupero/rete-a-001
```

Il ripristino ricostruisce le cinque directory nella destinazione nuova.
I permessi dei file ordinari sono conservati. Le directory sono private e
l’utente della copia diventa proprietario. Riassegnare proprietari e gruppi
ai servizi corretti, verificare ACL e percorsi assoluti, chiavi e configurazioni
prima del riavvio. Avviare PostgreSQL isolato, verificare database e ruoli, poi
provare centrale, accessi ai negozi, immagini e moduli con invii e pagamenti
esterni disabilitati. Passare al nodo recuperato solo dopo le verifiche e con
il precedente fermo. Nessun comando sovrascrive i servizi correnti.

`bash scripts/test-network-recovery.sh` ripete il collaudo in Docker senza rete
con PostgreSQL 17, dati sintetici e una copia alterata. Il test verifica anche
il riavvio del database ripristinato. La prova periodica sui propri archivi
resta necessaria per verificare configurazioni, permessi e segreti reali.

## Assegnare nuovi domini

Per ogni nodo sono disponibili tre limiti opzionali sui secondari.
`memory_mib` somma i massimi di memoria, `cpu` somma il parallelismo
e `max_stores` limita il numero di negozi. Zero esclude il relativo vincolo.
Riserva separatamente capacità per il centrale e i servizi comuni.
Per proporre una distribuzione mantenendo fisse le assegnazioni già presenti
passa un secondo file JSON, ad esempio `["nuovo.example.it","altro.example.it"]`.

```sh
go run ./cmd/network-plan nodi.json nuovi-domini.json > nodi.candidato.conf
```

Per ciascun dominio, in ordine, il programma sceglie il nodo con il minore
utilizzo previsto della risorsa più impegnata, a parità vince il primo.
È una scelta progressiva. Se non trova spazio prova un ordine diverso o
preassegna i negozi più pesanti. In caso di errore il piano non viene emesso.
Verifica le proposte e riporta le assegnazioni accettate in nodi.json.
Questo comando non crea negozi, non sposta database e non attiva la mappa.

## Misure riproducibili su Ubuntu OrbStack

Da macOS esegui `bash scripts/benchmark-network-linux.sh`. Compila due
binari temporanei statici, collauda Bubblewrap e cgroup e ripete tre volte
i benchmark sintetici. Il P99 è calcolato sugli ultimi 65.536 campioni al massimo.
Il 19 dicembre 2026 la VM Linux arm64 esponeva 17 CPU logiche e 31 GiB di RAM.
Go 1.27.4, una richiesta per volta. Mediana dei tre valori P99 per dimensione.

| Domini | Routing per richiesta | Preparazione elenco in memoria |
|---:|---:|---:|
| 10 | 875 ns | 20,08 µs |
| 100 | 541 ns | 1,56 ms |
| 1000 | 417 ns | 3,70 ms |

Nessun errore nelle verifiche dei domini o delle righe. Le misure escludono
rete, SQL, rendering e processi ecommerce reali. Con 1000 righe la preparazione
esegue tre allocazioni per circa 598 kB. Questi dati non stimano quanti negozi
attivi possa sostenere un server. Il test di routing TLS su due nodi simulati
è separato e si esegue con `bash scripts/test-network-plan.sh`.

## Registro dei VPS nel pannello Negozi

La migrazione 10 del registro crea `managed_nodes` e associa ogni negozio
esistente a `local` con generazione 1. Conserva database, media e domini.
Prima dell'aggiornamento salva una copia coordinata. Una versione precedente
non può aprire il nuovo registro. Il pannello mostra numero di negozi,
release, budget PostgreSQL ed eventuale canone mensile in centesimi.
Il budget riguarda i pool, non le connessioni aperte. La capacità zero
non impone un limite al numero di negozi. Lo stato amministrativo del nodo
non costituisce una sonda di disponibilità. Non cambiare node_id a mano.
Il processo locale carica solo le righe assegnate a local.

Nella preview 218 **Infrastruttura** elenca i domini per nodo. Le sezioni
**Negozi creati** e **Spazio media dei negozi** usano invece i negozi del
registro locale. Con un negozio per nodo su due VPS, ciascuna di queste
sezioni sul centrale mostra un solo negozio. Per trovare un dominio remoto
apri **Domini sul nodo** sul VPS di destinazione. Prima di considerare un
negozio mancante controlla anche l'ultima sonda e lo stato del trasferimento.
Il [collaudo della 218](collaudi-multi-vps.md#audit-finale-della-218)
riporta i controlli incrociati e le priorità proposte.

## Esecuzione locale e blocco persistente

Il coordinatore riserva la capacità e affida creazione e ripristino a
`LocalNode`. La migrazione 11 registra le operazioni in `managed_operations`.
Hold esclude il dominio dal router, attende le richieste ammesse e ferma il
processo prima di confermare la transazione. Una volta confermato il blocco
sopravvive ai riavvii, anche manuali. Release richiede lo stesso identificativo
e la generazione corrente. L'esito incerto di un commit richiede la rilettura
del registro al riavvio. Non sbloccare un'origine se la destinazione ha
iniziato ad accettare scritture. Le operazioni di provisioning interrotte
continuano a usare managed_provisioning e il controllo di integrità.

## Trasferimento a freddo tra registri

La migrazione 12 rende definitiva l'esclusione dell'origine tramite Seal.
La sequenza interna è Hold, Export, copia privata della directory, Stage,
Seal sull'origine e solo dopo la conferma Release sulla destinazione.
Stage verifica la firma, il dominio, l'operazione, la release, i moduli e i
file, importa con pg_restore e prepara il processo senza dare il segnale di
avvio. La scheda rimane bloccata. La password PostgreSQL viene generata sul
nuovo nodo. Le credenziali del negozio sono ricifrate per il passaggio, poi
con la chiave del destinatario. Il ticket è riservato e va separato dal dump.
Il dump contiene dati personali in chiaro e richiede un canale protetto e
directory private. Come nel ripristino, sessioni e cache vengono invalidate.

Prima del blocco sospendere import, riconciliare gli ordini e verificare
le code e i pagamenti. Dopo il cambio controllare le notifiche esterne
prima di riprendere le attività. La copia è completa durante il fermo.
Non è una replica continua. In caso di esito incerto non attivare altre copie.
Dopo la verifica il coordinatore archivia automaticamente la copia sigillata.
Il rientro richiede un nuovo trasferimento dal nodo che ha i dati aggiornati.

Verifica con `bash scripts/test-transfer.sh` (Docker, PostgreSQL 17 e
client PostgreSQL locali). Due cluster effimeri, radici e chiavi distinte,
client OpenSSH e binario shop-node su loopback con chiavi di prova.
Il test esclude i VPS reali e simula il gateway. La prova del reload Nginx
con backend distinti è in scripts/test-network-plan.sh.

## Agente su SSH (opzionale)

La migrazione 13 conserva l'ultimo inventario per nodo. Ogni VPS esegue il
servizio SaaS con il proprio registro PostgreSQL, SHOPS_ROOT e SHOPS_KEY.
Abilita SHOPS_NODE_AGENT=true sul nodo. Compila con
`go build -o /percorso/shop-node ./cmd/shop-node`. Nel file authorized_keys
dell'utente del servizio limita la chiave dedicata del coordinatore con
`restrict,command="/percorso/shop-node /percorso/shops/control.sock"`.
La directory del socket deve essere SHOPS_ROOT privata. Il possesso di questa
chiave equivale alla gestione di tutti i negozi del nodo. Rimuoverla revoca le
nuove connessioni. Verifica prima l'identità host per un canale indipendente.

Sul centrale configura un alias SSH per VPS con utente e identità dedicati,
IdentitiesOnly yes, senza multiplexing. Per la registrazione automatica
resta disponibile `SHOPS_NODE_ALIASES='["vps-02","vps-03"]'`. Per gestire
l'ingresso dal pannello lascia il nuovo alias fuori da questa lista.
La sonda dei nodi registrati legge tramite SSH ogni
30 secondi release, spazio libero, limiti e domini. Dopo 90 secondi senza
risposta il dato è scaduto. Il nodo prosegue autonomamente. Disabilita gli
accessi pubblici al pannello del registro tecnico remoto. Il socket accetta
solo comandi applicativi. I trasferimenti passano in streaming con ticket
riservato. Il test locale usa lo stesso protocollo attraverso socket Unix.

## Aggiunta e rimozione dal centrale

1. Prepara l'agente e il profilo SSH dedicato. Inserisci l'alias e il relativo
   indirizzo privato in `SHOPS_GATEWAY_ADDRESSES`, conservando `local` e gli
   altri profili. Configura il gateway come indicato sotto e riavvia il
   coordinatore quando modifichi l'ambiente. Usa un alias distinto per ogni VPS.
2. In **Negozi → Tutti i nodi → Aggiungi nodo** scegli il profilo, indica nome
   e canone mensile in centesimi e conferma con la password del proprietario.
   Il centrale verifica l'agente via SSH, la release, l'inventario vuoto e
   l'assenza di assegnazioni nella mappa e nel registro. La verifica TLS per
   il dominio avviene al momento dell'assegnazione del negozio.
3. Per dismettere una VPS imposta lo stato di svuotamento, sposta i negozi e
   attendi la fine dei trasferimenti e della pulizia delle copie. Verifica
   gli archivi da conservare prima di scollegare il nodo. Mantieni l'agente
   raggiungibile e sulla stessa release fino alla conferma di **Rimuovi nodo**.
4. La rimozione persiste nel registro con stato `disabled`, anche per gli
   alias automatici. Ferma le sonde SSH e lascia intatti storico, archivi,
   credenziali e VPS. Il nodo locale resta protetto e continua a usare il
   gateway. Puoi registrare di nuovo il profilo dal pannello. Per dismetterlo
   definitivamente revoca la chiave e togli il profilo dalla configurazione.

## Gateway condiviso

Configura sul coordinatore SHOPS_GATEWAY_MAP con il percorso assoluto
del frammento di network-plan e SHOPS_GATEWAY_ADDRESSES con una mappa
come `{"local":"10.10.0.11:8443","vps-02":"10.10.0.12:8443"}`.
Usa indirizzi privati univoci e certificati validi già presenti sui nodi.
La sonda invia PROXY UNKNOWN, imposta SNI e verifica la catena e il nome TLS.
Predisponi separatamente emissione e rinnovo dei certificati.
SHOPS_GATEWAY_RELOAD indica un eseguibile assoluto senza argomenti, gestito
dall'operatore, che valida con nginx -t e richiede il reload solo se valido.
Deve restituire un errore in caso di mancata applicazione. Esegui senza
privilegi superflui, con un solo coordinatore autorizzato alla scrittura.
Mantieni la directory privata separata dai file pubblici e includi il singolo
file nel gateway. La copia .previous conserva la mappa precedente. La
sostituzione controlla la destinazione attesa e ripristina la mappa al
fallimento del comando. I commenti di capacità restano quelli del piano iniziale.

## Operazioni dal centrale

La migrazione 14 aggiunge managed_placements e managed_transfers. Per abilitare
la gestione distribuita configura gli alias e il gateway sul solo coordinatore.
Il gateway abilita anche il suo agente locale. Associa ogni dominio a un unico
nodo e predisponi prima DNS, listener, certificati e spazio di lavoro. Conserva
il registro tecnico dei nodi separato dal pannello accessibile ai clienti.

In **Negozi → Infrastruttura** usa Aggiorna per leggere lo stato e le ultime
50 operazioni, con priorità alle incomplete. Impostazioni permette di indicare
il canone in centesimi e sospendere le nuove assegnazioni. L'inventario fisico
include copie inattive. Il numero di copie non è il numero di abbonamenti.
Per gli aggiornamenti opt-in imposta SHOPS_NODE_UPDATES=true sul nodo già
configurato per il feed firmato e il supervisore. Controlla la proposta e
conferma versione e impronta nodo per nodo. Attendi la versione attiva e
verifica le vetrine prima di approvare il nodo successivo. Non aggiornare
durante un trasferimento. L'approvazione inoltra la richiesta al supervisore.

La creazione distribuita controlla la presenza del dominio su tutti gli agenti
e richiede che siano raggiungibili. La modalità automatica considera solo
nodi operativi compatibili con release, moduli e limiti locali, privilegiando
il minore rapporto tra negozi previsti e limite configurato. Imposta limiti
positivi e confrontabili. La creazione distribuita è sincrona. Il flusso a
nodo singolo resta asincrono.

### Verifica assegnazione

Se la creazione si interrompe o il gateway fallisce dopo l’eliminazione, apri
**Negozi → Infrastruttura → Nodi e trasferimenti → Verifica assegnazione**.
Inserisci il dominio senza protocollo o porta e conferma con la password del
proprietario. Il centrale interroga i nodi e confronta stato, release e registro.

- Se il negozio è operativo sul nodo prenotato, il centrale ripristina la rotta.
- Se il negozio è assente ovunque, il centrale rimuove la rotta corrispondente
  e libera la prenotazione. Per i vecchi negozi senza prenotazione può rimuovere
  solo una rotta residua verso il nodo locale.
- Con nodi irraggiungibili, dati discordanti o trasferimenti aperti la verifica
  si ferma. Ripristina la connettività, controlla il gateway e ripeti la verifica.
  Evita modifiche manuali al registro.

### Trasferimento e annullamento

Per avviare un trasferimento il centrale, l’origine e la destinazione devono
avere la stessa release. Da **Domini sul nodo** seleziona Trasferisci, destinazione e password del
proprietario. La procedura registra ogni passaggio e continua a browser chiuso.
Stima lo spazio con database e media privati, esclusi archivio condiviso,
crescita durante la copia e file temporanei del coordinatore. Prevedi spazio
sufficiente su tutti e tre i sistemi. Il coordinatore usa un file temporaneo
privato scollegato dalla directory appena aperto. In caso di errore verifica
lo stato dei due nodi e correggi la causa prima di scegliere Riprendi. Dopo un
riavvio del coordinatore le operazioni incomplete restano sospese. La modifica
del gateway precede l'apertura della destinazione. Le funzioni di amministrazione
locale di dettaglio restano nel registro tecnico che ospita il processo.

Se il trasferimento è sospeso prima dell’esclusione definitiva, puoi scegliere
**Annulla trasferimento** e confermare con la password del proprietario.
Il centrale verifica la rotta, registra l’annullamento sull’origine, la riapre e
ne controlla la disponibilità. Se il trasferimento era ancora nei controlli
preliminari, il negozio è rimasto aperto. Se il centrale non può verificare
l’origine, correggi il guasto e usa **Riprendi annullamento**.
Dopo l’esclusione definitiva puoi solo proseguire con **Riprendi**, anche se
il centrale aveva perso la risposta dell’origine.

Quando compare **Pulizia della destinazione in attesa**, l’origine è già stata
riattivata. Il centrale conserva nel registro la richiesta di rimozione della
copia provvisoria e la riprova automaticamente anche dopo un riavvio.
Il controllo avviene ogni 30 secondi e dopo un tentativo fallito trascorre
almeno un minuto prima del successivo. Ripristina il collegamento al nodo e
controlla lo storico per la voce **Copia provvisoria rimossa**. Evita di
avviare o cancellare manualmente la copia.

## Conservazione e rientro

La migrazione 15 aggiunge managed_retained. Dopo la conferma di attivazione
il coordinatore salva i metadati originali, disabilita il login del ruolo,
rinomina ruolo, database e directory con un nome retained_ derivato
dall'operazione e libera l'assegnazione fisica. Il vecchio registro rifiuta
la ricreazione ordinaria di quel dominio. La copia precedente rimane privata.
Non riutilizzare i dati retained_ per riprendere la vendita. Per rientrare
trasferisci dal nodo attualmente attivo, includendo così le modifiche successive.
L’eliminazione definitiva del negozio con **Nessun backup** rimuove anche
le copie trattenute su tutti i nodi, senza attendere la scadenza. Aggiorna i
nodi secondari prima del centrale. Per la sola [rimozione delle copie](negozi.md)
di un negozio ancora attivo, nel pannello le copie diventano eliminabili dopo 30 giorni. La scadenza
non cancella i dati né libera spazio. Controlla lo spazio,
includi registro, chiavi e media nei backup e definisci una politica di
conservazione prima dell'uso su dati reali.

## Collaudo prima dell'attivazione

| Prova | Verifica |
| --- | --- |
| scripts/test-transfer.sh | Cluster PostgreSQL 17 separati, firma errata, blocco riavvio, esclusione del nodo in svuotamento, arresto al guasto del gateway, riavvio del coordinatore, ripresa SSH, ritorno con media aggiornati |
| scripts/test-shop-network.sh | Registro SaaS, accesso proprietario, moduli, catalogo tramite feed locale, backup e ripristino |
| scripts/test-network-plan.sh | SNI e Host, rifiuto domini estranei, reload della mappa su Nginx isolato |
| scripts/test-network-recovery.sh | Backup a freddo e ripristino PostgreSQL e media |

Per la prova su VPS predisponi due ambienti di collaudo con registri e chiavi
indipendenti, isolamento Linux attivo, identità SSH dedicate e gateway
separato. Misura il fermo con un catalogo rappresentativo e verifica lo spazio
di archiviazione prima e dopo il rientro. Con Stripe in modalità di prova,
esegui un pagamento a cavallo del fermo, controlla il reinvio del webhook,
un solo ordine e un solo addebito. Ferma il coordinatore e verifica dal
gateway che un negozio remoto già attivo venda ancora. Interrompi una copia
e verifica la ripresa. Prova separatamente l'aggiornamento firmato di un nodo
pilota e il comportamento al rifiuto della release. Il test locale non
certifica questi scenari di produzione. Non eseguire un cambio di release
del coordinatore durante una migrazione in corso.

### Checklist database di pre-produzione

Eseguire entrambe le prove sulla release candidata in un laboratorio PostgreSQL isolato.
Seguire il [protocollo di interruzione e failover](retry-database.md#prove-di-pre-produzione).
Le due VPS della preview hanno registri indipendenti e non costituiscono una coppia primaria e replica.

- [ ] **Interruzione TCP durante il commit.** Interrompere la connessione prima e dopo la persistenza della scrittura. Verificare che ogni operazione produca al massimo un effetto e che un esito incerto sia riconciliato prima di riprovare.
- [ ] **Failover PostgreSQL.** Isolare il vecchio primario, promuovere la replica e verificare riconnessione, integrità e ripresa delle scritture. Allegare tempi, eventuali perdite e risultati del ripristino al verbale.

### Checklist SSR di pre-produzione

Le quattro fasi sono rinviate alla pre-produzione. Usare la release candidata e
un ambiente isolato rappresentativo della prima VPS. Seguire il
[protocollo SSR](ottimizzazione-ssr.md#verifiche-di-pre-produzione).

- [ ] **31A — Stabilità.** Eseguire senza modifiche applicative le prove da 10.000 e 50.000 rendering con richieste concorrenti, più negozi e cinque lingue. Registrare memoria e stato dei worker dopo 5, 15 e 30 minuti di inattività.
- [ ] **31 — Analisi e ottimizzazione.** Valutare i risultati della 31A. Se emergono anomalie, profilare, correggere e ripetere le stesse prove. Se non servono interventi, motivare la chiusura nel verbale.
- [ ] **32 — Dimensionamento VPS.** Validare numero di worker, limiti e margine di memoria sulla prima VPS con i servizi concorrenti. Documentare quando distribuire il carico su altri nodi.
- [ ] **33 — Audit finale.** Verificare prestazioni, isolamento, flussi funzionali, ripristino dei worker e rollback. Registrare l’esito e la decisione sull’apertura al traffico.

Per ogni voce allegare data, commit e release, configurazione, risultati,
problemi ancora aperti e riferimento al verbale. Spuntare solo dopo la verifica.

### Trasferimento con dati di prova

`bash scripts/test-transfer.sh` usa due cluster PostgreSQL 17 effimeri.
Carica 100 prodotti, un PNG condiviso, 10 clienti e 10 ordini sintetici.
Confronta le righe complete ordinate e i byte del PNG dopo ogni passaggio.
Modifica la giacenza sul secondo nodo prima del ritorno per escludere
il riuso della copia vecchia. Sono dati inseriti via SQL. Il test esclude
checkout, pagamenti esterni e misure dei tempi di fermo in produzione.

### Trasferimento con moduli

Il test richiede anche le dipendenze npm installate. Compila e avvia
Configuratore prodotti 4.0.0 e Catalogo centrale 1.1.0 su due installazioni
separate. Verifica le assegnazioni del negozio, il collegamento al prodotto,
il permesso per la foto condivisa e il digest del file sui due nodi.
Il riavvio simulato durante il guasto riporta due negozi bloccati, come
previsto. Per il flusso di importazione dal feed eseguire anche
`bash scripts/test-shop-network.sh`. Le prove non installano moduli sulla 8000.

### Archivi temporanei dei trasferimenti

Il servizio web di ciascun nodo elimina i nuovi archivi di trasporto dopo
l’uso e recupera i residui in `.move-archives` all’avvio. Per quelli delle
versioni precedenti in `deleted-backups`, esegue un controllo all’avvio e
ogni 24 ore. La soglia predefinita è di 30 giorni dalla conclusione
dell’operazione. Imposta `SHOPS_TRANSFER_RETENTION_DAYS` nell’ambiente del
singolo nodo prima di riavviare il servizio. Sono ammessi da 7 a 3650 giorni
oppure 0 per disattivare la pulizia automatica degli archivi precedenti.

La cancellazione è irreversibile. Il servizio verifica identificativo, generazione,
integrità e stato dell’operazione nel registro locale, escludendo le copie ancora
necessarie, i backup volontari e le copie sigillate. Il log del servizio riporta
il nome di ogni archivio eliminato. Per un controllo manuale compila il comando
come indicato sotto e usa sul nodo le sue variabili `SHOPS_ROOT` e
`SHOPS_PROVISION_URL`. Indica la stessa soglia del servizio con `--days`.

- `shop-retention --transfers --days 30` elenca i candidati senza eliminarli.
- `shop-retention --transfers --days 30 --purge NOME_ESATTO` ricontrolla ed
  elimina soltanto l’archivio selezionato.

### Pulizia delle copie sigillate

Compila con `go build -o shop-retention ./cmd/shop-retention`. Sul singolo
nodo usa l'ambiente privato del servizio con SHOPS_ROOT e SHOPS_PROVISION_URL
dello stesso registro. Verifica prima la destinazione nel centrale e il
backup indipendente. Pianifica una revisione settimanale su ogni VPS.

- `shop-retention` elenca le risorse candidate dopo 30 giorni.
  `--days` accetta da 7 a 3650 giorni, da scegliere secondo la propria politica.
- `shop-retention --days 30 --purge NOME_ESATTO` elimina irreversibilmente
  una sola copia scaduta. Sostituisci NOME_ESATTO con la risorsa retained_
  dell'elenco. Il comando controlla sigillo, operazione conclusa, trasferimenti
  locali pendenti, ruolo disabilitato e directory privata.
- Se il comando si interrompe, ripetilo sullo stesso nodo con la stessa
  radice. PostgreSQL richiede la cancellazione del database fuori transazione.
  Rimangono il dominio riservato e la traccia dell'operazione. I dati privati
  del record vengono rimossi. Archivio condiviso e backup restano separati.

La pulizia delle copie sigillate resta manuale.

### Aggiornamento durante lo spostamento

Il pannello rilegge nodi, trasferimenti e negozi ogni due secondi mentre
ci sono operazioni in corso. Sospende le richieste automatiche nella scheda
nascosta, evita richieste sovrapposte e si ferma a completamento o sospensione.
Il pulsante Aggiorna resta disponibile per rileggere operazioni avviate altrove.
Prima di registrare il completamento il coordinatore richiede un inventario
ai nodi remoti coinvolti. Se una sonda fallisce il trasferimento già verificato
rimane valido e la sonda periodica riallinea l'inventario.

### Avanzamento e durata

La migrazione 16 del registro conserva la stima iniziale in MiB e il numero
di byte dell'archivio esportato dal nodo, mostrato anche in MiB. Le vecchie
operazioni possono avere dimensione sconosciuta. La barra avanza per fasi
concluse su otto, senza stimare il tempo residuo o la percentuale di byte
in transito. La durata è calcolata dall'orologio PostgreSQL del centrale
dall'avvio fino all'ultimo arresto o al completamento. Dopo la ripresa
comprende le pause. Il fermo effettivo della vetrina può essere più breve.

### Risorse dei VPS

La migrazione 17 salva l'ultima misura remota. Aggiorna centrale e agenti
per vedere tutte le misure. Il pannello visibile aggiorna i nodi ogni
30 secondi a riposo e nasconde i valori scaduti dei VPS irraggiungibili.
La migrazione 18 aggiunge lo storico descritto di seguito.

- CPU indica la percentuale aggregata fra due campioni di /proc/stat.
  Il monitor campiona ogni 10 secondi e anche alla lettura, con almeno un
  secondo fra campioni. Esclude idle e iowait. Il primo valore può mancare.
- RAM in uso equivale a MemTotal meno MemAvailable di /proc/meminfo.
- Disco indica lo spazio disponibile all'utente del servizio e la capacità
  del filesystem di SHOPS_ROOT. Un database su un volume separato richiede
  monitoraggio proprio.

Le misure sono quelle esposte da Linux al nodo e non sono quote per negozio.
In ambienti con risorse condivise, come le VM OrbStack del collaudo, evita
di sommare capacità che possono riferirsi allo stesso volume o alla stessa RAM.
Su sistemi senza procfs CPU e RAM possono risultare indisponibili.

Prima di aggiornare salva registro, chiavi, database e filesystem in modo
coordinato. Le migrazioni 16 e 17 sono in avanti e il binario precedente
rifiuta un registro più recente.

### Copie archiviate nel centrale

In Negozi → Infrastruttura apri **Copie archiviate** sul nodo interessato.
L'apertura carica le generazioni, il totale e il dettaglio in MiB (database
e dimensione logica dei file privati, esclusi archivio condiviso e backup).
Con la correzione successiva alla preview 217, quando il pannello rileva
il completamento di un trasferimento, aggiorna anche l'elenco già aperto
sul nodo di origine. Se la sezione è chiusa, la lettura avviene alla
prossima apertura. Sulla 217 chiudi e riapri la sezione per aggiornarla.
La scadenza del pannello è di 30 giorni. Non avvia cancellazioni automatiche.

Per una singola copia scaduta verifica prima il backup, scegli Elimina copia,
ripeti il dominio e conferma con la password del proprietario. Il centrale
richiede un'assegnazione attiva e coerente col gateway, senza trasferimenti
pendenti. L'agente ricontrolla dominio, risorsa e scadenza prima di eliminare.
Il registro conserva la riserva del dominio e lo storico del centrale annota
il completamento. In caso di timeout rileggi l'inventario sul nodo.
Usa agenti aggiornati su entrambi i lati. La procedura CLI rimane disponibile.

### Guasti tra due VM OrbStack

Da macOS ARM64 esegui `bash scripts/test-orb-fault.sh` con le VM Ubuntu
24.04 ubuntu e rp-node2 attive, OpenSSH client e PostgreSQL 17 su rp-node2.
Lo script usa una directory privata temporanea condivisa, copia gli strumenti
PostgreSQL e libpq in due ambienti effimeri ed esegue un cluster per VM
su loopback e porta dinamica. L'agente accetta esclusivamente la chiave di
prova sul listener SSH temporaneo all'indirizzo privato della seconda VM.
Non usa gli alias, i database o il gateway della preview.

Il test interrompe il canale SSH dopo i primi 4096 byte della copia,
riprende, simula il fallimento del cambio di rotta e riprende ancora.
Verifica le istanze inattive durante entrambi i blocchi, una sola attiva
a completamento, il ritorno alla generazione 3 e il file originale.
La ripresa è comandata dal test. Non spegne le VM e non misura il downtime
di produzione. Il test di Nginx è separato.

### Prova con catalogo voluminoso

Con gli stessi prerequisiti della prova guasti, esegui
`bash scripts/test-orb-fault.sh --large`. Riserva alcuni GiB temporanei
per database, file, copie e archivi. La modalità large disabilita i guasti
per misurare il passaggio completo. Genera 5000 righe prodotto e altrettanti
PNG sintetici distinti da 112 × 112 pixel nei media privati. Verifica
nome, ordine, numero delle righe e impronta combinata di righe e file
alla partenza, sulla seconda VM e al rientro. La creazione via SQL
esclude il flusso di caricamento dal pannello e l'elaborazione delle miniature.

Vedi il [registro dei collaudi](collaudi-multi-vps.md) per misure,
anomalie, correzioni e limiti delle prove.

### Storico risorse

La migrazione 18 crea managed_samples nel registro SaaS. Prima di attivare
il nuovo binario salva un backup coordinato. Il registro aggiornato richiede
una versione compatibile. Il servizio registra al massimo un campione al
minuto per nodo online e rimuove quelli oltre 168 ore. La raccolta prosegue
a pannello chiuso. I nodi remoti usano l'ultimo dato della sonda valida.

In **Storico risorse** seleziona 24 ore (96 intervalli da 15 minuti) oppure
7 giorni (168 intervalli orari), incluso l'ultimo intervallo parziale.
Tre grafici e una tabella riportano le percentuali medie disponibili.
Disco indica la frazione non disponibile all'utente del servizio.
Le lacune non valgono zero. Le etichette orarie usano il fuso del browser.
Lo storico aperto si aggiorna ogni minuto con la scheda visibile.

### Avvisi di capacità

La migrazione 19 conserva gli avvisi attivi per nodo. Il monitor li valuta
ogni minuto, anche senza browser. Il pannello li mostra alla lettura dei
nodi e lo storico operazioni SaaS registra apertura, variazione e rientro
con attore di sistema 0. Nessun invio esterno.

| Impostazione sul centrale | Percentuale iniziale | Misura |
| --- | ---: | --- |
| SHOPS_ALERT_CPU | 85 | CPU aggregata |
| SHOPS_ALERT_RAM | 85 | memoria in uso |
| SHOPS_ALERT_DISK | 85 | spazio non disponibile al servizio |
| SHOPS_ALERT_STORES | 90 | negozi rispetto a SHOPS_MAX_STORES se positivo |

Sono ammessi interi da 5 a 100. Riavvia il servizio per applicare le
modifiche. Al raggiungimento della soglia si apre un avviso. Il rientro
richiede cinque punti percentuali in meno. Una misura assente non chiude
un avviso attivo sul nodo online. Una sonda scaduta sostituisce le misure
con l'avviso di nodo irraggiungibile fino al prossimo campione valido.
Controlla lo storico e i carichi prima di intervenire.

### Redistribuzione assistita

Con il pannello Infrastruttura aperto il proprietario riceve al massimo
una proposta all'apertura e a ogni aggiornamento dei nodi (normalmente
ogni 30 secondi con scheda visibile). Le operazioni in corso o sospese
bloccano il calcolo. Chiudi o riprendi prima i trasferimenti pendenti.

1. Il centrale privilegia i nodi in svuotamento, poi le soglie raggiunte
   e infine le coppie per cui lo spostamento riduce il divario di occupazione.
   Con due limiti positivi confronta negozi in percentuale sul limite di
   ciascun nodo. Negli altri casi usa il numero di negozi.
2. La destinazione deve essere attiva, raggiungibile e senza avvisi.
   Il controllo include il negozio aggiuntivo e lo spazio stimato a regime.
   Sono verificati assegnazione del dominio, disponibilità della sorgente,
   capacità, release, pacchetti, spazio libero di almeno tre volte la stima
   e connessione TLS verso la destinazione tramite gateway.
3. Controlla dominio, direzione e MiB stimati. **Prepara trasferimento**
   compila il modulo. Verifica cron, ordini e pagamenti prima di confermare
   con la password. Il normale trasferimento riesegue i controlli tecnici.

La proposta è indicativa. Il calcolo usa misure aggregate e non attribuisce
il consumo di CPU e memoria al singolo negozio. Ad esempio, lo spostamento
può lasciare sul nodo di origine la causa del carico e una copia archiviata.
Una proposta non riserva risorse. Ogni richiesta esamina fino a cinque
combinazioni negozio-destinazione, con rotazione dei domini ogni minuto e
timeout di dieci secondi. L'assenza di suggerimenti non esclude altri
trasferimenti manuali compatibili.

Per le cinque fasi successive alla preview 218 consulta la [gestione multi-VPS](gestione-multi-vps.md).
